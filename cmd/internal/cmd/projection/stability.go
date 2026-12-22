// SPDX-License-Identifier: Apache-2.0

package projection

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/ast/astutil"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/token"
)

// definitionUse is one place a file names a definition of the package: the
// label of a top-level declaration, or a reference.
type definitionUse struct {
	name string // as written, such as "#Evidence"
	file string // filename, as fileStatuses keys it
	pos  string // source position as basePos prints it, for reports
	decl bool   // the label of a top-level declaration
}

// basePos prints p as file:line:column with the file's base name only, such
// as evaluationlog.cue:142:14, so a report reads the same in every checkout.
func basePos(p token.Pos) string {
	pos := p.Position()
	if pos.Filename != "" {
		pos.Filename = filepath.Base(pos.Filename)
	}
	return pos.String()
}

// definitionUses lists every place files name a package-level definition.
// Prep reads them before prepare strips comprehensions, so a name inside a
// cross-field rule counts too. A definition declared inside another one is
// part of it, so neither its label nor a reference the parser bound to it is
// listed. It fails when a file embeds anything but a struct literal at the
// top level, since which package-level definitions that adds to can't be read
// from the syntax. It also fails when a file declares a top-level field that
// isn't a definition, such as _t or t: any file of the package can refer to
// it, so a stable schema could use one an experimental file declares, and the
// check only follows definitions.
func definitionUses(files []*ast.File) ([]definitionUse, error) {
	var out []definitionUse
	var opaque, fields []string
	for _, f := range files {
		labels := map[*ast.Ident]bool{}
		allLabels := fieldLabels(f)
		o, fs := packageLabels(f.Decls, labels)
		opaque = append(opaque, o...)
		fields = append(fields, fs...)
		astutil.Apply(f, func(c astutil.Cursor) bool {
			id, ok := c.Node().(*ast.Ident)
			if !ok || !isDefinitionName(id.Name) {
				return true
			}
			// x.#Name selects from x, not from this package.
			if sel, ok := c.Parent().Node().(*ast.SelectorExpr); ok && sel.Sel == id {
				return true
			}
			// A label nested in a struct declares a nested definition.
			if allLabels[id] && !labels[id] {
				return true
			}
			// The parser binds a reference to a nested declaration in scope
			// to the struct that declares it. A reference to a package-level
			// definition is bound to its file, or left unbound when another
			// file declares it.
			if _, nested := id.Scope.(*ast.StructLit); nested {
				return true
			}
			out = append(out, definitionUse{name: id.Name, file: f.Filename, pos: basePos(id.Pos()), decl: labels[id]})
			return true
		}, nil)
	}
	var errs []string
	if len(opaque) > 0 {
		errs = append(errs, "only a struct literal can be embedded at the top level of a schema file, so the stable-reference check can see which definitions it adds to:\n  "+strings.Join(opaque, "\n  "))
	}
	if len(fields) > 0 {
		errs = append(errs, "a schema file may not declare a top-level field that isn't a definition (#X, #_X or _#X), since any file of the package can refer to it and the stable-reference check only follows definitions:\n  "+strings.Join(fields, "\n  "))
	}
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "\n"))
	}
	return out, nil
}

// fieldLabels records the label of every field in f, at any depth.
func fieldLabels(f *ast.File) map[*ast.Ident]bool {
	out := map[*ast.Ident]bool{}
	ast.Walk(f, func(n ast.Node) bool {
		if field, ok := n.(*ast.Field); ok {
			if id, ok := unaliased(field.Label).(*ast.Ident); ok {
				out[id] = true
			}
		}
		return true
	}, nil)
	return out
}

// unaliased returns the label an alias such as X=#A: names.
func unaliased(label ast.Label) ast.Label {
	if a, ok := label.(*ast.Alias); ok {
		if l, ok := a.Expr.(ast.Label); ok {
			return l
		}
	}
	return label
}

