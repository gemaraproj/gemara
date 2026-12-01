// SPDX-License-Identifier: Apache-2.0

package schema_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/load"
	cuejson "cuelang.org/go/encoding/json"
	cueyaml "cuelang.org/go/encoding/yaml"
)

var schemaValue cue.Value
var schemaCtx *cue.Context

func TestMain(m *testing.M) {
	schemaCtx = cuecontext.New()
	ctx := schemaCtx

	schemaDir, err := filepath.Abs("..")
	if err != nil {
		panic("failed to resolve schema directory: " + err.Error())
	}

	cfg := &load.Config{
		Dir: schemaDir,
	}
	instances := load.Instances([]string{"."}, cfg)
	if len(instances) != 1 {
		panic("expected exactly one CUE instance")
	}

	schemaValue = ctx.BuildInstance(instances[0])
	if schemaValue.Err() != nil {
		panic("failed to build CUE schema: " + schemaValue.Err().Error())
	}

	os.Exit(m.Run())
}

func TestSchemaValidation(t *testing.T) {
	tests := []struct {
		name        string
		file        string
		definition  string
		wantErr     bool
		errContains string
	}{
		// ControlCatalog — positive
		{"valid control catalog YAML", "./test-data/good-ccc.yaml", "#ControlCatalog", false, ""},
		{"valid control catalog JSON", "./test-data/good-ccc.json", "#ControlCatalog", false, ""},
		{"valid OSPS baseline", "./test-data/good-osps.yml", "#ControlCatalog", false, ""},
		{"valid lifecycle catalog", "./test-data/good-lifecycle.yaml", "#ControlCatalog", false, ""},
		{"valid nested control catalog", "./test-data/nested-good-ccc.yaml", "#ControlCatalog", false, ""},

		// GuidanceCatalog — positive
		{"valid AI governance framework", "./test-data/good-aigf.yaml", "#GuidanceCatalog", false, ""},
		{"guidance catalog with exemptions", "./test-data/good-guidance-exemptions.yaml", "#GuidanceCatalog", false, ""},
		{"guideline see-also references across ordering", "./test-data/good-guidance-see-also.yaml", "#GuidanceCatalog", false, ""},
		// PrinciplesCatalog — positive
		{"valid AIGF principles catalog", "./test-data/good-aigf-principles.yaml", "#PrincipleCatalog", false, ""},

		// VectorCatalog — positive
		{"valid AIGF vector catalog", "./test-data/good-aigf-vectors.yaml", "#VectorCatalog", false, ""},
		{"threats with vectors", "./test-data/good-threat-catalog.yaml", "#ThreatCatalog", false, ""},
		{"valid capability catalog", "./test-data/good-capability-catalog.yaml", "#CapabilityCatalog", false, ""},
		{"vector mapping", "./test-data/good-vector-owasp-mapping.yaml", "#MappingDocument", false, ""},

		// AI agent capability catalog and ATR mappings (authored by ATR, validated against Gemara)
		{"valid AI agent capability catalog", "../examples/ai-agent/ai-agent-capability-catalog.yaml", "#CapabilityCatalog", false, ""},
		{"valid ATR categories to capabilities mapping", "../examples/ai-agent/atr-categories-to-capabilities-mapping.yaml", "#MappingDocument", false, ""},

		// RiskCatalog — positive
		{"valid risk catalog", "./test-data/good-risk-catalog.yaml", "#RiskCatalog", false, ""},
		{"valid risk catalog with stakeholders and role assignments", "./test-data/good-risk-catalog-stakeholders.yaml", "#RiskCatalog", false, ""},

		// RiskCatalog — negative
		{"risk catalog with duplicate rank", "./test-data/bad-risk-catalog-duplicate-rank.yaml", "#RiskCatalog", true, `_uniqueRiskRanks."1"`},
		{"risk catalog with empty risks list", "./test-data/bad-risk-empty-risks.yaml", "#RiskCatalog", true, "risks: incompatible list lengths"},
		{"risk missing required title", "./test-data/bad-risk-missing-title.yaml", "#RiskCatalog", true, "risks.0.title: incomplete value string"},
		{"risk missing required description", "./test-data/bad-risk-missing-description.yaml", "#RiskCatalog", true, "risks.0.description: incomplete value string"},
		{"risk with invalid severity", "./test-data/bad-risk-invalid-severity.yaml", "#RiskCatalog", true, `risks.0.severity: 4 errors in empty disjunction`},
		{"risk category with invalid appetite", "./test-data/bad-risk-category-invalid-appetite.yaml", "#RiskCatalog", true, `groups.0.appetite: 4 errors in empty disjunction`},
		{"risk catalog with unknown role id in assignments", "./test-data/bad-risk-catalog-stakeholders-unknown-role.yaml", "#RiskCatalog", true, `does not satisfy list.Contains("non-existent-role")`},
		{"risk catalog with unknown party id in assignments", "./test-data/bad-risk-catalog-stakeholders-unknown-party.yaml", "#RiskCatalog", true, `does not satisfy list.Contains("unknown-party")`},
		{"risk catalog with duplicate party id", "./test-data/bad-risk-catalog-stakeholders-duplicate-party.yaml", "#RiskCatalog", true, `_uniquePartyIds."party-1"`},
		{"risk catalog with duplicate role id", "./test-data/bad-risk-catalog-stakeholders-duplicate-role.yaml", "#RiskCatalog", true, `_uniqueRoleIds.accountable`},
		{"risk catalog with unknown role id on risk", "./test-data/bad-risk-catalog-risk-unknown-role.yaml", "#RiskCatalog", true, `does not satisfy list.Contains("unknown-role")`},
		{"risk catalog with owner without stakeholders", "./test-data/bad-risk-catalog-owner-without-stakeholders.yaml", "#RiskCatalog", true, `does not satisfy list.Contains("accountable")`},

		// Policy — positive
		{"valid policy", "./test-data/good-policy.yaml", "#Policy", false, ""},
		{"valid policy with stakeholders and role assignments", "./test-data/good-policy-stakeholders.yaml", "#Policy", false, ""},
		{"valid security policy", "./test-data/good-security-policy.yml", "#Policy", false, ""},
		{"policy with retention floor, ceiling and declared anchor", "./test-data/good-policy-retention.yaml", "#Policy", false, ""},
		{"policy adopting applicability groups", "./test-data/good-policy-applicability-groups.yaml", "#Policy", false, ""},
		{"valid policy with mitigated and accepted risks", "./test-data/good-policy-risks.yaml", "#Policy", false, ""},
		{"valid policy with accepted risks only", "./test-data/good-policy-accepted-only-risks.yaml", "#Policy", false, ""},

		// Policy — negative (applicability)
		{"policy with empty catalog applicability list", "./test-data/bad-policy-empty-catalog-applicability.yaml", "#Policy", true, "imports.catalogs.0.applicability: incompatible list lengths"},

		// Policy — negative
		{"policy with owner without stakeholders", "./test-data/bad-policy-owner-without-stakeholders.yaml", "#Policy", true, `does not satisfy list.Contains("accountable")`},
		{"policy with unknown role id", "./test-data/bad-policy-unknown-role.yaml", "#Policy", true, `does not satisfy list.Contains("unknown-role")`},
		{"policy with accountable role without assignment", "./test-data/bad-policy-accountable-without-assignment.yaml", "#Policy", true, `does not satisfy list.Contains("unassigned-accountable")`},
		{"policy with disallowed field directly under scope", "./test-data/bad-policy-invalid-scope.yaml", "#Policy", true, "scope.technologies: field not allowed"},
		{"policy with empty dimensions list", "./test-data/bad-policy-dimensions-empty.yaml", "#Policy", true, "scope.in.technologies: incompatible list lengths"},
		{"policy implementation plan missing required timeline", "./test-data/bad-policy-plan-missing-timeline.yaml", "#Policy", true, `"implementation-plan"."enforcement-timeline".start: incomplete value`},
		{"policy evaluation method with enforcement type", "./test-data/bad-policy-adherence-invalid-eval-method.yaml", "#Policy", true, `adherence."evaluation-methods".0.type: 2 errors in empty disjunction`},
		{"policy enforcement method with evaluation type", "./test-data/bad-policy-adherence-invalid-enforce-method.yaml", "#Policy", true, `adherence."enforcement-methods".0.type: 2 errors in empty disjunction`},
		{"policy adherence method with invalid mode", "./test-data/bad-policy-adherence-invalid-mode.yaml", "#Policy", true, `adherence."evaluation-methods".0.mode: 2 errors in empty disjunction`},

		// Policy — negative (retention)
		{"retention obligation measured from an undeclared anchor", "./test-data/bad-policy-retention-undeclared-anchor.yaml", "#Policy", true, `does not satisfy list.Contains("employee-separation")`},
		{"retention duration below day precision", "./test-data/bad-policy-retention-subday-duration.yaml", "#Policy", true, `invalid value "PT1H"`},
		{"retention duration with no components", "./test-data/bad-policy-retention-empty-duration.yaml", "#Policy", true, `invalid value "P"`},
		{"retention obligation measured from collected-at with no duration", "./test-data/bad-policy-retention-collected-at-without-duration.yaml", "#Policy", true, "retention obligation RET-PII-MAX is measured from collected-at and must state a duration"},
		{"duplicate retention obligation id", "./test-data/bad-policy-retention-duplicate-obligation-id.yaml", "#Policy", true, `_uniqueRetentionObligationIds."RET-AUDIT-7Y"`},
		{"duplicate retention anchor id", "./test-data/bad-policy-retention-duplicate-anchor-id.yaml", "#Policy", true, `_uniqueRetentionAnchorIds."matter-closed"`},
		{"retention anchor redeclaring collected-at", "./test-data/bad-policy-retention-redeclared-collected-at.yaml", "#Policy", true, `_uniqueRetentionAnchorIds."collected-at"`},
		{"policy accepted risk with dangling target-id", "./test-data/bad-policy-accepted-risk-dangling-target.yaml", "#Policy", true, `_targetValidation."1": invalid value ["MIT-ACCESS-01"] (does not satisfy list.Contains("A.9.1.1"))`},
		{"policy accepted risk with target-id but no mitigated risks", "./test-data/bad-policy-accepted-risk-target-without-mitigated.yaml", "#Policy", true, `_targetValidation."0": invalid value [] (does not satisfy list.Contains("MIT-ACCESS-01"))`},
		{"policy with duplicate mitigated risk id", "./test-data/bad-policy-duplicate-mitigated-risk-id.yaml", "#Policy", true, `_uniqueMitigatedRiskIds."MIT-ACCESS-01"`},
		{"policy with duplicate accepted risk id", "./test-data/bad-policy-duplicate-accepted-risk-id.yaml", "#Policy", true, `_uniqueAcceptedRiskIds."ACC-RESIDUAL-01"`},

		// ControlCatalog — negative
		{"invalid YAML", "./test-data/bad.yaml", "#ControlCatalog", true, `conflicting values "shouldn't be a string"`},
		{"invalid JSON", "./test-data/bad.json", "#ControlCatalog", true, "#ControlCatalog.this: field not allowed"},
		{"controls without groups", "./test-data/bad-no-groups.yaml", "#ControlCatalog", true, `_groupValidation."0": invalid value [string] (does not satisfy list.Contains("missing-group"))`},
		{"control catalog with duplicate control id", "./test-data/bad-control-catalog-duplicate-control-id.yaml", "#ControlCatalog", true, `_uniqueControlIds."TC-001"`},
		{"control catalog with empty controls list", "./test-data/bad-control-empty-controls.yaml", "#ControlCatalog", true, "controls: incompatible list lengths"},
		{"control missing required title", "./test-data/bad-control-missing-title.yaml", "#ControlCatalog", true, "controls.0.title: incomplete value string"},
		{"control missing required objective", "./test-data/bad-control-missing-objective.yaml", "#ControlCatalog", true, "controls.0.objective: incomplete value string"},
		{"control with empty assessment requirements list", "./test-data/bad-control-empty-assessment-requirements.yaml", "#ControlCatalog", true, `controls.0."assessment-requirements": incompatible list lengths`},
		{"assessment requirement missing required text", "./test-data/bad-control-requirement-missing-text.yaml", "#ControlCatalog", true, `controls.0."assessment-requirements".0.text: incomplete value string`},
		{"assessment requirement with empty applicability list", "./test-data/bad-control-requirement-empty-applicability.yaml", "#ControlCatalog", true, `controls.0."assessment-requirements".0.applicability: incompatible list lengths`},
		{"retired assessment requirement with recommendation", "./test-data/bad-control-retired-requirement-recommendation.yaml", "#ControlCatalog", true, "#ControlCatalog: explicit error"},

		// MappingDocument — positive
		{"valid mapping document", "./test-data/good-mapping-document.yaml", "#MappingDocument", false, ""},
		{"valid AIGF NIST 800-53 mapping", "./test-data/good-aigf-nist-mapping.yaml", "#MappingDocument", false, ""},
		{"valid mapping document with strength boundaries", "./test-data/good-mapping-strength-boundaries.yaml", "#MappingDocument", false, ""},

		// MappingDocument — negative
		{"invalid mapping document without mapping-references", "./test-data/bad-mapping-document.yaml", "#MappingDocument", true, `metadata."mapping-references".0.id: incomplete value string`},
		{"mapping document with duplicate mapping id", "./test-data/bad-mapping-duplicate-id.yaml", "#MappingDocument", true, `_uniqueMappingIds."DUP-01"`},
		{"mapping missing targets for non-no-match relationship", "./test-data/bad-mapping-no-target.yaml", "#MappingDocument", true, `targets.0."entry-id": incomplete value string`},
		{"mapping target strength below minimum", "./test-data/bad-mapping-strength-below-min.yaml", "#MappingDocument", true, `mappings.0.targets.0.strength: invalid value 0 (out of bound >=1)`},
		{"mapping target strength above maximum", "./test-data/bad-mapping-strength-above-max.yaml", "#MappingDocument", true, `mappings.0.targets.0.strength: invalid value 11 (out of bound <=10)`},
		{"mapping target strength non-integer", "./test-data/bad-mapping-strength-non-integer.yaml", "#MappingDocument", true, `mappings.0.targets.0.strength: conflicting values 5.5 and int`},

		// Lexicon — positive
		{"valid lexicon", "./test-data/good-lexicon.yaml", "#Lexicon", false, ""},

		// Lexicon — negative
		{"lexicon with duplicate term ids", "./test-data/bad-lexicon-duplicate-term-id.yaml", "#Lexicon", true, `_uniqueTermIds."same-id"`},

		// GuidanceCatalog — negative
		{"retired guideline with recommendations", "./test-data/bad-lifecycle.yaml", "#GuidanceCatalog", true, "#GuidanceCatalog: explicit error"},
		{"guidance catalog with duplicate guideline id", "./test-data/bad-guidance-duplicate-id.yaml", "#GuidanceCatalog", true, `_uniqueGuidelineIds."AIR-PREV-001"`},
		{"guideline missing required title", "./test-data/bad-guidance-missing-title.yaml", "#GuidanceCatalog", true, "guidelines.0.title: incomplete value string"},
		{"guideline with empty recommendations list", "./test-data/bad-guidance-empty-recommendations.yaml", "#GuidanceCatalog", true, "guidelines.0.recommendations: incompatible list lengths"},
		{"guideline with empty applicability list", "./test-data/bad-guidance-empty-applicability.yaml", "#GuidanceCatalog", true, "guidelines.0.applicability: incompatible list lengths"},
		{"guideline with empty see-also list", "./test-data/bad-guidance-empty-see-also.yaml", "#GuidanceCatalog", true, `guidelines.0."see-also": incompatible list lengths`},
		{"guideline statement missing required id", "./test-data/bad-guidance-statement-missing-id.yaml", "#GuidanceCatalog", true, "guidelines.0.statements.0.id: incomplete value string"},
		{"guideline statement missing required text", "./test-data/bad-guidance-statement-missing-text.yaml", "#GuidanceCatalog", true, "guidelines.0.statements.0.text: incomplete value string"},
		{"guideline statement with empty recommendations list", "./test-data/bad-guidance-statement-empty-recommendations.yaml", "#GuidanceCatalog", true, "guidelines.0.statements.0.recommendations: incompatible list lengths"},
		{"guidance catalog with empty guidelines list", "./test-data/bad-guidance-empty-list.yaml", "#GuidanceCatalog", true, "guidelines: incompatible list lengths"},
		{"guidance catalog exemption missing description", "./test-data/bad-guidance-exemption-missing-description.yaml", "#GuidanceCatalog", true, "exemptions.0.description: incomplete value string"},
		{"guidance catalog exemption missing reason", "./test-data/bad-guidance-exemption-missing-reason.yaml", "#GuidanceCatalog", true, "exemptions.0.reason: incomplete value string"},
		{"guideline rationale missing importance", "./test-data/bad-guidance-rationale-missing-importance.yaml", "#GuidanceCatalog", true, "guidelines.0.rationale.importance: incomplete value string"},

		// EvaluationLog — positive
		{"valid PVTR baseline scan", "./test-data/pvtr-baseline-scan.yaml", "#EvaluationLog", false, ""},
		{"assessments that never ran omit start", "./test-data/good-evaluation-log-unstarted.yaml", "#EvaluationLog", false, ""},

		// Evidence rules ride on #Evidence and #EvidenceMapping, which both logs use.
		// Their fixtures are evaluation logs so that reshaping the audit — which is
		// happening under #496 — cannot quietly stop them testing evidence. Each
		// negative fixture stands for one rule.
		{"evidence that is addressed, carried, and reused by two assessments", "./test-data/good-evaluation-log-evidence.yaml", "#EvaluationLog", false, ""},
		{"inline payload with a source digest", "./test-data/bad-evaluation-log-evidence-payload-with-digest.yaml", "#EvaluationLog", true, "inline payload cannot also have a source digest"},
		{"one evidence id naming different items in two assessments", "./test-data/bad-evaluation-log-evidence-id-reused.yaml", "#EvaluationLog", true, "names two different evidence items in this log: evaluations.0.assessment-logs.1.evidence.0 differs from evaluations.0.assessment-logs.0.evidence.0"},
		{"one evidence item listed twice in one evidence list", "./test-data/bad-evaluation-log-evidence-id-repeated-in-list.yaml", "#EvaluationLog", true, "appears more than once in one evidence list"},
		{"evidence source that is not declared", "./test-data/bad-evaluation-log-evidence-source-undeclared.yaml", "#EvaluationLog", true, "not declared in metadata.mapping-references"},
		{"evidence with no id reported where the id is missing", "./test-data/bad-evaluation-log-evidence-missing-id.yaml", "#EvaluationLog", true, "evidence.0.id: incomplete value string"},
		{"entry-id on evidence that is not a Gemara artifact", "./test-data/bad-evaluation-log-evidence-entry-id-not-artifact.yaml", "#EvaluationLog", true, "entry-id is only for evidence that is a Gemara artifact"},
		{"evidence reused with an incomplete copy reports what is missing", "./test-data/bad-evaluation-log-evidence-id-reused-incomplete.yaml", "#EvaluationLog", true, "evidence.1.type: incomplete value"},
		{"mapping reference with no id reported where the id is missing", "./test-data/bad-evaluation-log-mapping-reference-missing-id.yaml", "#EvaluationLog", true, "\"mapping-references\".1.id: incomplete value string"},
		{"evaluation log mapping reference url with no scheme", "./test-data/bad-evaluation-log-mapping-reference-url-no-scheme.yaml", "#EvaluationLog", true, `metadata."mapping-references".0.url: invalid value "baseline.openssf.org"`},

		// EvaluationLog — negative
		{"executed assessment missing start", "./test-data/bad-evaluation-log-missing-start.yaml", "#EvaluationLog", true, `"assessment-logs".0.start: incomplete value`},
		{"assessment requirement with mismatched reference-id", "./test-data/bad-evaluation-log-mismatched-reference-id.yaml", "#EvaluationLog", true,  `"assessment-logs".0.requirement."reference-id": conflicting values "control-catalog-ref" and "other-catalog-ref"`},

		// EnforcementLog — positive
		{"valid enforcement log", "./test-data/good-enforcement-log.yaml", "#EnforcementLog", false, ""},

		// EnforcementLog — negative
		{"enforcement action with invalid disposition", "./test-data/bad-enforcement-log.yaml", "#EnforcementLog", true, "actions.0.disposition: 4 errors in empty disjunction"},
		{"enforcement action missing log reference", "./test-data/bad-enforcement-missing-log.yaml", "#EnforcementLog", true, `log."reference-id": incomplete value string`},
		{"clear disposition with failed assessment", "./test-data/bad-enforcement-clear-failed.yaml", "#EnforcementLog", true, `conflicting values "Passed" and "Failed"`},

		// AuditLog — positive
		{"valid audit log", "./test-data/good-audit-log.yaml", "#AuditLog", false, ""},
		{"audit log evidence mapping with both coordinate and entry-id", "./test-data/good-audit-log-coordinate-and-entry-id.yaml", "#AuditLog", false, ""},
		{"audit log evidence with resolved conflicting retention obligations", "./test-data/good-audit-log-retention.yaml", "#AuditLog", false, ""},

		// AuditLog — negative
		{"audit log with unknown role id", "./test-data/bad-audit-log-unknown-role.yaml", "#AuditLog", true, `does not satisfy list.Contains("unknown-role")`},
		{"audit log with owner without stakeholders", "./test-data/bad-audit-log-owner-without-stakeholders.yaml", "#AuditLog", true, `does not satisfy list.Contains("auditor")`},
		{"audit log missing summary criteria and results", "./test-data/bad-audit-log.yaml", "#AuditLog", true, "summary: incomplete value string"},
		{"audit log with duplicate result id", "./test-data/bad-audit-log-duplicate-result-id.yaml", "#AuditLog", true, `_uniqueResultIds."RES-001"`},
		{"audit log evidence source with invalid digest format", "./test-data/bad-audit-log-invalid-digest.yaml", "#AuditLog", true, `invalid value "SHA256:invalidbecauseuppercasealgorithm"`},
		{"audit result referencing undeclared criteria", "./test-data/bad-audit-log-undeclared-criteria.yaml", "#AuditLog", true, `does not satisfy list.Contains("OSPS")`},
		{"audit log evidence with neither payload nor source", "./test-data/bad-audit-log-evidence-neither.yaml", "#AuditLog", true, `evidence.0.source."reference-id": incomplete value string`},
		{"audit log evidence reused with an incomplete copy reports what is missing", "./test-data/bad-audit-log-evidence-id-reused-incomplete.yaml", "#AuditLog", true, "evidence.1.type: incomplete value"},
		{"audit log evidence id naming different items in two results", "./test-data/bad-audit-log-evidence-id-reused.yaml", "#AuditLog", true, "names two different evidence items in this log: results.3.evidence.1 differs from results.1.evidence.0"},
		{"audit log evidence item listed twice in one evidence list", "./test-data/bad-audit-log-evidence-id-repeated-in-list.yaml", "#AuditLog", true, "appears more than once in one evidence list"},
		{"audit log evidence source that is not declared", "./test-data/bad-audit-log-evidence-source-undeclared.yaml", "#AuditLog", true, "not declared in metadata.mapping-references"},
		{"audit log mapping reference with no id reported where the id is missing", "./test-data/bad-audit-log-mapping-reference-missing-id.yaml", "#AuditLog", true, `metadata."mapping-references".4.id: incomplete value string`},
		{"audit log mapping reference url with no scheme", "./test-data/bad-audit-log-url-no-scheme.yaml", "#AuditLog", true, `metadata."mapping-references".1.url: invalid value "baseline.openssf.org"`},
		{"audit log mapping reference url with a non-alphabetic scheme", "./test-data/bad-audit-log-url-invalid-scheme.yaml", "#AuditLog", true, `metadata."mapping-references".1.url: invalid value "2oci://baseline.openssf.org"`},
		{"audit log target uri with no scheme", "./test-data/bad-audit-log-uri-no-scheme.yaml", "#AuditLog", true, `target.uri: invalid value "github.com/gemaraproj/gemara"`},
		{"retention obligation reference without an effective instant", "./test-data/bad-audit-log-retention-missing-effective.yaml", "#AuditLog", true, "obligations.1.effective"},
		{"mutable preservation holds excluded from retention snapshots", "./test-data/bad-audit-log-retention-holds.yaml", "#AuditLog", true, "holds: field not allowed"},
		{"retention block with no obligations", "./test-data/bad-audit-log-retention-empty.yaml", "#AuditLog", true, "obligations"},

		// CapabilityCatalog — negative
		{"capability with invalid group", "./test-data/bad-capability-invalid-group.yaml", "#CapabilityCatalog", true, `_groupValidation."0": invalid value ["container-infrastructure"]`},
		{"capability catalog with duplicate capability id", "./test-data/bad-capability-duplicate-id.yaml", "#CapabilityCatalog", true, `_uniqueCapabilityIds."CAP-001"`},
		{"capability missing required id", "./test-data/bad-capability-missing-id.yaml", "#CapabilityCatalog", true, "capabilities.0.id: incomplete value string"},
		{"capability missing required description", "./test-data/bad-capability-missing-description.yaml", "#CapabilityCatalog", true, "capabilities.0.description: incomplete value string"},
		{"capability catalog with empty capabilities list", "./test-data/bad-capability-empty-capabilities.yaml", "#CapabilityCatalog", true, "capabilities: incompatible list lengths"},

		// Metadata artifact type — negative
		{"metadata with an unknown artifact type", "./test-data/bad-metadata-unknown-artifact-type.yaml", "#Metadata", true, `type: 13 errors in empty disjunction`},
		{"capability metadata with a type belonging to another artifact", "./test-data/bad-capability-artifact-type-wrong-artifact.yaml", "#CapabilityCatalog", true, `metadata.type: conflicting values "CapabilityCatalog" and "Policy"`},

		// ThreatCatalog — negative
		{"threat with invalid group", "./test-data/bad-threat-invalid-group.yaml", "#ThreatCatalog", true, `_groupValidation."0": invalid value ["stride-s"]`},
		{"threat catalog with duplicate threat id", "./test-data/bad-threat-duplicate-id.yaml", "#ThreatCatalog", true, `_uniqueThreatIds."THR-001"`},
		{"threat missing id", "./test-data/bad-threat-missing-id.yaml", "#ThreatCatalog", true, "threats.0.id: incomplete value string"},
		{"threat missing title", "./test-data/bad-threat-missing-title.yaml", "#ThreatCatalog", true, "threats.0.title: incomplete value string"},
		{"threat missing description", "./test-data/bad-threat-missing-description.yaml", "#ThreatCatalog", true, "threats.0.description: incomplete value string"},
		{"threat missing group", "./test-data/bad-threat-missing-group.yaml", "#ThreatCatalog", true, "threats.0.group: incomplete value string"},
		{"threat with empty capabilities list", "./test-data/bad-threat-empty-capabilities.yaml", "#ThreatCatalog", true, "threats.0.capabilities: incompatible list lengths"},
		{"threat with empty vectors list", "./test-data/bad-threat-empty-vectors.yaml", "#ThreatCatalog", true, "threats.0.vectors: incompatible list lengths"},
		{"threat catalog with empty threats list", "./test-data/bad-threat-empty-threats.yaml", "#ThreatCatalog", true, "threats: incompatible list lengths"},

		// VectorCatalog — negative
		{"vector with invalid group", "./test-data/bad-vector-invalid-group.yaml", "#VectorCatalog", true, `_groupValidation."0": invalid value ["prompt-injection"]`},
		{"vector catalog with duplicate vector id", "./test-data/bad-vector-duplicate-id.yaml", "#VectorCatalog", true, `_uniqueVectorIds."VEC-001"`},
		{"vector missing id", "./test-data/bad-vector-missing-id.yaml", "#VectorCatalog", true, "vectors.0.id: incomplete value string"},
		{"vector catalog with empty vectors list", "./test-data/bad-vector-empty-list.yaml", "#VectorCatalog", true, "vectors: incompatible list lengths"},

		// PrincipleCatalog — negative
		{"principle with invalid group", "./test-data/bad-principle-invalid-group.yaml", "#PrincipleCatalog", true, `_groupValidation."0": invalid value ["data-protection"]`},
		{"principle catalog with duplicate principle id", "./test-data/bad-principle-duplicate-id.yaml", "#PrincipleCatalog", true, `_uniquePrinciplesIds."PRIN-001"`},
		{"principle missing description", "./test-data/bad-principle-missing-description.yaml", "#PrincipleCatalog", true, "principles.0.description: incomplete value string"},
		{"principle catalog with empty principles list", "./test-data/bad-principle-empty-list.yaml", "#PrincipleCatalog", true, "principles: incompatible list lengths"},

		// ControlCatalog — negative (group validation)
		{"control with invalid group", "./test-data/bad-control-invalid-group.yaml", "#ControlCatalog", true, `_groupValidation."0": invalid value ["access-control"]`},
		{"control with invalid applicability", "./test-data/bad-control-invalid-applicability.yaml", "#ControlCatalog", true, `_applicabilityValidation."0-0-0": invalid value ["production"]`},

		// RiskCatalog — negative (group validation)
		{"risk with invalid group", "./test-data/bad-risk-catalog-invalid-group.yaml", "#RiskCatalog", true, `_groupValidation."0": invalid value ["CAT-SECURITY"]`},
		{"risk catalog with duplicate risk id", "./test-data/bad-risk-duplicate-id.yaml", "#RiskCatalog", true, `_uniqueRiskIds."RISK-001"`},

		// Catalog & Metadata collection uniqueness — negative
		{"catalog with duplicate group id", "./test-data/bad-catalog-duplicate-group-id.yaml", "#ControlCatalog", true, `_uniqueGroupIds."GRP-ACCESS"`},
		{"metadata with duplicate mapping reference id", "./test-data/bad-metadata-duplicate-mapping-reference.yaml", "#MappingDocument", true, `_uniqueRefIds."NIST-800-53"`},
		{"metadata with duplicate applicability group id", "./test-data/bad-metadata-duplicate-applicability-group.yaml", "#ControlCatalog", true, `_uniqueGroupsIds."cloud-production"`},

		// GuidanceCatalog — negative (group validation)
		{"guideline with invalid group", "./test-data/bad-guidance-invalid-group.yaml", "#GuidanceCatalog", true, `_groupValidation."0": invalid value ["PREV"]`},
		{"guideline with invalid applicability", "./test-data/bad-guidance-invalid-applicability.yaml", "#GuidanceCatalog", true, `_applicabilityValidation."0-0": invalid value ["cloud-native"]`},
		{"guideline with dangling see-also reference", "./test-data/bad-guidance-dangling-see-also.yaml", "#GuidanceCatalog", true, `_seeAlsoValidation."0-0": invalid value ["GL-001"]`},

		// VectorCatalog — negative (applicability validation)
		{"vector with invalid applicability", "./test-data/bad-vector-invalid-applicability.yaml", "#VectorCatalog", true, `_applicabilityValidation."0-0": invalid value ["cloud-infrastructure"]`},

		// ControlCatalog — edge cases
		{"empty nested catalog", "./test-data/nested-empty.yaml", "#ControlCatalog", false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(tt.file)
			if err != nil {
				t.Fatalf("read %s: %v", tt.file, err)
			}

			def := schemaValue.LookupPath(cue.ParsePath(tt.definition))
			if def.Err() != nil {
				t.Fatalf("lookup %s: %v", tt.definition, def.Err())
			}

			var validationErr error
			switch {
			case strings.HasSuffix(tt.file, ".json"):
				validationErr = cuejson.Validate(data, def)
			case strings.HasSuffix(tt.file, ".yaml"), strings.HasSuffix(tt.file, ".yml"):
				validationErr = cueyaml.Validate(data, def)
			default:
				t.Fatalf("unsupported file extension: %s", tt.file)
			}

			if tt.wantErr && validationErr == nil {
				t.Error("expected validation error, got nil")
			}
			if !tt.wantErr && validationErr != nil {
				t.Errorf("unexpected validation error: %v", validationErr)
			}
			if tt.errContains != "" && validationErr != nil {
				if !strings.Contains(validationErr.Error(), tt.errContains) {
					t.Errorf("error %q does not contain %q", validationErr.Error(), tt.errContains)
				}
			}
		})
	}
}

