// SPDX-License-Identifier: Apache-2.0

package projection

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/ast/astutil"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/token"
)

// Prep loads the package and applies required upstream-generator
// workarounds while recording every omitted cross-field conditional and every
// reference from one field to another field of the same definition.
func (c *Converter) Prep() error {
	if c.schemaDir == "" {
		return fmt.Errorf("load a CUE package before preprocessing")
	}
	v, prep, inst, err := loadPrepared(c.schemaDir)
	if err != nil {
		return err
	}
	c.value, c.prep, c.instance = v, prep, inst
	if len(prep.DroppedConditionals) > 0 {
		fmt.Fprintf(os.Stderr, "cue2openapi: %d cross-field conditional(s) were omitted because the CUE OpenAPI projector cannot translate them; each is described under %s on its schema:\n", len(prep.DroppedConditionals), rulesExtension)
		for _, d := range prep.DroppedConditionals {
			fmt.Fprintf(os.Stderr, "  %s\n", d.pos)
		}
	}
	if len(prep.FieldReferences) > 0 {
		fmt.Fprintf(os.Stderr, "cue2openapi: %d reference(s) to another field were projected as that field's type, because OpenAPI cannot tie one value to another; each is described under %s on its schema:\n", len(prep.FieldReferences), rulesExtension)
		for _, d := range prep.FieldReferences {
			fmt.Fprintf(os.Stderr, "  %s\n", d.pos)
		}
	}
	return nil
}

// prepInfo records what prepare rewrote, so the post-pass can restore the
// information in a form OpenAPI can express.
type prepInfo struct {
	// CUE CONVERTER WORKAROUND: DroppedConditionals records every cross-field
	// conditional removed by stripComprehensions. The current CUE OpenAPI
	// projector cannot translate these, so the caller reports their omission
	// and Post lists each one's description under x-rules, so a newly added
	// conditional is still stated in the generated document rather than
	// vanishing silently.
	DroppedConditionals []droppedConditional

	// FieldReferences records every reference from one field to another
	// regular field of the same definition, as in
	// `requirement: "reference-id": (control."reference-id")`. It ties the two
	// values together, which OpenAPI cannot express: the encoder projects the
	// reference as the other field's type alone. Post lists each one's
	// description under x-rules, as it does for DroppedConditionals.
	FieldReferences []droppedConditional

	// CUE CONVERTER WORKAROUND: HelperRules holds the conditionals of hidden #_
	// helpers (such as #_AssessmentLogStrict) that stripComprehensions
	// translated instead of dropping, keyed by helper name without the leading
	// '#'. Post attaches each rule to the base schema the helper extends, which
	// every use of the helper is collapsed onto.
	HelperRules map[string][]helperRule

	// DefUses records groups of definition references declared together on the
	// same CUE field or standalone declaration, so helper-rule projection can
	// tell paired `[#Base, ...#Base]` + `[#_Strict, ...#_Strict]` uses apart
	// from unpaired direct uses of `#Base` even when encoding/openapi folds
	// paired conjunctions into a single `$ref`.
	DefUses []defUseGroup
}

type defUseGroup struct {
	owner     string
	defs      []string
	isList    bool
	isTopConj bool
}

// droppedConditional is a cross-field conditional stripComprehensions removed,
// or a reference recorded in FieldReferences. Post lists its description under
// x-rules on the owner's schema, so the rule is still stated in the document
// even though OpenAPI cannot check it.
type droppedConditional struct {
	pos   string // source position, for reports
	owner string // definition it is declared in, without the leading '#'
	doc   string // the // comment above it, or above the field it is the value of
}

