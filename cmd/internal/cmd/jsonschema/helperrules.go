// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"fmt"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/load"
	"cuelang.org/go/cue/token"
)

// relaxControlEvaluationAssessmentLogs makes requirement.reference-id optional
// for assessment logs inside a ControlEvaluation, where CUE fills it in from
// the parent control (evaluationlog.cue:27-29). Standalone AssessmentLog keeps
// it required.
func relaxControlEvaluationAssessmentLogs(defs map[string]*Schema) error {
	logs := defs["ControlEvaluation"].prop("assessment-logs")
	al := defs["AssessmentLog"]
	req := al.prop("requirement")
	mapping := defs[req.RefName()]
	if logs == nil || mapping == nil || (logs.AllOf == nil && logs.Items == nil) {
		return fmt.Errorf("expected ControlEvaluation.assessment-logs to be an allOf or array items schema and AssessmentLog.requirement to reference a definition")
	}

	relaxed := mapping.clone()
	relaxed.Description = req.Description
	relaxed.Required = without(relaxed.Required, "reference-id")

	scoped := al.clone()
	scoped.Properties["requirement"] = relaxed

	// CUE's equality rule between each log and the control cannot be expressed
	// in JSON Schema, so it is dropped rather than left to demand reference-id.
	if logs.AllOf != nil {
		var kept []*Schema
		for _, item := range logs.AllOf {
			if item.Items.prop("requirement").prop("reference-id") != nil {
				continue
			}
			kept = append(kept, withRefReplaced(item, "AssessmentLog", scoped))
		}
		logs.AllOf = kept
		return nil
	}

	// CUE v0.18 merges the array conjunctions into a single array schema whose
	// items/prefixItems carry an allOf branch demanding requirement.reference-id.
	if logs.Items != nil {
		logs.Items = scoped.clone()
	}
	for i := range logs.PrefixItems {
		logs.PrefixItems[i] = scoped.clone()
	}
	return nil
}

func without(list []string, v string) []string {
	var out []string
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

// withRefReplaced returns a copy of s in which every schema that is a $ref
// to name is replaced by a copy of with.
func withRefReplaced(s *Schema, name string, with *Schema) *Schema {
	if s.RefName() == name {
		return with.clone()
	}
	c := s.clone()
	c.replaceChildren(func(child *Schema) *Schema {
		return withRefReplaced(child, name, with)
	})
	return c
}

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
	if !isIdent || !isLit || lit.Kind != token.STRING {
		return "", nil, false
	}
	value, err := literal.Unquote(lit.Value)
	if err != nil {
		return "", nil, false
	}
	return id.Name, []string{value}, true
}

// extractHelperRules parses CUE source files in schemaDir to dynamically extract
// the condition values from hidden helper definitions (#_AssessmentLogStrict, #_MappingStrict).
func (g *Generator) extractHelperRules(absDir string) (unexecuted []string, noMatch []string, err error) {
	insts := load.Instances([]string{"."}, &load.Config{Dir: absDir})
	if len(insts) == 0 {
		return nil, nil, fmt.Errorf("loading CUE package in %s: no instances found", absDir)
	}
	if insts[0].Err != nil {
		return nil, nil, fmt.Errorf("loading CUE package in %s: %w", absDir, insts[0].Err)
	}

	for _, f := range insts[0].Files {
		for _, decl := range f.Decls {
			field, ok := decl.(*ast.Field)
			if !ok {
				continue
			}
			labelName, _, err := ast.LabelName(field.Label)
			if err != nil {
				continue
			}

			var walkStruct func(ast.Node)
			walkStruct = func(n ast.Node) {
				switch x := n.(type) {
				case *ast.BinaryExpr:
					if x.Op == token.AND {
						walkStruct(x.X)
						walkStruct(x.Y)
					}
				case *ast.StructLit:
					for _, elt := range x.Elts {
						if comp, ok := elt.(*ast.Comprehension); ok {
							for _, clause := range comp.Clauses {
								if ifClause, ok := clause.(*ast.IfClause); ok {
									if subject, vals, ok := excludedValues(ifClause.Condition); ok {
										if labelName == "#_AssessmentLogStrict" && subject == "result" {
											unexecuted = vals
										} else if labelName == "#_MappingStrict" && subject == "relationship" {
											noMatch = vals
										}
									}
								}
							}
						}
					}
				}
			}
			walkStruct(field.Value)
		}
	}

	if len(unexecuted) == 0 {
		return nil, nil, fmt.Errorf("extracting #_AssessmentLogStrict result guard in %s: not found", absDir)
	}
	if len(noMatch) == 0 {
		return nil, nil, fmt.Errorf("extracting #_MappingStrict relationship guard in %s: not found", absDir)
	}
	return unexecuted, noMatch, nil
}

// applyHelperRules layers the strict validation rules from hidden helper definitions
// (#_AssessmentLogStrict, #_EvidenceStrict, #_MappingStrict) onto their respective
// base definitions (AssessmentLog, Evidence, Mapping). This ensures JSON Schema validation
// stays aligned with CUE and OpenAPI (ref: #537).
func (g *Generator) applyHelperRules(defs map[string]*Schema, absDir string) error {
	unexecuted, noMatch, err := g.extractHelperRules(absDir)
	if err != nil {
		return err
	}

	rules := []struct {
		def  string
		rule *Schema
	}{
		// #_AssessmentLogStrict: start is required unless the assessment did not execute.
		{"AssessmentLog", anyOf(
			&Schema{Properties: map[string]*Schema{"result": {Type: "string", Enum: stringEnum(unexecuted)}}},
			&Schema{Required: []string{"start"}},
		)},
		// #_EvidenceStrict: at least one of payload or source is present.
		{"Evidence", anyOf(
			&Schema{Required: []string{"payload"}},
			&Schema{Required: []string{"source"}},
		)},
		// #_MappingStrict: targets are required unless the relationship is no-match.
		{"Mapping", anyOf(
			&Schema{Properties: map[string]*Schema{"relationship": {Type: "string", Enum: stringEnum(noMatch)}}},
			&Schema{Required: []string{"targets"}},
		)},
	}

	for _, r := range rules {
		def := defs[r.def]
		if def == nil {
			return fmt.Errorf("required definition %s missing from defs", r.def)
		}
		def.AllOf = append(def.AllOf, r.rule)
	}
	return nil
}

func anyOf(branches ...*Schema) *Schema {
	return &Schema{AnyOf: branches}
}
