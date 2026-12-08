// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"fmt"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/load"
	"cuelang.org/go/cue/token"
)

// relaxControlEvaluationAssessmentLogs scopes the relaxed requirement.reference-id rule to
// assessment-logs items under ControlEvaluation, matching CUE's behavior where
// requirement."reference-id" is derived from the parent control within ControlEvaluation
// (evaluationlog.cue:27-29). Standalone AssessmentLog definitions retain strict EntryMapping requirements.
func relaxControlEvaluationAssessmentLogs(defs map[string]*Schema) {
	ce, al := defs["ControlEvaluation"], defs["AssessmentLog"]
	logs := ce.prop("assessment-logs")
	if logs == nil || al == nil {
		return
	}

	scoped := al.clone()
	if scoped.Properties != nil {
		scoped.Properties["requirement"] = &Schema{
			Type:                 "object",
			Description:          "Requirement should map to the assessment requirement for this assessment.",
			AdditionalProperties: boolPtr(false),
			Properties: map[string]*Schema{
				"entry-id": {
					Type:        "string",
					Description: "entry-id is the identifier being mapped to in the referenced artifact",
				},
				"reference-id": {
					Type:        "string",
					Description: "reference-id is the id for a MappingReference entry in the artifact's metadata",
				},
				"remarks": {
					Type:        "string",
					Description: "remarks is prose describing the mapping relationship",
				},
			},
			Required: []string{"entry-id"},
		}
	}

	if logs.AllOf == nil {
		ce.Properties["assessment-logs"] = withRefReplaced(logs, "AssessmentLog", scoped)
		return
	}
	var kept []*Schema
	for _, item := range logs.AllOf {
		if isReferenceIDRule(item) {
			continue
		}
		kept = append(kept, withRefReplaced(item, "AssessmentLog", scoped))
	}
	logs.AllOf = kept
}

// isReferenceIDRule reports whether item is the cross-field rule tying each
// log's requirement.reference-id to the control, which JSON Schema cannot express.
func isReferenceIDRule(item *Schema) bool {
	if item.Items.prop("requirement").prop("reference-id") != nil {
		return true
	}
	return strings.Contains(item.Description, "control reference") ||
		strings.Contains(item.Description, "reference-id")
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
func (g *Generator) extractHelperRules(absDir string) (unexecuted []string, noMatch []string) {
	insts := load.Instances([]string{"."}, &load.Config{Dir: absDir})
	if len(insts) == 0 || insts[0].Err != nil {
		return []string{"Not Run", "Unknown", "Not Applicable"}, []string{"no-match"}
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
		unexecuted = []string{"Not Run", "Unknown", "Not Applicable"}
	}
	if len(noMatch) == 0 {
		noMatch = []string{"no-match"}
	}
	return unexecuted, noMatch
}

// applyHelperRules layers the strict validation rules from hidden helper definitions
// (#_AssessmentLogStrict, #_EvidenceStrict, #_MappingStrict) onto their respective
// base definitions (AssessmentLog, Evidence, Mapping). This ensures JSON Schema validation
// stays aligned with CUE and OpenAPI (ref: #537).
func (g *Generator) applyHelperRules(defs map[string]*Schema, absDir string) error {
	unexecuted, noMatch := g.extractHelperRules(absDir)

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