// prepare rewrites a CUE file into the subset cuelang.org/go/encoding/openapi
// accepts. Every rewrite here is a rewrite of the *input*; none of them is
// allowed to change what the generated schema means.
//
// Order matters: comprehensions go first, because removing them is what
// orphans the aliases and imports the later steps clean up.
func prepare(f *ast.File) (*prepInfo, error) {
	info := &prepInfo{HelperRules: map[string][]helperRule{}}
	var err error

	f.Decls = stripComprehensions(f.Decls, info, "", "", "")
	astutil.Apply(f, func(c astutil.Cursor) bool {
		if err != nil {
			return false
		}
		switch n := c.Node().(type) {
		case *ast.StructLit:
			owner, _, _, _ := enclosingDefinition(c)
			// CUE CONVERTER WORKAROUND: The current CUE OpenAPI projector cannot
			// translate a cross-field conditional and errors rather than guessing. The walker this replaces
			// ignored these too, so no fidelity is lost — but it is a
			// deliberate omission, recorded here rather than incidental.
			// Conditionals in a hidden #_ helper are translated where
			// their shape allows, so Post can restore them.
			n.Elts = stripComprehensions(n.Elts, info, hiddenHelperName(c), owner, valueOfFieldDoc(c))
		case *ast.Field:
			// CUE CONVERTER WORKAROUND: X="name": or "name"~(X): the alias exists to be read by the comprehensions
			// just removed. CUE rejects an unreferenced alias, so unwrap it
			// and keep the real label. This is also the fix gemara#473 asks
			// for: the walker returned "" for an *ast.Alias label and
			// dropped the field.
			if al, ok := n.Label.(*ast.Alias); ok {
				if lbl, ok := al.Expr.(ast.Label); ok {
					n.Label = lbl
				}
			}
			n.Alias = nil
		case *ast.Ident:
			// A reference to another field of the same definition ties the
			// two values together, which OpenAPI cannot express. Record it so
			// Post lists its comment under x-rules. Outside a definition
			// there is no schema to list it on, and nothing is projected.
			if referencesField(c, n) {
				if owner, _, _, found := enclosingDefinition(c); found {
					info.FieldReferences = append(info.FieldReferences, droppedConditional{pos: n.Pos().String(), owner: owner, doc: referenceDoc(c)})
				}
			}
		case *ast.CallExpr:
			// CUE CONVERTER WORKAROUND (cuelang.org/go, all versions through v0.18.0-alpha.1):
			// encoding/openapi panics on a time.Format() reachable inside a
			// list — build.go:432 type-asserts v.Syntax(cue.Concrete(true))
			// to ast.Expr without checking, and gets an *ast.File:
			//
			//   panic: interface conversion: *ast.File is not ast.Expr
			//
			// #Datetime is reachable from a list in #AuditResult,
			// #ControlEvaluation, #AssessmentLog and #ActionResult, so the
			// schema cannot be generated at all without this. Rewrite the
			// call to `string`; @gemara(format="...") declares the OpenAPI
			// format applied after generation.
			//
			// Upstream issue not yet filed. When it is fixed, delete this
			// case — TestUpstreamPanicsOnTimeFormatInList
			// will skip, which is the signal.
			if layout, ok := timeFormatLayout(n); ok {
				name, def, whole, found := enclosingDefinition(c)
				if !found {
					err = fmt.Errorf("%s: time.Format(%q) is not inside a definition; "+
						"cue2openapi cannot record its format and would emit a bare string",
						n.Pos(), layout)
					return false
				}
				// The OpenAPI format comes from @gemara(format="...") on the
				// definition, so the call must be that definition's value. An
				// inner field would otherwise be rewritten to a bare string.
				if !whole {
					err = fmt.Errorf("%s: time.Format(%q) is only supported as a whole-definition "+
						"body (e.g. `#Datetime: time.Format(...)`); on a field it would be emitted "+
						"as a bare string with no format, and its layout attributed to the "+
						"enclosing definition #%s",
						n.Pos(), layout, name)
					return false
				}
				// Without the directive the rewrite leaves a bare string and
				// the layout is lost from the document.
				if !declaresFormat(def) {
					err = fmt.Errorf("%s: #%s is time.Format(%q) but has no @gemara(format=\"...\"); "+
						"cue2openapi rewrites it to string and would emit no format",
						n.Pos(), name, layout)
					return false
				}
				c.Replace(ast.NewIdent("string"))
				return false
			}
		}
		return true
	}, func(c astutil.Cursor) bool {
		// CUE CONVERTER WORKAROUND: CUE v0.18's explicitopen adds `...` to
		// embedded definitions (`#Entity...`), which causes encoding/openapi to
		// inline the embedded fields instead of emitting `allOf: [$ref]`.
		// Unwrap `...` here; loadPrepared re-parses the prepared AST with
		// v0.15.1 semantics so embeddings compile without closing structs.
		if post, ok := c.Node().(*ast.PostfixExpr); ok && post.Op == token.ELLIPSIS {
			c.Replace(post.X)
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	pruneImports(f)
	info.DefUses = collectDefUses(f)

	return info, nil
}

// stripComprehensions removes *ast.Comprehension entries from a declaration
// list. astutil's Cursor.Delete does not support this position, so the slice
// is rebuilt directly. Inside a hidden helper (helper is non-empty), a
// conditional that translateHelperConditional recognises is recorded as a
// helper rule instead of as dropped. A dropped conditional is recorded with
// owner, the definition it is declared in, and its doc comment; fieldDoc is the
// comment of the field decls are the value of, used when the conditional has
// none of its own, as in `_uniqueTermIds: {for i, t in terms {(t.id): i}}`.
// A conditional nested inside a removed one goes with it and is not recorded
// on its own: the outer one's comment describes it.
func stripComprehensions(decls []ast.Decl, info *prepInfo, helper, owner, fieldDoc string) []ast.Decl {
	out := decls[:0:0]
	for _, d := range decls {
		c, ok := d.(*ast.Comprehension)
		if !ok {
			out = append(out, d)
			continue
		}
		if helper != "" {
			// CUE resolves the condition's field lexically, so it only means
			// the helper's own field when this block declares it, as the
			// helpers do (`result: #Result`); otherwise it could bind to
			// something outside the helper.
			if rule, ok := translateHelperConditional(c); ok && declaresField(decls, rule.subject) {
				info.HelperRules[helper] = append(info.HelperRules[helper], rule)
				continue
			}
		}
		doc := docComment(c)
		if doc == "" {
			doc = fieldDoc
		}
		info.DroppedConditionals = append(info.DroppedConditionals, droppedConditional{pos: d.Pos().String(), owner: owner, doc: doc})
	}
	return out
}

// valueOfFieldDoc returns the doc comment of the hidden field whose value is
// the cursor's struct, or "". Only a hidden field: a definition's or regular
// field's comment describes that whole value, not a rule inside it.
func valueOfFieldDoc(c astutil.Cursor) string {
	if p := c.Parent(); p != nil {
		if f, ok := p.Node().(*ast.Field); ok && f.Value == c.Node() {
			if id, ok := f.Label.(*ast.Ident); ok && strings.HasPrefix(id.Name, "_") {
				return docComment(f)
			}
		}
	}
	return ""
}

// docComment returns the text of n's doc comments, joined into one line.
func docComment(n ast.Node) string {
	var lines []string
	for _, cg := range ast.Comments(n) {
		if !cg.Doc {
			continue
		}
		for _, line := range strings.Split(cg.Text(), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				lines = append(lines, line)
			}
		}
	}
	return strings.Join(lines, " ")
}

// declaresField reports whether decls declares a field that an unquoted
// reference to name resolves to. A quoted label does not bind the identifier.
func declaresField(decls []ast.Decl, name string) bool {
	for _, d := range decls {
		if f, ok := d.(*ast.Field); ok {
			if label, isIdent, err := ast.LabelName(f.Label); err == nil && isIdent && label == name {
				return true
			}
		}
	}
	return false
}

// referencesField reports whether id refers to a regular field of the
// definition it is used in, as `control` does in
// `requirement: "reference-id": (control."reference-id")`. A definition, a
// hidden field, a let, a comprehension variable, an import, a builtin and a
// field outside the definition are not values of the same document, so a
// reference to one ties nothing together.
func referencesField(c astutil.Cursor, id *ast.Ident) bool {
	// The parser binds a reference to the struct that declares its target. A
	// label, a selector and a builtin such as string are not bound.
	scope, ok := id.Scope.(*ast.StructLit)
	if !ok || strings.HasPrefix(id.Name, "#") || strings.HasPrefix(id.Name, "_") || !declaresField(scope.Elts, id.Name) {
		return false
	}
	for p := c.Parent(); p != nil; p = p.Parent() {
		if p.Node() == scope {
			return true
		}
		if f, ok := p.Node().(*ast.Field); ok {
			if lbl, ok := f.Label.(*ast.Ident); ok && strings.HasPrefix(lbl.Name, "#") {
				return false
			}
		}
	}
	return false
}

// referenceDoc returns the doc comment of the field whose value holds the
// cursor's reference, where `a: b: c` counts as one field with its comment
// above a. As with a conditional, the comment of a field further out
// describes that field, not the reference, so it is not used.
func referenceDoc(c astutil.Cursor) string {
	for p := c.Parent(); p != nil; p = p.Parent() {
		f, ok := p.Node().(*ast.Field)
		if !ok {
			continue
		}
		if lbl, ok := f.Label.(*ast.Ident); ok && strings.HasPrefix(lbl.Name, "#") {
			return ""
		}
		if doc := docComment(f); doc != "" {
			return doc
		}
		// `a: b: c` parses as `a: {b: c}`, with no braces.
		if s, ok := p.Parent().Node().(*ast.StructLit); !ok || s.Lbrace.IsValid() {
			return ""
		}
	}
	return ""
}

// hiddenHelperName returns the name (without '#') of the top-level hidden #_
// helper the cursor's struct is a conjunct of, as in
// `#_X: {@go(-)} & #Base & {...}`, or "" when the struct is anywhere else:
// inside one of the helper's fields, a let, a disjunction or a list. A helper
// nested in another definition doesn't count, since rules are keyed by bare
// name and #Doc.#_X would share one with a top-level #_X.
func hiddenHelperName(c astutil.Cursor) string {
	for p := c.Parent(); p != nil; p = p.Parent() {
		switch n := p.Node().(type) {
		case *ast.BinaryExpr:
			if n.Op != token.AND {
				return ""
			}
		case *ast.ParenExpr:
		case *ast.Field:
			if id, ok := n.Label.(*ast.Ident); ok && strings.HasPrefix(id.Name, "#_") {
				if _, top := p.Parent().Node().(*ast.File); top {
					return strings.TrimPrefix(id.Name, "#")
				}
			}
			return ""
		default:
			return ""
		}
	}
	return ""
}

// CUE CONVERTER WORKAROUND: pruneImports drops imports left unused by prepare's
// rewrites. CUE rejects a file with an unused import, so this is required, not cosmetic.
func pruneImports(f *ast.File) {
	used := map[string]bool{}
	ast.Walk(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	}, nil)

	out := f.Decls[:0:0]
	for _, d := range f.Decls {
		imp, ok := d.(*ast.ImportDecl)
		if !ok {
			out = append(out, d)
			continue
		}
		specs := imp.Specs[:0:0]
		for _, sp := range imp.Specs {
			if used[importName(sp)] {
				specs = append(specs, sp)
			}
		}
		if len(specs) == 0 {
			continue
		}
		imp.Specs = specs
		out = append(out, d)
	}
	f.Decls = out
}

// importName returns the identifier an import is referenced by.
func importName(sp *ast.ImportSpec) string {
	if sp.Name != nil {
		return sp.Name.Name
	}
	path := strings.Trim(sp.Path.Value, `"`)
	if i := strings.LastIndexAny(path, "/:"); i >= 0 {
		path = path[i+1:]
	}
	return path
}

// timeFormatLayout reports whether call is time.Format("layout"), and the
// unquoted layout if so.
func timeFormatLayout(call *ast.CallExpr) (string, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) != 1 {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "time" {
		return "", false
	}
	id, ok := sel.Sel.(*ast.Ident)
	if !ok || id.Name != "Format" {
		return "", false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		return "", false
	}
	layout, err := literal.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return layout, true
}

// enclosingDefinition walks up from the cursor to the nearest definition field
// and returns it along with its name without the leading '#'.
//
// whole reports whether that definition field is also the *nearest* field
// ancestor — that is, whether the cursor's node is the definition's own value
// rather than sitting on some field inside it. Callers that attribute
// information to the definition name must require it: crossing an inner field
// on the way up means the information belongs to that field, not the
// definition.
func enclosingDefinition(c astutil.Cursor) (name string, def *ast.Field, whole, found bool) {
	whole = true
	for p := c; p != nil; p = p.Parent() {
		fld, ok := p.Node().(*ast.Field)
		if !ok {
			continue
		}
		if id, ok := fld.Label.(*ast.Ident); ok && strings.HasPrefix(id.Name, "#") {
			return strings.TrimPrefix(id.Name, "#"), fld, whole, true
		}
		// A field that is not the definition: anything found above it encloses
		// that field rather than holding the cursor's own value.
		whole = false
	}
	return "", nil, false, false
}

// declaresFormat reports whether a definition field carries a well-formed
// @gemara(format="...") directive. A malformed one is left for
// definitionFormats to report with its full context.
func declaresFormat(def *ast.Field) bool {
	for _, attr := range def.Attrs {
		if key, _ := attr.Split(); key != "gemara" {
			continue
		}
		if directive, err := parseFileGemaraDirective(attr); err == nil && directive.format != nil {
			return true
		}
	}
	return false
}

type fieldKey struct {
	name    string
	isIdent bool
}

// collectDefUses records groups of `#Def` references per declaration and
// struct field across f. Multiple declarations for the same field inside a
// struct literal or at file level share one conjoined group.
func collectDefUses(f *ast.File) []defUseGroup {
	var groups []defUseGroup
	var topEmbeds []*shallowExpr
	byField := map[fieldKey][]*shallowExpr{}
	var order []fieldKey
	for _, d := range f.Decls {
		switch item := d.(type) {
		case *ast.EmbedDecl:
			topEmbeds = append(topEmbeds, parseShallowExpr(item.Expr, true))
			walkStructUses(item.Expr, "", false, &groups)
		case *ast.Field:
			name, isIdent, err := ast.LabelName(item.Label)
			if err == nil && isIdent && strings.HasPrefix(name, "#") {
				owner := strings.TrimPrefix(name, "#")
				topExpr := parseShallowExpr(item.Value, true)
				emitExprGroups(owner, topExpr, false, true, &groups)
				walkStructUses(item.Value, owner, false, &groups)
				continue
			}
			if err == nil {
				key := fieldKey{name: name, isIdent: isIdent}
				if _, seen := byField[key]; !seen {
					order = append(order, key)
				}
				byField[key] = append(byField[key], parseShallowExpr(item.Value, true))
			} else {
				emitExprGroups("", parseShallowExpr(item.Value, true), false, false, &groups)
			}
			walkStructUses(item.Value, "", false, &groups)
		case *ast.LetClause:
			emitExprGroups("", parseShallowExpr(item.Expr, true), false, false, &groups)
			walkStructUses(item.Expr, "", false, &groups)
		default:
			walkStructUses(d, "", true, &groups)
		}
	}
	if len(topEmbeds) > 0 {
		emitExprGroups("", andExprs(topEmbeds...), false, false, &groups)
	}
	for _, key := range order {
		emitExprGroups("", andExprs(byField[key]...), false, false, &groups)
	}
	return groups
}

type exprKind int

const (
	exprDefs exprKind = iota
	exprList
	exprAnd
	exprOr
)

type shallowExpr struct {
	kind  exprKind
	defs  []string
	fixed []*shallowExpr
	tail  *shallowExpr
	kids  []*shallowExpr
}

func newDefsExpr(defs ...string) *shallowExpr {
	return &shallowExpr{kind: exprDefs, defs: defs}
}

func andExprs(exprs ...*shallowExpr) *shallowExpr {
	var kids []*shallowExpr
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if e.kind == exprDefs && len(e.defs) == 0 {
			continue
		}
		if e.kind == exprAnd {
			kids = append(kids, e.kids...)
			continue
		}
		kids = append(kids, e)
	}
	switch len(kids) {
	case 0:
		return newDefsExpr()
	case 1:
		return kids[0]
	default:
		return &shallowExpr{kind: exprAnd, kids: kids}
	}
}

