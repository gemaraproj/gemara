// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type fixtureManifest struct {
	Fixtures []struct {
		Files       []string `yaml:"files"`
		Definition  string   `yaml:"definition"`
		Description string   `yaml:"description"`
		Schema      struct {
			Expect string `yaml:"expect"`
		} `yaml:"schema"`
	} `yaml:"fixtures"`
}

// cueOnlyBadFixtures lists `expect: invalid` fixtures in test/test-data/fixtures.yaml
// that only `cue vet` can reject because Draft 2020-12 JSON Schema cannot express the
// rule they violate. The test fails if any listed fixture is actually rejected by JSON
// Schema (meaning the entry is stale) or if any unlisted bad fixture passes.
// cueOnlyBadFixtures lists `expect: invalid` fixtures in test/test-data/fixtures.yaml
// that only `cue vet` can reject because Draft 2020-12 JSON Schema cannot express the
// rule they violate. The test fails if any listed fixture is actually rejected by JSON
// Schema (meaning the entry is stale) or if any unlisted bad fixture passes.
var cueOnlyBadFixtures = map[string]string{
	// Uniqueness rules: CUE enforces unique IDs/ranks via struct keys or comprehensions.
	"test/test-data/bad-audit-log-evidence-id-repeated-in-list.yaml":    "uniqueness: duplicate evidence id within one evidence list",
	"test/test-data/bad-audit-log-evidence-id-reused.yaml":              "uniqueness: one evidence id naming different items across results",
	"test/test-data/bad-capability-duplicate-id.yaml":                   "uniqueness: duplicate capability id",
	"test/test-data/bad-catalog-duplicate-group-id.yaml":                "uniqueness: duplicate group id",
	"test/test-data/bad-control-catalog-duplicate-control-id.yaml":      "uniqueness: duplicate control id",
	"test/test-data/bad-evaluation-log-evidence-id-repeated-in-list.yaml": "uniqueness: duplicate evidence id within one evidence list",
	"test/test-data/bad-evaluation-log-evidence-id-reused.yaml":         "uniqueness: one evidence id naming different items across assessments",
	"test/test-data/bad-guidance-duplicate-id.yaml":                     "uniqueness: duplicate guideline id",
	"test/test-data/bad-lexicon-duplicate-term-id.yaml":                 "uniqueness: duplicate term id",
	"test/test-data/bad-mapping-duplicate-id.yaml":                      "uniqueness: duplicate mapping id",
	"test/test-data/bad-metadata-duplicate-applicability-group.yaml":    "uniqueness: duplicate applicability group id",
	"test/test-data/bad-metadata-duplicate-mapping-reference.yaml":      "uniqueness: duplicate mapping reference id",
	"test/test-data/bad-policy-duplicate-accepted-risk-id.yaml":         "uniqueness: duplicate accepted risk id",
	"test/test-data/bad-policy-duplicate-mitigated-risk-id.yaml":        "uniqueness: duplicate mitigated risk id",
	"test/test-data/bad-policy-retention-duplicate-anchor-id.yaml":      "uniqueness: duplicate retention anchor id",
	"test/test-data/bad-policy-retention-duplicate-obligation-id.yaml":  "uniqueness: duplicate retention obligation id",
	"test/test-data/bad-policy-retention-redeclared-collected-at.yaml":  "uniqueness: redeclared reserved collected-at anchor",
	"test/test-data/bad-principle-duplicate-id.yaml":                    "uniqueness: duplicate principle id",
	"test/test-data/bad-risk-catalog-duplicate-rank.yaml":               "uniqueness: duplicate risk rank",
	"test/test-data/bad-risk-catalog-stakeholders-duplicate-party.yaml": "uniqueness: duplicate stakeholder party id",
	"test/test-data/bad-risk-catalog-stakeholders-duplicate-role.yaml":  "uniqueness: duplicate stakeholder role id",
	"test/test-data/bad-risk-duplicate-id.yaml":                         "uniqueness: duplicate risk id",
	"test/test-data/bad-vector-duplicate-id.yaml":                       "uniqueness: duplicate vector id",

	// In-artifact reference rules: CUE validates set membership via list.Contains or equality.
	"test/test-data/bad-audit-log-evidence-source-undeclared.yaml":        "reference: evidence source.reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-audit-log-undeclared-criteria.yaml":               "reference: criteria-reference must be declared in criteria",
	"test/test-data/bad-audit-log-unknown-consulted-role.yaml":            "reference: owner.consulted role must be declared in stakeholders",
	"test/test-data/bad-audit-log-unknown-informed-role.yaml":             "reference: owner.informed role must be declared in stakeholders",
	"test/test-data/bad-audit-log-unknown-responsible-role.yaml":          "reference: owner.responsible role must be declared in stakeholders",
	"test/test-data/bad-capability-invalid-group.yaml":                    "reference: capability group must be declared in groups",
	"test/test-data/bad-catalog-undeclared-extends-reference.yaml":        "reference: catalog extends reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-catalog-undeclared-imports-reference.yaml":        "reference: catalog imports reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-control-invalid-applicability.yaml":               "reference: assessment requirement applicability must be declared in applicability-groups",
	"test/test-data/bad-control-invalid-group.yaml":                       "reference: control group must be declared in groups",
	"test/test-data/bad-control-undeclared-ar-replaced-by.yaml":           "reference: assessment requirement replaced-by reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-control-undeclared-control-replaced-by.yaml":      "reference: control replaced-by reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-control-undeclared-guideline-reference.yaml":      "reference: control guideline reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-control-undeclared-threat-reference.yaml":         "reference: control threat reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-evaluation-log-evidence-source-undeclared.yaml":   "reference: evidence source.reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-evaluation-log-mismatched-reference-id.yaml":      "reference: requirement reference-id must match parent control reference-id",
	"test/test-data/bad-guidance-applicability-without-applicability-groups.yaml": "reference: guideline applicability requires metadata.applicability-groups declared",
	"test/test-data/bad-guidance-dangling-see-also.yaml":                  "reference: see-also must name a declared guideline id",
	"test/test-data/bad-guidance-invalid-applicability.yaml":              "reference: guideline applicability must be declared in applicability-groups",
	"test/test-data/bad-guidance-invalid-group.yaml":                      "reference: guideline group must be declared in groups",
	"test/test-data/bad-guidance-undeclared-exemption-redirect.yaml":      "reference: exemption redirect reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-guidance-undeclared-extends.yaml":                 "reference: guideline extends reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-guidance-undeclared-principle-reference.yaml":     "reference: guideline principle reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-guidance-undeclared-replaced-by.yaml":             "reference: guideline replaced-by reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-guidance-undeclared-vector-reference.yaml":        "reference: guideline vector reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-no-groups.yaml":                                   "reference: control group requires groups declared",
	"test/test-data/bad-policy-accepted-risk-dangling-target.yaml":        "reference: accepted-risk target-id must name a mitigated risk",
	"test/test-data/bad-policy-accepted-risk-target-without-mitigated.yaml": "reference: accepted-risk target-id requires mitigated risks",
	"test/test-data/bad-policy-accountable-without-assignment.yaml":       "reference: accountable role requires a stakeholder assignment",
	"test/test-data/bad-policy-retention-undeclared-anchor.yaml":          "reference: retention obligation anchor must be declared",
	"test/test-data/bad-policy-unknown-consulted-role.yaml":               "reference: contacts.consulted role must be declared in stakeholders",
	"test/test-data/bad-policy-unknown-informed-role.yaml":                "reference: contacts.informed role must be declared in stakeholders",
	"test/test-data/bad-policy-unknown-responsible-role.yaml":             "reference: contacts.responsible role must be declared in stakeholders",
	"test/test-data/bad-policy-unknown-role.yaml":                         "reference: owner role must be declared in stakeholders",
	"test/test-data/bad-principle-invalid-group.yaml":                     "reference: principle group must be declared in groups",
	"test/test-data/bad-risk-catalog-invalid-group.yaml":                  "reference: risk group must be declared in groups",
	"test/test-data/bad-risk-catalog-owner-without-stakeholders.yaml":     "reference: owner requires stakeholders declared",
	"test/test-data/bad-risk-catalog-risk-unknown-consulted-role.yaml":    "reference: risk owner.consulted role must be declared in stakeholders",
	"test/test-data/bad-risk-catalog-risk-unknown-informed-role.yaml":     "reference: risk owner.informed role must be declared in stakeholders",
	"test/test-data/bad-risk-catalog-risk-unknown-responsible-role.yaml":  "reference: risk owner.responsible role must be declared in stakeholders",
	"test/test-data/bad-risk-catalog-risk-unknown-role.yaml":              "reference: risk owner role must be declared in stakeholders",
	"test/test-data/bad-risk-catalog-stakeholders-unknown-party.yaml":     "reference: assignment party must be declared in stakeholders.parties",
	"test/test-data/bad-risk-catalog-stakeholders-unknown-role.yaml":      "reference: assignment role must be declared in stakeholders.roles",
	"test/test-data/bad-risk-undeclared-threat-reference.yaml":            "reference: risk threat reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-threat-invalid-group.yaml":                        "reference: threat group must be declared in groups",
	"test/test-data/bad-threat-undeclared-capability-reference.yaml":      "reference: threat capability reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-threat-undeclared-vector-reference.yaml":          "reference: threat vector reference-id must be declared in metadata.mapping-references",
	"test/test-data/bad-vector-applicability-without-applicability-groups.yaml": "reference: vector applicability requires metadata.applicability-groups declared",
	"test/test-data/bad-vector-invalid-applicability.yaml":                "reference: vector applicability must be declared in applicability-groups",
	"test/test-data/bad-vector-invalid-group.yaml":                        "reference: vector group must be declared in groups",

	// Cross-field conditionals: CUE `if` guards omitted by `cue def --out jsonschema`.
	"test/test-data/bad-enforcement-clear-failed.yaml":                  "conditional: clear disposition cannot cite failed assessment",
	"test/test-data/bad-evaluation-log-evidence-entry-id-not-artifact.yaml": "conditional: evidence source.entry-id requires artifact type",
	"test/test-data/bad-evaluation-log-evidence-payload-with-digest.yaml": "conditional: inline payload forbids source.digest",
	"test/test-data/bad-lifecycle.yaml":                                 "conditional: retired guideline forbids recommendations",
	"test/test-data/bad-policy-retention-collected-at-without-duration.yaml": "conditional: collected-at retention obligation requires duration",
	"test/test-data/fragments/bad-evidence-payload-with-download-url.yaml": "conditional: inline payload forbids source.download-url",
	"test/test-data/fragments/bad-evidence-payload-with-size.yaml":         "conditional: inline payload forbids source.size",
}

