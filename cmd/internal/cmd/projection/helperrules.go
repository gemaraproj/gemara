// SPDX-License-Identifier: Apache-2.0

package projection

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/token"
	"github.com/getkin/kin-openapi/openapi3"
)

// CUE CONVERTER WORKAROUND: helperRule is a cross-field conditional from a
// hidden #_ helper (such as #_AssessmentLogStrict) that prepare translated
// instead of dropping, because the upstream encoder cannot translate
// comprehensions. Two shapes are recognised, both of which only make a field
// required:
//
//	if subject == _|_ { field: T }                    // absent
//	if subject != "a" && subject != "b" { field: T }  // values
//
// T must be what the base definition already allows for field: #Def, or a
// non-empty list of #Def. applyHelperRulesTyped projects a rule only when that,
// and everything else the projection relies on, holds.
type helperRule struct {
	pos     string   // source position, for reports
	subject string   // field the condition tests
	absent  bool     // the condition is "subject is absent"
	values  []string // otherwise: "subject is none of values"
	field   string   // field the body requires
	def     string   // T is #def, or [#def, ...#def] when list is set
	list    bool
}

// translateHelperConditional reports whether c has one of the shapes
// helperRule represents, and the rule if so. Anything else is left for
// stripComprehensions to drop and report, as before.
func translateHelperConditional(c *ast.Comprehension) (helperRule, bool) {
	rule := helperRule{pos: c.Pos().String()}
	if len(c.Clauses) != 1 {
		return rule, false
	}
	clause, ok := c.Clauses[0].(*ast.IfClause)
	if !ok {
		return rule, false
	}
	if subject, ok := absentSubject(clause.Condition); ok {
		rule.subject, rule.absent = subject, true
	} else if subject, values, ok := excludedValues(clause.Condition); ok {
		rule.subject, rule.values = subject, values
	} else {
		return rule, false
	}
	// Hidden fields and definitions put no constraint on data.
	if !isDataField(rule.subject) {
		return rule, false
	}

	body, ok := c.Value.(*ast.StructLit)
	if !ok || len(body.Elts) != 1 {
		return rule, false
	}
	f, ok := body.Elts[0].(*ast.Field)
	// An optional or required (`!`) field in the body would mean something
	// other than "field must be present", so only a plain field qualifies.
	if !ok || f.Constraint != token.ILLEGAL || len(f.Attrs) != 0 {
		return rule, false
	}
	name, isIdent, err := ast.LabelName(f.Label)
	if err != nil || (isIdent && !isDataField(name)) {
		return rule, false
	}
	rule.field = name
	rule.def, rule.list, ok = bodyType(f.Value)
	return rule, ok
}

// isDataField reports whether an identifier names a regular field rather than
// a hidden field or a definition.
func isDataField(name string) bool {
	return !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, "#")
}

// absentSubject matches `subject == _|_`.
func absentSubject(e ast.Expr) (string, bool) {
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b.Op != token.EQL {
		return "", false
	}
	id, ok := b.X.(*ast.Ident)
	if _, bottom := b.Y.(*ast.BottomLit); !ok || !bottom {
		return "", false
	}
	return id.Name, true
}

// excludedValues matches `subject != "a"`, or a chain of them joined by &&
// that all test the same subject.
func excludedValues(e ast.Expr) (string, []string, bool) {
	b, ok := e.(*ast.BinaryExpr)
	if !ok {
		return "", nil, false
	}
	if b.Op == token.LAND {
		left, lv, lok := excludedValues(b.X)
		right, rv, rok := excludedValues(b.Y)
		if !lok || !rok || left != right {
			return "", nil, false
		}
		return left, append(lv, rv...), true
	}
	if b.Op != token.NEQ {
		return "", nil, false
	}
	id, isIdent := b.X.(*ast.Ident)
	lit, isLit := b.Y.(*ast.BasicLit)
	// token.STRING also covers bytes ('x'), which never equal a string in CUE.
	if !isIdent || !isLit || lit.Kind != token.STRING || !strings.HasPrefix(strings.TrimLeft(lit.Value, "#"), `"`) {
		return "", nil, false
	}
	value, err := literal.Unquote(lit.Value)
	if err != nil {
		return "", nil, false
	}
	return id.Name, []string{value}, true
}