func orExprs(exprs ...*shallowExpr) *shallowExpr {
	var kids []*shallowExpr
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if e.kind == exprOr {
			kids = append(kids, e.kids...)
			continue
		}
		kids = append(kids, e)
	}
	switch len(kids) {
	case 0:
		return newDefsExpr()
	case 1:
		return kids[0]
	default:
		return &shallowExpr{kind: exprOr, kids: kids}
	}
}

func parseShallowExpr(e ast.Expr, includeStructEmbeds bool) *shallowExpr {
	if e == nil {
		return newDefsExpr()
	}
	switch v := e.(type) {
	case *ast.ParenExpr:
		return parseShallowExpr(v.X, includeStructEmbeds)
	case *ast.PostfixExpr:
		return parseShallowExpr(v.X, includeStructEmbeds)
	case *ast.UnaryExpr:
		if v.Op == token.MUL {
			return parseShallowExpr(v.X, includeStructEmbeds)
		}
		return newDefsExpr()
	case *ast.Ident:
		if strings.HasPrefix(v.Name, "#") {
			return newDefsExpr(strings.TrimPrefix(v.Name, "#"))
		}
		return newDefsExpr()
	case *ast.BinaryExpr:
		if v.Op == token.OR {
			return orExprs(parseShallowExpr(v.X, includeStructEmbeds), parseShallowExpr(v.Y, includeStructEmbeds))
		}
		return andExprs(parseShallowExpr(v.X, includeStructEmbeds), parseShallowExpr(v.Y, includeStructEmbeds))
	case *ast.ListLit:
		var fixed []*shallowExpr
		var tail *shallowExpr
		for _, elt := range v.Elts {
			if el, ok := elt.(*ast.Ellipsis); ok {
				tail = parseShallowExpr(el.Type, false)
				continue
			}
			fixed = append(fixed, parseShallowExpr(elt, false))
		}
		return &shallowExpr{kind: exprList, fixed: fixed, tail: tail}
	case *ast.StructLit:
		if !includeStructEmbeds {
			return newDefsExpr()
		}
		var embeds []*shallowExpr
		for _, elt := range v.Elts {
			if emb, ok := elt.(*ast.EmbedDecl); ok {
				embeds = append(embeds, parseShallowExpr(emb.Expr, true))
			}
		}
		return andExprs(embeds...)
	case *ast.SelectorExpr:
		return newDefsExpr()
	case *ast.IndexExpr:
		baseExpr := v.X
		for {
			p, ok := baseExpr.(*ast.ParenExpr)
			if !ok {
				break
			}
			baseExpr = p.X
		}
		if list, ok := baseExpr.(*ast.ListLit); ok {
			if lit, ok := v.Index.(*ast.BasicLit); ok && lit.Kind == token.INT {
				if idx, err := strconv.Atoi(lit.Value); err == nil && idx >= 0 && idx < len(list.Elts) {
					if _, isEllipsis := list.Elts[idx].(*ast.Ellipsis); !isEllipsis {
						return parseShallowExpr(list.Elts[idx], includeStructEmbeds)
					}
				}
			}
		}
		return newDefsExpr()
	default:
		var children []*shallowExpr
		ast.Walk(v, func(child ast.Node) bool {
			if child == v {
				return true
			}
			switch c := child.(type) {
			case *ast.StructLit:
				return false
			case ast.Expr:
				switch c.(type) {
				case *ast.ListLit, *ast.BinaryExpr, *ast.UnaryExpr, *ast.ParenExpr, *ast.PostfixExpr, *ast.Ident:
					children = append(children, parseShallowExpr(c, includeStructEmbeds))
					return false
				}
			}
			return true
		}, nil)
		return andExprs(children...)
	}
}