// TestSchemaValidationErrorsExclude covers what the table above cannot: an
// invalid document must fail for its own reason, and not also report errors
// against parts of it that are valid. Each row names a message that must not
// appear anywhere in the document's errors.
func TestSchemaValidationErrorsExclude(t *testing.T) {
	tests := []struct {
		name       string
		file       string
		definition string
		excludes   string
	}{
		{"one bad mapping reference does not make audit evidence undeclared", "./test-data/bad-audit-log-url-no-scheme.yaml", "#AuditLog", "not declared in metadata.mapping-references"},
		{"one bad mapping reference does not make evaluation evidence undeclared", "./test-data/bad-evaluation-log-mapping-reference-url-no-scheme.yaml", "#EvaluationLog", "not declared in metadata.mapping-references"},
		{"evidence with neither payload nor source is reported as missing its source", "./test-data/bad-audit-log-evidence-neither.yaml", "#AuditLog", "invalid left-hand value"},
		{"a mapping reference with no id does not make audit evidence undeclared", "./test-data/bad-audit-log-mapping-reference-missing-id.yaml", "#AuditLog", "not declared in metadata.mapping-references"},
		{"a mapping reference with no id does not make evaluation evidence undeclared", "./test-data/bad-evaluation-log-mapping-reference-missing-id.yaml", "#EvaluationLog", "not declared in metadata.mapping-references"},
		{"an incomplete reused audit evidence item does not hide other errors", "./test-data/bad-audit-log-evidence-id-reused-incomplete.yaml", "#AuditLog", "invalid right-hand value"},
		{"an incomplete reused evaluation evidence item does not hide other errors", "./test-data/bad-evaluation-log-evidence-id-reused-incomplete.yaml", "#EvaluationLog", "invalid right-hand value"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(tt.file)
			if err != nil {
				t.Fatalf("read %s: %v", tt.file, err)
			}

			def := schemaValue.LookupPath(cue.ParsePath(tt.definition))
			if def.Err() != nil {
				t.Fatalf("lookup %s: %v", tt.definition, def.Err())
			}

			// Validate stops at the first error. Unify and validate the whole
			// document instead, so every error it has is reported.
			file, err := cueyaml.Extract(tt.file, data)
			if err != nil {
				t.Fatalf("parse %s: %v", tt.file, err)
			}
			validationErr := def.Unify(schemaCtx.BuildFile(file)).Validate(cue.All(), cue.Concrete(true))
			if validationErr == nil {
				t.Fatal("expected validation error, got nil")
			}
			if details := cueerrors.Details(validationErr, nil); strings.Contains(details, tt.excludes) {
				t.Errorf("errors contain %q:\n%s", tt.excludes, details)
			}
		})
	}
}