// bodyType matches #Def or [#Def, ...#Def] (with an optional CUE v0.18 `...`
// explicitopen spread on #Def), the forms a helper uses to require a field
// without narrowing it.
func bodyType(e ast.Expr) (def string, list, ok bool) {
	if p, isPost := e.(*ast.PostfixExpr); isPost && p.Op == token.ELLIPSIS {
		e = p.X
	}
	switch v := e.(type) {
	case *ast.Ident:
		if strings.HasPrefix(v.Name, "#") {
			return strings.TrimPrefix(v.Name, "#"), false, true
		}
	case *ast.ListLit:
		if len(v.Elts) != 2 {
			return "", false, false
		}
		first, ok := v.Elts[0].(*ast.Ident)
		if !ok || !strings.HasPrefix(first.Name, "#") {
			return "", false, false
		}
		rest, ok := v.Elts[1].(*ast.Ellipsis)
		if !ok {
			return "", false, false
		}
		if id, ok := rest.Type.(*ast.Ident); !ok || id.Name != first.Name {
			return "", false, false
		}
		return strings.TrimPrefix(first.Name, "#"), true, true
	}
	return "", false, false
}

// CUE CONVERTER WORKAROUND: applyHelperRules restores the hidden helpers'
// rules that stripComprehensions had to remove, and reports each rule it
// cannot project faithfully the same way Prep reports dropped conditionals.
func (c *Converter) applyHelperRules(doc *openapi3.T) error {
	skipped, err := applyHelperRulesTyped(doc, c.prep, c.value)
	if err != nil {
		return err
	}
	if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "cue2openapi: %d hidden-helper rule(s) were not projected because OpenAPI would not match the CUE:\n", len(skipped))
		for _, s := range skipped {
			fmt.Fprintf(os.Stderr, "  %s\n", s)
		}
	}
	return nil
}

// applyHelperRulesTyped attaches each translated helper rule to the schema the
// helper extends, as an extra allOf branch. The helpers only exist because Go
// code generation cannot handle conditionals, so their rules are the base
// type's real rules: an AssessmentLog without a start time is just as invalid
// on its own. collapseHelperSchemasTyped then points every use of a helper at
// that base, so the uses carry the rules too. It must run before the collapse,
// which deletes the helper schemas this reads.
//
// A rule that would not mean exactly what the CUE means is left out, and
// returned as a note, so generation never fails on account of a rule it could
// previously only omit.
func applyHelperRulesTyped(doc *openapi3.T, prep *prepInfo, v cue.Value) ([]string, error) {
	rules := prep.HelperRules
	if len(rules) == 0 {
		return nil, nil
	}
	defaults, err := fieldDefaults(v)
	if err != nil {
		return nil, err
	}
	bases, err := helperBases(doc.Components.Schemas)
	if err != nil {
		return nil, err
	}
	helpersPerBase := map[string]int{}
	for _, base := range bases {
		helpersPerBase[base]++
	}
	var usedDirectly map[string]bool
	if len(prep.DefUses) > 0 {
		usedDirectly = basesUsedDirectlyFromAST(bases, prep.DefUses)
	} else {
		usedDirectly, err = basesUsedDirectly(doc, bases)
		if err != nil {
			return nil, err
		}
	}
	var skipped []string
	byBase := map[string][]helperRule{}
	for helper, hr := range rules {
		base, emitted := bases[helper]
		for _, r := range hr {
			var reason string
			switch {
			case !emitted:
				reason = "the encoder emitted no schema for it"
			case helpersPerBase[base] > 1:
				// Every helper of a base collapses onto it, so a rule placed
				// there would also bind the uses of the others.
				reason = fmt.Sprintf("#%s is extended by more than one helper", base)
			case usedDirectly[base]:
				// A rule placed on the base would also bind that use, which
				// the CUE leaves without the helper's rules.
				reason = fmt.Sprintf("#%s is also used without #%s", base, helper)
			default:
				reason = unprojectableReason(doc.Components.Schemas, v, defaults, base, r)
			}
			if reason != "" {
				skipped = append(skipped, fmt.Sprintf("%s: #%s: %s", r.pos, helper, reason))
				continue
			}
			byBase[base] = append(byBase[base], r)
		}
	}
	slices.Sort(skipped)
	for base, hr := range byBase {
		s := doc.Components.Schemas[base].Value
		s.AllOf = append(s.AllOf, helperRuleBranches(hr)...)
	}
	return skipped, nil
}