type flatTerm struct {
	defs  []string
	lists []*shallowExpr
}

const maxFlattenBranches = 1024

func sortedUniqueStrings(ss []string) []string {
	if len(ss) == 0 {
		return nil
	}
	out := slices.Clone(ss)
	slices.Sort(out)
	return slices.Compact(out)
}

func exprKey(e *shallowExpr) string {
	if e == nil {
		return ""
	}
	switch e.kind {
	case exprDefs:
		d := sortedUniqueStrings(e.defs)
		return "D:" + strings.Join(d, ",")
	case exprList:
		parts := make([]string, len(e.fixed))
		for i, f := range e.fixed {
			parts[i] = exprKey(f)
		}
		tail := ""
		if e.tail != nil {
			tail = "..." + exprKey(e.tail)
		}
		return "L:[" + strings.Join(parts, ";") + tail + "]"
	case exprAnd, exprOr:
		op := "&"
		if e.kind == exprOr {
			op = "|"
		}
		parts := make([]string, len(e.kids))
		for i, k := range e.kids {
			parts[i] = exprKey(k)
		}
		parts = sortedUniqueStrings(parts)
		return "(" + strings.Join(parts, op) + ")"
	default:
		return ""
	}
}

func normalizeTerm(t flatTerm) (flatTerm, string) {
	defs := sortedUniqueStrings(t.defs)
	var lists []*shallowExpr
	var listKeys []string
	if len(t.lists) > 0 {
		seen := make(map[string]bool, len(t.lists))
		for _, l := range t.lists {
			k := exprKey(l)
			if seen[k] {
				continue
			}
			seen[k] = true
			lists = append(lists, l)
			listKeys = append(listKeys, k)
		}
		slices.Sort(listKeys)
	}
	key := strings.Join(defs, "\x00") + "\x01" + strings.Join(listKeys, "\x00")
	return flatTerm{defs: defs, lists: lists}, key
}