// TestGeneratedSchemaRejectsBadFixtures runs every `expect: invalid` fixture in
// test/test-data/fixtures.yaml through the generated JSON Schema.
func TestGeneratedSchemaRejectsBadFixtures(t *testing.T) {
	if _, err := exec.LookPath("cue"); err != nil {
		t.Skip("cue binary not found on PATH; skipping test")
	}
	schemaDir := filepath.Join("..", "..", "..", "..")
	doc, err := NewGenerator(schemaDir).Generate()
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	c := compilerFor(t, doc)

	manifestData, err := os.ReadFile(filepath.Join(schemaDir, "test", "test-data", "fixtures.yaml"))
	if err != nil {
		t.Fatalf("read fixtures.yaml: %v", err)
	}
	var manifest fixtureManifest
	if err := yaml.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatalf("unmarshal fixtures.yaml: %v", err)
	}

	seen := make(map[string]bool)
	for _, row := range manifest.Fixtures {
		if row.Schema.Expect != "invalid" || len(row.Files) != 1 {
			continue
		}
		relPath := row.Files[0]
		seen[relPath] = true
		defName := strings.TrimPrefix(row.Definition, "#")
		if mapped, ok := strictHelpers[defName]; ok {
			defName = mapped
		}

		t.Run(filepath.Base(relPath), func(t *testing.T) {
			sch, err := c.Compile("schema.json#/$defs/" + defName)
			if err != nil {
				t.Fatalf("Compile %s: %v", defName, err)
			}
			err = sch.Validate(loadFixturePath(t, filepath.Join(schemaDir, relPath)))
			reason, isCueOnly := cueOnlyBadFixtures[relPath]
			if err == nil && !isCueOnly {
				t.Errorf("%s (%s) passed JSON Schema %s, but cue vet rejects it; if JSON Schema cannot express this rule, add it to cueOnlyBadFixtures in cmd/internal/cmd/jsonschema/parity_test.go", relPath, row.Description, defName)
			}
			if err != nil && isCueOnly {
				t.Errorf("%s is listed as CUE-only (%s), but JSON Schema rejected it: %v", relPath, reason, err)
			}
		})
	}

	for path := range cueOnlyBadFixtures {
		if !seen[path] {
			t.Errorf("cueOnlyBadFixtures entry %q is not an invalid single-file fixture in fixtures.yaml", path)
		}
	}
}