func helpersByBase(bases map[string]string) map[string]map[string]bool {
	helpersOf := map[string]map[string]bool{}
	for helper, base := range bases {
		if helpersOf[base] == nil {
			helpersOf[base] = map[string]bool{}
		}
		helpersOf[base][helper] = true
	}
	return helpersOf
}

// basesUsedDirectlyFromAST detects whether any base schema in bases is
// referenced in CUE outside its own strict helpers and without a strict helper
// of that base on the same field/declaration.
func basesUsedDirectlyFromAST(bases map[string]string, defUses []defUseGroup) map[string]bool {
	helpersOf := helpersByBase(bases)
	used := map[string]bool{}
	for _, g := range defUses {
		present := map[string]bool{}
		for _, d := range g.defs {
			present[d] = true
		}
		for _, d := range g.defs {
			helpers := helpersOf[d]
			if len(helpers) == 0 {
				continue
			}
			if g.isTopConj && bases[g.owner] == d {
				continue
			}
			paired := false
			for h := range helpers {
				if present[h] {
					paired = true
					break
				}
			}
			if !paired {
				used[d] = true
			}
		}
	}
	return used
}

// pairedListBases returns base schemas used in list fields paired with one of
// their strict helpers and never used without a strict helper, so OpenAPI
// list item schemas preserve `allOf: [$ref]` when CUE simplifies the conjunction.
func pairedListBases(bases map[string]string, defUses []defUseGroup) map[string]bool {
	paired := map[string]bool{}
	if len(defUses) == 0 {
		return paired
	}
	usedDirectly := basesUsedDirectlyFromAST(bases, defUses)
	helpersOf := helpersByBase(bases)
	for _, g := range defUses {
		if !g.isList {
			continue
		}
		present := map[string]bool{}
		for _, d := range g.defs {
			present[d] = true
		}
		for _, d := range g.defs {
			if usedDirectly[d] {
				continue
			}
			for h := range helpersOf[d] {
				if present[h] {
					paired[d] = true
				}
			}
		}
	}
	return paired
}

// basesUsedDirectly returns each base in bases that a schema references other
// than through one of its helpers. Where the encoder folds a field declared
// with both into a reference to the base alone, the base counts as used
// directly, so the rule is skipped and reported rather than over-applied.
func basesUsedDirectly(doc *openapi3.T, bases map[string]string) (map[string]bool, error) {
	helperBase := map[*openapi3.Schema]string{}
	isBase := map[string]bool{}
	for helper, base := range bases {
		helperBase[doc.Components.Schemas[helper].Value] = base
		isBase[base] = true
	}
	baseRef := func(ref *openapi3.SchemaRef) string {
		if ref == nil || ref.Ref == "" || !isBase[strings.TrimPrefix(ref.Ref, refPrefix)] {
			return ""
		}
		return strings.TrimPrefix(ref.Ref, refPrefix)
	}
	used := map[string]bool{}
	err := walkOpenAPISchemas(doc, func(s *openapi3.Schema) error {
		// A base is not used on its own where an allOf also holds one of its
		// helpers: a helper extends its base that way, and a field declared
		// with both, `f: [#B, ...#B]` beside `f: [#_BStrict, ...#_BStrict]`,
		// is encoded that way too.
		unified := map[string]bool{helperBase[s]: true}
		for _, ref := range s.AllOf {
			if ref.Ref != "" {
				if base, ok := bases[strings.TrimPrefix(ref.Ref, refPrefix)]; ok {
					unified[base] = true
				}
			}
		}
		for _, ref := range s.AllOf {
			if base := baseRef(ref); base != "" && !unified[base] {
				used[base] = true
			}
		}
		others := append(append(openapi3.SchemaRefs{s.Items}, s.AnyOf...), s.OneOf...)
		for _, p := range s.Properties {
			others = append(others, p)
		}
		for _, ref := range others {
			if base := baseRef(ref); base != "" {
				used[base] = true
			}
		}
		return nil
	})
	return used, err
}