func combineTerms(a, b flatTerm) flatTerm {
	defs := make([]string, 0, len(a.defs)+len(b.defs))
	defs = append(defs, a.defs...)
	defs = append(defs, b.defs...)
	lists := make([]*shallowExpr, 0, len(a.lists)+len(b.lists))
	lists = append(lists, a.lists...)
	lists = append(lists, b.lists...)
	norm, _ := normalizeTerm(flatTerm{defs: defs, lists: lists})
	return norm
}

func dedupTerms(terms []flatTerm) []flatTerm {
	if len(terms) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(terms))
	out := make([]flatTerm, 0, len(terms))
	for _, raw := range terms {
		norm, key := normalizeTerm(raw)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, norm)
	}
	return out
}

func commonTerm(terms []flatTerm) flatTerm {
	return commonTermDepth(terms, 0)
}

func commonTermDepth(terms []flatTerm, depth int) flatTerm {
	if len(terms) == 0 {
		return flatTerm{}
	}
	acc := terms[0]
	for _, t := range terms[1:] {
		acc = intersectFlatTerms(acc, t, depth)
		if len(acc.defs) == 0 && len(acc.lists) == 0 {
			return flatTerm{}
		}
	}
	return acc
}

func intersectFlatTerms(a, b flatTerm, depth int) flatTerm {
	var defs []string
	if len(a.defs) > 0 && len(b.defs) > 0 {
		has := make(map[string]bool, len(b.defs))
		for _, d := range b.defs {
			has[d] = true
		}
		for _, d := range a.defs {
			if has[d] {
				defs = append(defs, d)
			}
		}
	}
	var lists []*shallowExpr
	if len(a.lists) > 0 && len(b.lists) > 0 {
		has := make(map[string]bool, len(b.lists))
		for _, l := range b.lists {
			has[exprKey(l)] = true
		}
		for _, l := range a.lists {
			if has[exprKey(l)] {
				lists = append(lists, l)
			}
		}
		allExact := len(lists) == len(a.lists) && len(lists) == len(b.lists)
		if !allExact && depth < 4 {
			if cl := commonListPair(a.lists, b.lists, depth+1); cl != nil {
				lists = []*shallowExpr{cl}
			}
		}
	}
	norm, _ := normalizeTerm(flatTerm{defs: defs, lists: lists})
	return norm
}