// TestSchemaFieldByteOrder pins that Schema fields are declared in strictly
// increasing byte order of their JSON tag names so marshaled output keeps
// deterministic sorted key order.
func TestSchemaFieldByteOrder(t *testing.T) {
	typ := reflect.TypeOf(Schema{})
	prev := ""
	for i := range typ.NumField() {
		tag := typ.Field(i).Tag.Get("json")
		if tag == "-" || tag == "" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if prev != "" && prev >= name {
			t.Errorf("Schema field %s (%q) is not in strictly increasing byte order after %q", typ.Field(i).Name, name, prev)
		}
		prev = name
	}
}

func TestSchemaLookupNilSafe(t *testing.T) {
	var nilSchema *Schema
	if got := nilSchema.prop("anything"); got != nil {
		t.Errorf("nil.prop() = %v, want nil", got)
	}
	if got := nilSchema.RefName(); got != "" {
		t.Errorf("nil.RefName() = %q, want empty string", got)
	}
	if nilSchema.isBareRef() {
		t.Errorf("nil.isBareRef() = true, want false")
	}
}

func TestExtractHelperRulesErrorOnMissingGuards(t *testing.T) {
	tmp := t.TempDir()
	g := NewGenerator(tmp)
	if _, _, err := g.extractHelperRules(tmp); err == nil {
		t.Fatal("expected error for empty schema dir, got nil")
	}
}

func TestNormalizeArrayLength(t *testing.T) {
	one := 1
	s := &Schema{
		Properties: map[string]*Schema{
			"list": {Type: "array", MinLength: &one},
			"name": {Type: "string", MinLength: &one},
		},
	}
	s.walk(normalizeArrayLength)

	if l := s.prop("list"); l.MinItems == nil || *l.MinItems != 1 || l.MinLength != nil {
		t.Errorf("array: want minItems 1 and no minLength, got minItems=%v minLength=%v", l.MinItems, l.MinLength)
	}
	if n := s.prop("name"); n.MinLength == nil || n.MinItems != nil {
		t.Errorf("string: want minLength kept, got minItems=%v minLength=%v", n.MinItems, n.MinLength)
	}
}

func compilerFor(t *testing.T, doc *Schema) *jsonschema.Compiler {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	parsed, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("unmarshal schema doc: %v", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("schema.json", parsed); err != nil {
		t.Fatalf("AddResource: %v", err)
	}
	return c
}

func loadFixturePath(t *testing.T, path string) any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var raw any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal yaml: %v", err)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	return v
}