// helperRuleBranches renders each rule as an allOf branch that passes when the
// rule's condition does not hold or its field is present.
func helperRuleBranches(rules []helperRule) openapi3.SchemaRefs {
	var out openapi3.SchemaRefs
	for _, r := range rules {
		unless := &openapi3.Schema{Required: []string{r.subject}}
		if !r.absent {
			values := make([]any, len(r.values))
			for i, v := range r.values {
				values[i] = v
			}
			unless = &openapi3.Schema{Properties: openapi3.Schemas{
				r.subject: {Value: &openapi3.Schema{Type: &openapi3.Types{openapi3.TypeString}, Enum: values}},
			}}
		}
		out = append(out, &openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{
			{Value: unless},
			{Value: &openapi3.Schema{Required: []string{r.field}}},
		}}})
	}
	return out
}

// unprojectableReason returns why projecting r onto base as "subject absent,
// or one of values; otherwise field required" would not say what the CUE
// says, or "" when it would.
func unprojectableReason(schemas openapi3.Schemas, v cue.Value, defaults map[string]any, base string, r helperRule) string {
	props, required, err := typedResolved(base, schemas, map[string]bool{})
	if err != nil {
		return err.Error()
	}
	if props[r.subject] == nil {
		return fmt.Sprintf("#%s does not declare %s", base, r.subject)
	}
	// A default fills the field in CUE but is only advertised in OpenAPI, so
	// conditions on it, and requirements of it, would read differently.
	if _, ok := defaults[base+"."+r.subject]; ok {
		return fmt.Sprintf("%s has a default in #%s", r.subject, base)
	}
	// With an absent subject the CUE comparison never succeeds, while an enum
	// branch in OpenAPI passes vacuously. The two only agree when the base
	// already requires the subject.
	if !r.absent && !required[r.subject] {
		return fmt.Sprintf("%s is optional in #%s", r.subject, base)
	}
	field := props[r.field]
	if field == nil {
		return fmt.Sprintf("#%s does not declare %s", base, r.field)
	}
	if _, ok := defaults[base+"."+r.field]; ok {
		return fmt.Sprintf("%s has a default in #%s", r.field, base)
	}
	if !declaresType(field, r.def, r.list) {
		return fmt.Sprintf("#%s declares %s differently from the rule", base, r.field)
	}
	// `field: #Def` only means "field must be present" when #Def cannot be
	// made concrete without data, as a default or an all-optional struct can.
	def := v.LookupPath(cue.ParsePath("#" + r.def))
	if !def.Exists() {
		return fmt.Sprintf("#%s is not a definition in this package", r.def)
	}
	if def.Validate(cue.Concrete(true)) == nil {
		return fmt.Sprintf("#%s is satisfied without data, so %s is not effectively required", r.def, r.field)
	}
	return ""
}

// declaresType reports whether field is a reference to def, or with list set,
// a non-empty array of def. A nullable field also allows null, which the rule
// does not.
func declaresType(field *openapi3.SchemaRef, def string, list bool) bool {
	if !list {
		return refName(field) == def
	}
	return field.Value != nil && !field.Value.Nullable && field.Value.Type.Is("array") &&
		field.Value.MinItems >= 1 && refName(field.Value.Items) == def
}

// refName returns the schema name a reference points to, looking through the
// single-element allOf the encoder sometimes wraps a reference in.
func refName(ref *openapi3.SchemaRef) string {
	if ref == nil {
		return ""
	}
	if ref.Ref != "" {
		return strings.TrimPrefix(ref.Ref, refPrefix)
	}
	if ref.Value != nil && !ref.Value.Nullable && len(ref.Value.AllOf) == 1 {
		return refName(ref.Value.AllOf[0])
	}
	return ""
}