func collapseTermLists(lists []*shallowExpr) (fixed []*shallowExpr, tail *shallowExpr) {
	maxFixed := 0
	allHaveTail := true
	allTails := make([]*shallowExpr, 0, len(lists))
	for _, l := range lists {
		if len(l.fixed) > maxFixed {
			maxFixed = len(l.fixed)
		}
		if l.tail != nil {
			allTails = append(allTails, l.tail)
		} else {
			allHaveTail = false
		}
	}
	if allHaveTail && len(allTails) > 0 {
		tail = andExprs(allTails...)
	}
	if maxFixed > 0 {
		fixed = make([]*shallowExpr, maxFixed)
		for i := range maxFixed {
			pos := make([]*shallowExpr, 0, len(lists))
			for _, l := range lists {
				if i < len(l.fixed) {
					pos = append(pos, l.fixed[i])
				} else if l.tail != nil {
					pos = append(pos, l.tail)
				}
			}
			fixed[i] = andExprs(pos...)
		}
	}
	return fixed, tail
}

func commonExprPair(a, b *shallowExpr, depth int) *shallowExpr {
	if a == nil || b == nil {
		return nil
	}
	if exprKey(a) == exprKey(b) {
		return a
	}
	if depth >= 4 {
		return nil
	}
	ta := commonTermDepth(flattenExpr(a), depth)
	tb := commonTermDepth(flattenExpr(b), depth)
	inter := intersectFlatTerms(ta, tb, depth)
	var parts []*shallowExpr
	if len(inter.defs) > 0 {
		parts = append(parts, newDefsExpr(inter.defs...))
	}
	parts = append(parts, inter.lists...)
	if len(parts) == 0 {
		return nil
	}
	return andExprs(parts...)
}