// packageLabels records the labels that declare package-level definitions:
// those of top-level fields, aliased or not, and of fields in a top-level
// embedded struct or comprehension, which CUE merges into the package the same
// way. It returns the position of each top-level embedding that is anything
// other than a struct literal, such as a reference, a call or a unification,
// since the fields that adds to the package can't be read from the syntax. It
// also returns the position and label of each package-level field that isn't a
// definition.
func packageLabels(decls []ast.Decl, out map[*ast.Ident]bool) (opaque, fields []string) {
	for _, d := range decls {
		switch d := d.(type) {
		case *ast.Field:
			label := unaliased(d.Label)
			if id, ok := label.(*ast.Ident); ok && isDefinitionName(id.Name) {
				out[id] = true
			} else {
				fields = append(fields, basePos(d.Pos())+": "+labelText(label))
			}
		case *ast.EmbedDecl:
			expr := d.Expr
			for p, ok := expr.(*ast.ParenExpr); ok; p, ok = expr.(*ast.ParenExpr) {
				expr = p.X
			}
			if s, ok := expr.(*ast.StructLit); ok {
				o, fs := packageLabels(s.Elts, out)
				opaque, fields = append(opaque, o...), append(fields, fs...)
			} else {
				opaque = append(opaque, basePos(d.Pos()))
			}
		case *ast.Comprehension:
			if s, ok := d.Value.(*ast.StructLit); ok {
				o, fs := packageLabels(s.Elts, out)
				opaque, fields = append(opaque, o...), append(fields, fs...)
			}
		}
	}
	return opaque, fields
}

// labelText prints a label as it is written, such as _t, "a-b" or [string].
// Only the first line of a label written over several lines is kept, so each
// problem stays on one line of the report.
func labelText(label ast.Label) string {
	b, err := format.Node(label)
	if err != nil {
		return fmt.Sprintf("%T", label)
	}
	s := string(b)
	if first, _, multi := strings.Cut(s, "\n"); multi {
		return first + " ..."
	}
	return s
}

func isDefinitionName(name string) bool {
	return strings.HasPrefix(name, "#") || strings.HasPrefix(name, "_#")
}

// isStable reports whether a file status counts as stable for the versioning
// policy. A deprecated schema is still stable, only on its way to being
// replaced, and breaking-check holds it to the same gate.
func isStable(status string) bool {
	return status == "stable" || status == "deprecated"
}

// checkStableReferences holds the schemas to the versioning policy: a stable
// schema may only reference stable types
// (https://gemara.openssf.org/schema/#stable-status), and deprecated counts
// as stable on both sides. CUE merges every declaration of a definition across
// the package, so a definition is only stable when every file declaring part
// of it is stable or deprecated. Each definition a stable or deprecated file
// names, whether it refers to it or declares part of it, must be declared in
// stable or deprecated files only. Otherwise a change to an experimental file
// could change a stable schema, and x-status, which is read from a single
// declaring file, would hide that from breaking-check.
func checkStableReferences(uses []definitionUse, statuses map[string]string) error {
	declaredIn := map[string][]string{}
	for _, u := range uses {
		if u.decl {
			declaredIn[u.name] = append(declaredIn[u.name], u.file)
		}
	}
	reported := map[[4]string]bool{}
	var problems []string
	for _, u := range uses {
		if !isStable(statuses[u.file]) {
			continue
		}
		for _, file := range declaredIn[u.name] {
			status := statuses[file]
			key := [4]string{u.file, u.pos, u.name, file}
			if isStable(status) || reported[key] {
				continue
			}
			reported[key] = true
			problems = append(problems, fmt.Sprintf("%s: %s %s names %s, which %s %s declares", u.pos, statuses[u.file], filepath.Base(u.file), u.name, status, filepath.Base(file)))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("a stable or deprecated schema may only reference stable or deprecated types (https://gemara.openssf.org/schema/#stable-status), so each definition below must be declared in stable or deprecated files only:\n  %s", strings.Join(problems, "\n  "))
}