func commonListPair(aLists, bLists []*shallowExpr, depth int) *shallowExpr {
	af, at := collapseTermLists(aLists)
	bf, bt := collapseTermLists(bLists)

	var commonTail *shallowExpr
	if at != nil && bt != nil {
		commonTail = commonExprPair(at, bt, depth)
	}

	maxFixed := max(len(af), len(bf))
	var commonFixed []*shallowExpr
	for i := range maxFixed {
		var ai, bi *shallowExpr
		if i < len(af) {
			ai = af[i]
		} else {
			ai = at
		}
		if i < len(bf) {
			bi = bf[i]
		} else {
			bi = bt
		}
		if ai == nil || bi == nil {
			break
		}
		ci := commonExprPair(ai, bi, depth)
		if ci == nil {
			ci = newDefsExpr()
		}
		commonFixed = append(commonFixed, ci)
	}
	if commonTail == nil {
		hasConstraint := false
		for _, f := range commonFixed {
			if exprKey(f) != "D:" {
				hasConstraint = true
				break
			}
		}
		if !hasConstraint {
			return nil
		}
	}
	return &shallowExpr{kind: exprList, fixed: commonFixed, tail: commonTail}
}

func flattenExpr(e *shallowExpr) []flatTerm {
	if e == nil {
		return []flatTerm{{}}
	}
	switch e.kind {
	case exprDefs:
		return []flatTerm{{defs: sortedUniqueStrings(e.defs)}}
	case exprList:
		return []flatTerm{{lists: []*shallowExpr{e}}}
	case exprOr:
		var out []flatTerm
		for _, k := range e.kids {
			out = append(out, flattenExpr(k)...)
		}
		return dedupTerms(out)
	case exprAnd:
		acc := []flatTerm{{}}
		var branchFactors [][]flatTerm
		for _, k := range e.kids {
			rhs := flattenExpr(k)
			if len(rhs) == 1 {
				for i := range acc {
					acc[i] = combineTerms(acc[i], rhs[0])
				}
				acc = dedupTerms(acc)
				continue
			}
			branchFactors = append(branchFactors, rhs)
		}
		for _, rhs := range branchFactors {
			if len(acc)*len(rhs) > maxFlattenBranches {
				commonAcc := commonTerm(acc)
				commonRHS := commonTerm(rhs)
				next := make([]flatTerm, 0, len(acc)+len(rhs))
				for _, l := range acc {
					next = append(next, combineTerms(l, commonRHS))
				}
				for _, r := range rhs {
					next = append(next, combineTerms(r, commonAcc))
				}
				acc = dedupTerms(next)
				continue
			}
			next := make([]flatTerm, 0, len(acc)*len(rhs))
			for _, l := range acc {
				for _, r := range rhs {
					next = append(next, combineTerms(l, r))
				}
			}
			acc = dedupTerms(next)
		}
		return acc
	default:
		return []flatTerm{{}}
	}
}

func emitExprGroups(owner string, e *shallowExpr, inList, isTopConj bool, groups *[]defUseGroup) {
	if e == nil {
		return
	}
	for _, term := range flattenExpr(e) {
		if len(term.defs) > 0 {
			*groups = append(*groups, defUseGroup{
				owner:     owner,
				defs:      term.defs,
				isList:    inList,
				isTopConj: isTopConj,
			})
		}
		if len(term.lists) == 0 {
			continue
		}
		maxFixed := 0
		allTails := make([]*shallowExpr, 0, len(term.lists))
		allHaveTail := true
		for _, l := range term.lists {
			if len(l.fixed) > maxFixed {
				maxFixed = len(l.fixed)
			}
			if l.tail != nil {
				allTails = append(allTails, l.tail)
			} else {
				allHaveTail = false
			}
		}
		for i := range maxFixed {
			posExprs := make([]*shallowExpr, 0, len(term.lists))
			for _, l := range term.lists {
				if i < len(l.fixed) {
					posExprs = append(posExprs, l.fixed[i])
				} else if l.tail != nil {
					posExprs = append(posExprs, l.tail)
				}
			}
			emitExprGroups(owner, andExprs(posExprs...), true, isTopConj, groups)
		}
		if allHaveTail && len(allTails) > 0 {
			emitExprGroups(owner, andExprs(allTails...), true, isTopConj, groups)
		}
	}
}

// walkStructUses walks AST nodes inside a definition to emit defUseGroups for
// struct fields and nested struct embeddings.
func walkStructUses(n ast.Node, owner string, emitEmbeds bool, groups *[]defUseGroup) {
	if n == nil {
		return
	}
	switch v := n.(type) {
	case *ast.ParenExpr:
		walkStructUses(v.X, owner, emitEmbeds, groups)
	case *ast.PostfixExpr:
		walkStructUses(v.X, owner, emitEmbeds, groups)
	case *ast.UnaryExpr:
		if v.Op == token.MUL {
			walkStructUses(v.X, owner, emitEmbeds, groups)
			return
		}
		ast.Walk(v, func(child ast.Node) bool {
			if child == v {
				return true
			}
			if s, ok := child.(*ast.StructLit); ok {
				walkStructUses(s, owner, true, groups)
				return false
			}
			return true
		}, nil)
	case *ast.BinaryExpr:
		if v.Op == token.AND || v.Op == token.OR {
			walkStructUses(v.X, owner, emitEmbeds, groups)
			walkStructUses(v.Y, owner, emitEmbeds, groups)
			return
		}
		walkStructUses(v.X, owner, true, groups)
		walkStructUses(v.Y, owner, true, groups)
	case *ast.StructLit:
		if emitEmbeds {
			emitExprGroups(owner, parseShallowExpr(v, true), false, false, groups)
		}
		byField := map[fieldKey][]*shallowExpr{}
		var order []fieldKey
		for _, elt := range v.Elts {
			switch item := elt.(type) {
			case *ast.EmbedDecl:
				walkStructUses(item.Expr, owner, false, groups)
			case *ast.Field:
				name, isIdent, err := ast.LabelName(item.Label)
				if err == nil {
					key := fieldKey{name: name, isIdent: isIdent}
					if _, seen := byField[key]; !seen {
						order = append(order, key)
					}
					byField[key] = append(byField[key], parseShallowExpr(item.Value, true))
				} else {
					emitExprGroups(owner, parseShallowExpr(item.Value, true), false, false, groups)
				}
				walkStructUses(item.Value, owner, false, groups)
			case *ast.LetClause:
				emitExprGroups(owner, parseShallowExpr(item.Expr, true), false, false, groups)
				walkStructUses(item.Expr, owner, false, groups)
			default:
				walkStructUses(elt, owner, true, groups)
			}
		}
		for _, key := range order {
			emitExprGroups(owner, andExprs(byField[key]...), false, false, groups)
		}
	case *ast.LetClause:
		emitExprGroups(owner, parseShallowExpr(v.Expr, true), false, false, groups)
		walkStructUses(v.Expr, owner, false, groups)
	default:
		ast.Walk(n, func(child ast.Node) bool {
			if child == n {
				return true
			}
			switch c := child.(type) {
			case *ast.StructLit:
				walkStructUses(c, owner, true, groups)
				return false
			case *ast.LetClause:
				emitExprGroups(owner, parseShallowExpr(c.Expr, true), false, false, groups)
				walkStructUses(c.Expr, owner, false, groups)
				return false
			}
			return true
		}, nil)
	}
}
