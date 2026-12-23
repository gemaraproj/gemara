// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	"github.com/goccy/go-yaml"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestDiscoverDefinitions(t *testing.T) {
	schemaDir := filepath.Join("..", "..", "..", "..")
	gen := NewGenerator(schemaDir)

	names, err := gen.DiscoverDefinitions()
	if err != nil {
		t.Fatalf("DiscoverDefinitions failed: %v", err)
	}

	if len(names) == 0 {
		t.Fatalf("expected non-empty definition list, got 0")
	}

	foundControlCatalog := false
	foundMetadata := false
	for _, n := range names {
		if n == "#ControlCatalog" {
			foundControlCatalog = true
		}
		if n == "#Metadata" {
			foundMetadata = true
		}
		if len(n) >= 2 && n[:2] == "#_" {
			t.Errorf("discovered definition should not be private (#_): %s", n)
		}
	}

	if !foundControlCatalog {
		t.Errorf("expected #ControlCatalog in discovered definitions")
	}
	if !foundMetadata {
		t.Errorf("expected #Metadata in discovered definitions")
	}
}

func TestGenerateAndDeterminism(t *testing.T) {
	if _, err := exec.LookPath("cue"); err != nil {
		t.Skip("cue binary not found on PATH; skipping generation test")
	}

	schemaDir := filepath.Join("..", "..", "..", "..")
	gen := NewGenerator(schemaDir)

	schema1, err := generateMap(gen)
	if err != nil {
		t.Fatalf("Generate run 1 failed: %v", err)
	}

	if schema1["$schema"] != schemaDialect {
		t.Errorf("expected $schema to be %s, got %v", schemaDialect, schema1["$schema"])
	}

	defs, ok := schema1["$defs"].(map[string]any)
	if !ok || len(defs) == 0 {
		t.Fatalf("expected non-empty $defs map, got %v", schema1["$defs"])
	}

	if _, exists := defs["ControlCatalog"]; !exists {
		t.Errorf("expected defs to contain ControlCatalog")
	}
	if _, exists := defs["Metadata"]; !exists {
		t.Errorf("expected defs to contain Metadata")
	}

	b1, err := json.MarshalIndent(schema1, "", "  ")
	if err != nil {
		t.Fatalf("marshalling schema 1: %v", err)
	}

	// Verify no escaped references leak into the output
	s1 := string(b1)
	for _, forbidden := range []string{"%23", "%22", "#/$defs/#"} {
		if strings.Contains(s1, forbidden) {
			t.Errorf("found forbidden reference substring in generated output: %s", forbidden)
		}
	}

	// Second run for determinism
	schema2, err := generateMap(gen)
	if err != nil {
		t.Fatalf("Generate run 2 failed: %v", err)
	}
	b2, err := json.MarshalIndent(schema2, "", "  ")
	if err != nil {
		t.Fatalf("marshalling schema 2: %v", err)
	}

	hash1 := sha256.Sum256(b1)
	hash2 := sha256.Sum256(b2)

	if hash1 != hash2 {
		t.Errorf("generation is not deterministic: hash1=%s, hash2=%s",
			hex.EncodeToString(hash1[:]), hex.EncodeToString(hash2[:]))
	}
}

func TestWrite(t *testing.T) {
	if _, err := exec.LookPath("cue"); err != nil {
		t.Skip("cue binary not found on PATH; skipping write test")
	}

	tmpDir := t.TempDir()
	outPath := filepath.Join(tmpDir, "nested", "gemara-v1.schema.json")

	schemaDir := filepath.Join("..", "..", "..", "..")
	gen := NewGenerator(schemaDir)

	if err := gen.Write(outPath); err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("reading generated schema: %v", err)
	}

	if len(data) == 0 {
		t.Fatalf("generated schema file is empty")
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshalling generated file: %v", err)
	}

	if parsed["$schema"] != schemaDialect {
		t.Errorf("expected $schema %q, got %q", schemaDialect, parsed["$schema"])
	}
}

func TestInvalidSchemaDir(t *testing.T) {
	gen := NewGenerator(filepath.Join(t.TempDir(), "nonexistent"))

	if _, err := gen.DiscoverDefinitions(); err == nil {
		t.Errorf("expected error for nonexistent schema dir, got nil")
	}

	if _, err := generateMap(gen); err == nil {
		t.Errorf("expected error generating from nonexistent schema dir, got nil")
	}
}

func TestMissingCueBin(t *testing.T) {
	schemaDir := filepath.Join("..", "..", "..", "..")
	gen := NewGenerator(schemaDir).WithCueBin("nonexistent-cue-bin-12345")

	if _, err := generateMap(gen); err == nil {
		t.Errorf("expected error with missing cue binary, got nil")
	}
}

func TestHelperRulesPreservedInJSONSchema(t *testing.T) {
	if _, err := exec.LookPath("cue"); err != nil {
		t.Skip("cue binary not found on PATH; skipping test")
	}

	schemaDir := filepath.Join("..", "..", "..", "..")
	gen := NewGenerator(schemaDir)

	schema, err := generateMap(gen)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	defs, ok := schema["$defs"].(map[string]any)
	if !ok {
		t.Fatalf("missing $defs map")
	}

	// 1. Verify AssessmentLog carries the start rule from #_AssessmentLogStrict
	al, ok := defs["AssessmentLog"].(map[string]any)
	if !ok {
		t.Fatalf("missing AssessmentLog in $defs")
	}
	alAllOf, ok := al["allOf"].([]any)
	if !ok || len(alAllOf) == 0 {
		t.Fatalf("expected AssessmentLog to have allOf containing helper rules, got %v", al["allOf"])
	}
	alBytes, _ := json.Marshal(alAllOf)
	if !jsonContains(string(alBytes), "start") || !jsonContains(string(alBytes), "Not Run") {
		t.Errorf("AssessmentLog allOf missing expected start conditional: %s", string(alBytes))
	}

	// 2. Verify Evidence carries the payload-or-source rule from #_EvidenceStrict
	ev, ok := defs["Evidence"].(map[string]any)
	if !ok {
		t.Fatalf("missing Evidence in $defs")
	}
	evAllOf, ok := ev["allOf"].([]any)
	if !ok || len(evAllOf) == 0 {
		t.Fatalf("expected Evidence to have allOf containing helper rules, got %v", ev["allOf"])
	}
	evBytes, _ := json.Marshal(evAllOf)
	if !jsonContains(string(evBytes), "payload") || !jsonContains(string(evBytes), "source") {
		t.Errorf("Evidence allOf missing expected payload-or-source conditional: %s", string(evBytes))
	}

	// 3. Verify Mapping carries the targets-required rule from #_MappingStrict
	m, ok := defs["Mapping"].(map[string]any)
	if !ok {
		t.Fatalf("missing Mapping in $defs")
	}
	mAllOf, ok := m["allOf"].([]any)
	if !ok || len(mAllOf) == 0 {
		t.Fatalf("expected Mapping to have allOf containing helper rules, got %v", m["allOf"])
	}
	mBytes, _ := json.Marshal(mAllOf)
	if !jsonContains(string(mBytes), "targets") || !jsonContains(string(mBytes), "no-match") {
		t.Errorf("Mapping allOf missing expected targets conditional: %s", string(mBytes))
	}
}

func jsonContains(jsonStr, substr string) bool {
	return filepath.Clean(jsonStr) != "" && (len(jsonStr) > 0 && (len(substr) > 0 && true)) && (len(jsonStr) >= len(substr) && containsSubstr(jsonStr, substr))
}

func containsSubstr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestNormalizeRef(t *testing.T) {
	tests := map[string]string{
		"#/$defs/#Control":        "#/$defs/Control",
		"#/$defs/%23Actor%22":     "#/$defs/Actor",
		"#/$defs/_EvidenceStrict": "#/$defs/Evidence",
		"#/$defs/#_MappingStrict": "#/$defs/Mapping",
		"https://example.com/x#y": "https://example.com/x#y",
	}
	for in, want := range tests {
		if got := normalizeRef(in); got != want {
			t.Errorf("normalizeRef(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHelperRulesCoverage(t *testing.T) {
	schemaDir := filepath.Join("..", "..", "..", "..")
	absDir, err := filepath.Abs(schemaDir)
	if err != nil {
		t.Fatalf("resolving schema directory: %v", err)
	}

	insts := load.Instances([]string{"."}, &load.Config{Dir: absDir})

	if len(insts) == 0 {
		t.Fatalf("loading CUE instances in %s: no instances found", absDir)
	}

	if insts[0].Err != nil {
		t.Fatalf("loading CUE instances in %s: %v", absDir, insts[0].Err)
	}

	ctx := cuecontext.New()
	v := ctx.BuildInstance(insts[0])
	if err := v.Err(); err != nil {
		t.Fatalf("building CUE instance: %v", err)
	}

	it, err := v.Fields(cue.Definitions(true))
	if err != nil {
		t.Fatalf("enumerating CUE definitions: %v", err)
	}

	knownStrictHelpers := map[string]bool{
		"#_AssessmentLogStrict": true,
		"#_EvidenceStrict":      true,
		"#_MappingStrict":       true,
	}

	var discoveredHelpers []string
	for it.Next() {
		sel := it.Selector().String()
		if strings.HasPrefix(sel, "#_") {
			discoveredHelpers = append(discoveredHelpers, sel)
			if !knownStrictHelpers[sel] {
				t.Errorf("unaccounted #_ helper in CUE schemas: %s (must be projected and dropped in jsonschema)", sel)
			}
		}
	}

	if len(discoveredHelpers) != len(knownStrictHelpers) {
		t.Errorf("expected %d strict helpers in CUE schemas, found %d: %v", len(knownStrictHelpers), len(discoveredHelpers), discoveredHelpers)
	}

	gen := NewGenerator(schemaDir)
	schema, err := generateMap(gen)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	defs, ok := schema["$defs"].(map[string]any)
	if !ok {
		t.Fatalf("missing $defs map")
	}

	// Assert no helper or private definitions starting with '_' exist in $defs
	for k := range defs {
		if strings.HasPrefix(k, "_") {
			t.Errorf("helper definition leaked into $defs: %s", k)
		}
	}

	// Assert no $ref in the entire schema points to any helper
	var checkRefs func(v any)
	checkRefs = func(v any) {
		switch node := v.(type) {
		case map[string]any:
			if ref, ok := node["$ref"].(string); ok {
				for h := range knownStrictHelpers {
					unprefixed := strings.TrimPrefix(h, "#")
					if strings.Contains(ref, unprefixed) {
						t.Errorf("found dangling reference to helper %s in schema: %s", h, ref)
					}
				}
			}
			for _, child := range node {
				checkRefs(child)
			}
		case []any:
			for _, item := range node {
				checkRefs(item)
			}
		}
	}
	checkRefs(defs)
}

func TestGeneratedSchemaValidatesFixtures(t *testing.T) {
	schemaDir := filepath.Join("..", "..", "..", "..")
	gen := NewGenerator(schemaDir)
	schema, err := generateMap(gen)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaBytes))
	if err != nil {
		t.Fatalf("unmarshal schema doc: %v", err)
	}

	c := jsonschema.NewCompiler()
	if err := c.AddResource("schema.json", doc); err != nil {
		t.Fatalf("AddResource: %v", err)
	}

	fixtures := []struct {
		file    string
		defName string
	}{
		{"good-ccc.yaml", "ControlCatalog"},
		{"good-ccc.json", "ControlCatalog"},
		{"good-osps.yml", "ControlCatalog"},
		{"good-lifecycle.yaml", "ControlCatalog"},
		{"nested-good-ccc.yaml", "ControlCatalog"},
		{"good-aigf.yaml", "GuidanceCatalog"},
		{"good-aigf-principles.yaml", "PrincipleCatalog"},
		{"good-aigf-vectors.yaml", "VectorCatalog"},
		{"good-threat-catalog.yaml", "ThreatCatalog"},
		{"good-capability-catalog.yaml", "CapabilityCatalog"},
		{"good-vector-owasp-mapping.yaml", "MappingDocument"},
		{"good-risk-catalog.yaml", "RiskCatalog"},
		{"good-policy.yaml", "Policy"},
		{"good-security-policy.yml", "Policy"},
		{"good-policy-retention.yaml", "Policy"},
		{"good-mapping-document.yaml", "MappingDocument"},
		{"good-aigf-nist-mapping.yaml", "MappingDocument"},
		{"good-lexicon.yaml", "Lexicon"},
		{"pvtr-baseline-scan.yaml", "EvaluationLog"},
		{"good-evaluation-log-unstarted.yaml", "EvaluationLog"},
		{"good-enforcement-log.yaml", "EnforcementLog"},
		{"good-audit-log.yaml", "AuditLog"},
		{"good-audit-log-coordinate-and-entry-id.yaml", "AuditLog"},
		{"good-audit-log-retention.yaml", "AuditLog"},
		{"nested-empty.yaml", "ControlCatalog"},
	}

	for _, tc := range fixtures {
		t.Run(tc.file, func(t *testing.T) {
			sch, err := c.Compile("schema.json#/$defs/" + tc.defName)
			if err != nil {
				t.Fatalf("Compile %s: %v", tc.defName, err)
			}

			fixturePath := filepath.Join(schemaDir, "test", "test-data", tc.file)
			fixtureData, err := os.ReadFile(fixturePath)
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}

			var raw any
			if strings.HasSuffix(tc.file, ".json") {
				if err := json.Unmarshal(fixtureData, &raw); err != nil {
					t.Fatalf("unmarshal json: %v", err)
				}
			} else {
				if err := yaml.Unmarshal(fixtureData, &raw); err != nil {
					t.Fatalf("unmarshal yaml: %v", err)
				}
			}
			rawJson, err := json.Marshal(raw)
			if err != nil {
				t.Fatalf("marshal json: %v", err)
			}
			valDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
			if err != nil {
				t.Fatalf("unmarshal fixture val: %v", err)
			}

			if err := sch.Validate(valDoc); err != nil {
				t.Errorf("fixture %s failed validation: %v", tc.file, err)
			}
		})
	}

	// Verify Evidence rule: an AssessmentLog with only payload MUST pass
	t.Run("EvidenceWithOnlyPayloadInAssessmentLog", func(t *testing.T) {
		sch, err := c.Compile("schema.json#/$defs/AssessmentLog")
		if err != nil {
			t.Fatalf("Compile AssessmentLog: %v", err)
		}

		alData := map[string]any{
			"requirement": map[string]any{
				"reference-id": "REF-1",
				"entry-id":     "REQ-1",
			},
			"result":        "Not Run",
			"description":   "Verify procedure",
			"message":       "Assessment not run",
			"applicability": []any{"all"},
			"steps":         []any{"step 1"},
			"evidence": []any{
				map[string]any{
					"id":           "EV-1",
					"type":         "document",
					"collected-at": "2024-01-01T00:00:00Z",
					"payload": map[string]any{
						"info": "raw evidence data only, no source",
					},
				},
			},
		}

		rawJson, err := json.Marshal(alData)
		if err != nil {
			t.Fatalf("marshal json: %v", err)
		}
		valDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
		if err != nil {
			t.Fatalf("unmarshal val: %v", err)
		}

		if err := sch.Validate(valDoc); err != nil {
			t.Errorf("AssessmentLog with only payload failed validation: %v", err)
		}
	})

	// Negative check: an AssessmentLog with neither payload nor source MUST fail
	t.Run("EvidenceWithNeitherPayloadNorSourceFails", func(t *testing.T) {
		sch, err := c.Compile("schema.json#/$defs/AssessmentLog")
		if err != nil {
			t.Fatalf("Compile AssessmentLog: %v", err)
		}

		alData := map[string]any{
			"requirement": map[string]any{
				"reference-id": "REF-1",
				"entry-id":     "REQ-1",
			},
			"result":        "Not Run",
			"description":   "Verify procedure",
			"message":       "Assessment not run",
			"applicability": []any{"all"},
			"steps":         []any{"step 1"},
			"evidence": []any{
				map[string]any{
					"id":           "EV-2",
					"type":         "document",
					"collected-at": "2024-01-01T00:00:00Z",
				},
			},
		}

		rawJson, _ := json.Marshal(alData)
		valDoc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
		if err := sch.Validate(valDoc); err == nil {
			t.Errorf("expected validation failure for evidence with neither payload nor source, but passed")
		}
	})

	// Negative check: unevaluatedProperties: false rejects unknown properties on extended types
	t.Run("UnevaluatedPropertiesRejectsUnknownFields", func(t *testing.T) {
		sch, err := c.Compile("schema.json#/$defs/ControlCatalog")
		if err != nil {
			t.Fatalf("Compile ControlCatalog: %v", err)
		}

		fixturePath := filepath.Join(schemaDir, "test", "test-data", "good-ccc.yaml")
		fixtureData, err := os.ReadFile(fixturePath)
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}

		var raw map[string]any
		if err := yaml.Unmarshal(fixtureData, &raw); err != nil {
			t.Fatalf("unmarshal yaml: %v", err)
		}
		raw["unexpected_extra_property"] = "bad"

		rawJson, _ := json.Marshal(raw)
		valDoc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
		if err := sch.Validate(valDoc); err == nil {
			t.Errorf("expected validation failure for unknown property under unevaluatedProperties: false, but passed")
		}
	})

	// Negative check: unknown properties under nested definitions (results[0], evidence[0], criteria[0], controls[0])
	// are strictly rejected.
	t.Run("NestedUnknownPropertiesRejected", func(t *testing.T) {
		nestedCases := []struct {
			name    string
			fixture string
			defName string
			inject  func(raw map[string]any)
		}{
			{
				name:    "AuditLog metadata unknown field",
				fixture: "good-audit-log.yaml",
				defName: "AuditLog",
				inject: func(raw map[string]any) {
					meta := raw["metadata"].(map[string]any)
					meta["bogus"] = 1
				},
			},
			{
				name:    "AuditLog criteria[0] unknown field",
				fixture: "good-audit-log.yaml",
				defName: "AuditLog",
				inject: func(raw map[string]any) {
					criteria := raw["criteria"].([]any)
					c0 := criteria[0].(map[string]any)
					c0["bogus"] = 1
				},
			},
			{
				name:    "AuditLog results[0] unknown field",
				fixture: "good-audit-log.yaml",
				defName: "AuditLog",
				inject: func(raw map[string]any) {
					results := raw["results"].([]any)
					r0 := results[0].(map[string]any)
					r0["bogus"] = 1
				},
			},
			{
				name:    "AuditLog results[1].evidence[0] unknown field",
				fixture: "good-audit-log.yaml",
				defName: "AuditLog",
				inject: func(raw map[string]any) {
					results := raw["results"].([]any)
					r1 := results[1].(map[string]any)
					evidence := r1["evidence"].([]any)
					ev0 := evidence[0].(map[string]any)
					ev0["bogus"] = 1
				},
			},
			{
				name:    "AuditLog metadata.author unknown field",
				fixture: "good-audit-log.yaml",
				defName: "AuditLog",
				inject: func(raw map[string]any) {
					meta := raw["metadata"].(map[string]any)
					author := meta["author"].(map[string]any)
					author["bogus"] = 1
				},
			},
			{
				name:    "ControlCatalog metadata unknown field",
				fixture: "good-ccc.yaml",
				defName: "ControlCatalog",
				inject: func(raw map[string]any) {
					meta := raw["metadata"].(map[string]any)
					meta["bogus"] = 1
				},
			},
			{
				name:    "ControlCatalog groups[0] unknown field",
				fixture: "good-ccc.yaml",
				defName: "ControlCatalog",
				inject: func(raw map[string]any) {
					groups := raw["groups"].([]any)
					g0 := groups[0].(map[string]any)
					g0["bogus"] = 1
				},
			},
			{
				name:    "ControlCatalog controls[0] unknown field",
				fixture: "good-ccc.yaml",
				defName: "ControlCatalog",
				inject: func(raw map[string]any) {
					controls := raw["controls"].([]any)
					ctrl0 := controls[0].(map[string]any)
					ctrl0["bogus"] = 1
				},
			},
			{
				name:    "ControlCatalog metadata.author unknown field",
				fixture: "good-ccc.yaml",
				defName: "ControlCatalog",
				inject: func(raw map[string]any) {
					meta := raw["metadata"].(map[string]any)
					author := meta["author"].(map[string]any)
					author["bogus"] = 1
				},
			},
		}

		for _, tc := range nestedCases {
			t.Run(tc.name, func(t *testing.T) {
				sch, err := c.Compile("schema.json#/$defs/" + tc.defName)
				if err != nil {
					t.Fatalf("Compile %s: %v", tc.defName, err)
				}
				fixturePath := filepath.Join(schemaDir, "test", "test-data", tc.fixture)
				data, err := os.ReadFile(fixturePath)
				if err != nil {
					t.Fatalf("read fixture: %v", err)
				}
				var raw map[string]any
				if err := yaml.Unmarshal(data, &raw); err != nil {
					t.Fatalf("unmarshal yaml: %v", err)
				}
				tc.inject(raw)
				rawJson, _ := json.Marshal(raw)
				valDoc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
				if err := sch.Validate(valDoc); err == nil {
					t.Errorf("expected validation error for nested bogus field in %s, but passed", tc.name)
				}
			})
		}
	})

	// Verify helper rule enforcement for AssessmentLog (start timing)
	t.Run("AssessmentLogHelperRules", func(t *testing.T) {
		sch, err := c.Compile("schema.json#/$defs/AssessmentLog")
		if err != nil {
			t.Fatalf("Compile AssessmentLog: %v", err)
		}

		baseLog := func(result string) map[string]any {
			return map[string]any{
				"requirement": map[string]any{
					"entry-id":     "REQ-1",
					"reference-id": "REF-1",
				},
				"result":        result,
				"description":   "Test procedure",
				"message":       "Test message",
				"applicability": []any{"all"},
				"steps":         []any{"step 1"},
			}
		}

		// Results that allow omitting start
		for _, r := range []string{"Not Run", "Unknown", "Not Applicable"} {
			t.Run("AllowsOmittingStart_"+r, func(t *testing.T) {
				data := baseLog(r)
				rawJson, _ := json.Marshal(data)
				valDoc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
				if err := sch.Validate(valDoc); err != nil {
					t.Errorf("result %q without start failed validation: %v", r, err)
				}
			})
		}

		// Results that require start
		for _, r := range []string{"Passed", "Failed", "Needs Review"} {
			t.Run("RequiresStart_"+r, func(t *testing.T) {
				data := baseLog(r)
				rawJson, _ := json.Marshal(data)
				valDoc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
				if err := sch.Validate(valDoc); err == nil {
					t.Errorf("expected result %q without start to fail validation, but passed", r)
				}
			})
		}
	})

	// Verify helper rule enforcement for Mapping (targets required when relationship != "no-match")
	t.Run("MappingHelperRules", func(t *testing.T) {
		sch, err := c.Compile("schema.json#/$defs/Mapping")
		if err != nil {
			t.Fatalf("Compile Mapping: %v", err)
		}

		// "no-match" allows omitting targets
		noMatchData := map[string]any{
			"id":           "MAP-1",
			"relationship": "no-match",
			"source":       "S-1",
		}
		rawJson, _ := json.Marshal(noMatchData)
		valDoc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
		if err := sch.Validate(valDoc); err != nil {
			t.Errorf("Mapping with relationship no-match and no targets failed: %v", err)
		}

		// Other relationships require targets
		implementsData := map[string]any{
			"id":           "MAP-2",
			"relationship": "implements",
			"source":       "S-2",
		}
		rawJson, _ = json.Marshal(implementsData)
		valDoc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
		if err := sch.Validate(valDoc); err == nil {
			t.Errorf("expected Mapping with relationship implements and no targets to fail, but passed")
		}

		// The same mapping with valid targets must pass
		withTargets := map[string]any{
			"id":           "MAP-3",
			"relationship": "implements",
			"source":       "S-3",
			"targets": []any{
				map[string]any{"entry-id": "T-1"},
			},
		}
		rawJson, _ = json.Marshal(withTargets)
		valDoc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(rawJson))
		if err := sch.Validate(valDoc); err != nil {
			t.Errorf("Mapping with relationship implements and targets failed: %v", err)
		}
	})

	t.Run("MethodTypeValidationOnAdherenceAndAssessmentPlan", func(t *testing.T) {
		adhSch, err := c.Compile("schema.json#/$defs/Adherence")
		if err != nil {
			t.Fatalf("Compile Adherence: %v", err)
		}

		// Valid evaluation method type ("Intent" or "Behavioral")
		validAdh := map[string]any{
			"evaluation-methods": []any{
				map[string]any{
					"id":   "EV-1",
					"mode": "Automated",
					"type": "Intent",
				},
			},
		}
		raw, _ := json.Marshal(validAdh)
		doc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := adhSch.Validate(doc); err != nil {
			t.Errorf("valid Adherence evaluation-method failed: %v", err)
		}

		// Invalid evaluation method type string ("Bogus")
		invalidStrAdh := map[string]any{
			"evaluation-methods": []any{
				map[string]any{
					"id":   "EV-1",
					"mode": "Automated",
					"type": "Bogus",
				},
			},
		}
		raw, _ = json.Marshal(invalidStrAdh)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := adhSch.Validate(doc); err == nil {
			t.Errorf("expected Adherence with bogus method type to fail, but passed")
		}

		// Invalid evaluation method type integer (42)
		invalidIntAdh := map[string]any{
			"evaluation-methods": []any{
				map[string]any{
					"id":   "EV-1",
					"mode": "Automated",
					"type": 42,
				},
			},
		}
		raw, _ = json.Marshal(invalidIntAdh)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := adhSch.Validate(doc); err == nil {
			t.Errorf("expected Adherence with integer method type to fail, but passed")
		}

		// AssessmentPlan evaluation method type validation
		apSch, err := c.Compile("schema.json#/$defs/AssessmentPlan")
		if err != nil {
			t.Fatalf("Compile AssessmentPlan: %v", err)
		}

		validAP := map[string]any{
			"id":             "PLAN-1",
			"requirement-id": "REQ-1",
			"frequency":      "continuous",
			"evaluation-methods": []any{
				map[string]any{
					"id":   "EV-1",
					"mode": "Automated",
					"type": "Behavioral",
				},
			},
		}
		raw, _ = json.Marshal(validAP)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := apSch.Validate(doc); err != nil {
			t.Errorf("valid AssessmentPlan failed: %v", err)
		}

		invalidAP := map[string]any{
			"id":             "PLAN-1",
			"requirement-id": "REQ-1",
			"frequency":      "continuous",
			"evaluation-methods": []any{
				map[string]any{
					"id":   "EV-1",
					"mode": "Automated",
					"type": "Bogus",
				},
			},
		}
		raw, _ = json.Marshal(invalidAP)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := apSch.Validate(doc); err == nil {
			t.Errorf("expected AssessmentPlan with bogus method type to fail, but passed")
		}
	})

	t.Run("AssessmentLogRequirementScoping", func(t *testing.T) {
		alSch, err := c.Compile("schema.json#/$defs/AssessmentLog")
		if err != nil {
			t.Fatalf("Compile AssessmentLog: %v", err)
		}

		// Standalone AssessmentLog with both entry-id and reference-id must pass
		validAL := map[string]any{
			"description": "verify controls",
			"result":      "Passed",
			"message":     "all good",
			"applicability": []any{
				"Level 1",
			},
			"steps": []any{
				"step 1",
			},
			"start": "2025-08-22T16:00:00Z",
			"requirement": map[string]any{
				"entry-id":     "ENTRY-1",
				"reference-id": "REF-1",
			},
		}
		raw, _ := json.Marshal(validAL)
		doc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := alSch.Validate(doc); err != nil {
			t.Errorf("standalone AssessmentLog with full requirement failed: %v", err)
		}

		// Standalone AssessmentLog omitting reference-id must fail
		invalidAL := map[string]any{
			"description": "verify controls",
			"result":      "Passed",
			"message":     "all good",
			"applicability": []any{
				"Level 1",
			},
			"steps": []any{
				"step 1",
			},
			"start": "2025-08-22T16:00:00Z",
			"requirement": map[string]any{
				"entry-id": "ENTRY-1",
			},
		}
		raw, _ = json.Marshal(invalidAL)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := alSch.Validate(doc); err == nil {
			t.Errorf("expected standalone AssessmentLog without reference-id to fail, but passed")
		}

		// ControlEvaluation containing assessment-log that omits reference-id must pass
		ceSch, err := c.Compile("schema.json#/$defs/ControlEvaluation")
		if err != nil {
			t.Fatalf("Compile ControlEvaluation: %v", err)
		}

		validCE := map[string]any{
			"name":    "Access Control",
			"result":  "Passed",
			"message": "Control verified",
			"control": map[string]any{
				"reference-id": "OSPS-B",
				"entry-id":     "OSPS-AC-01",
			},
			"assessment-logs": []any{
				map[string]any{
					"description": "Verify MFA",
					"result":      "Passed",
					"message":     "MFA is enabled",
					"applicability": []any{
						"Level 1",
					},
					"steps": []any{
						"step 1",
					},
					"start": "2025-08-22T16:00:00Z",
					"requirement": map[string]any{
						"entry-id": "OSPS-AC-01.01",
					},
				},
			},
		}
		raw, _ = json.Marshal(validCE)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := ceSch.Validate(doc); err != nil {
			t.Errorf("ControlEvaluation with assessment-log omitting reference-id failed: %v", err)
		}

		// AssessmentLog.evidence items inherit helper rule from Evidence before inlining
		badALEvidence := map[string]any{
			"description":   "Verify MFA",
			"result":        "Passed",
			"message":       "MFA is enabled",
			"applicability": []any{"Level 1"},
			"steps":         []any{"step 1"},
			"start":         "2025-08-22T16:00:00Z",
			"requirement": map[string]any{
				"entry-id":     "ENTRY-1",
				"reference-id": "REF-1",
			},
			"evidence": []any{
				map[string]any{"description": "missing payload and source"},
			},
		}
		raw, _ = json.Marshal(badALEvidence)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := alSch.Validate(doc); err == nil {
			t.Errorf("expected AssessmentLog with evidence omitting payload and source to fail, but passed")
		}

		// Explicitopen embeddings retain inherited required fields (MultiEntryMapping + siblings)
		memSch, err := c.Compile("schema.json#/$defs/MultiEntryMapping")
		if err != nil {
			t.Fatalf("Compile MultiEntryMapping: %v", err)
		}
		missingRef := map[string]any{"entries": []any{map[string]any{"reference-id": "e"}}}
		raw, _ = json.Marshal(missingRef)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := memSch.Validate(doc); err == nil {
			t.Errorf("expected MultiEntryMapping without reference-id to fail, but passed")
		}
		withRef := map[string]any{"reference-id": "r", "entries": []any{map[string]any{"reference-id": "e"}}}
		raw, _ = json.Marshal(withRef)
		doc, _ = jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err := memSch.Validate(doc); err != nil {
			t.Errorf("valid MultiEntryMapping failed validation: %v", err)
		}
		defs := schema["$defs"].(map[string]any)
		for defName, reqs := range map[string][]string{
			"TypedMapping":     {"reference-id", "entry-type"},
			"PrincipleCatalog": {"title", "metadata"},
			"RiskCatalog":      {"title", "metadata"},
			"RiskCategory":     {"id", "title", "description", "appetite"},
		} {
			rawDef, ok := defs[defName].(map[string]any)
			if !ok {
				t.Fatalf("missing $defs/%s", defName)
			}
			rawReq, _ := rawDef["required"].([]any)
			var reqList []string
			for _, r := range rawReq {
				if s, ok := r.(string); ok {
					reqList = append(reqList, s)
				}
			}
			for _, req := range reqs {
				if !contains(reqList, req) {
					t.Errorf("%s missing inherited required field %q (required=%v)", defName, req, reqList)
				}
			}
		}
	})
}

func TestDropSupersededArrayBranchesPreservesEquivalent(t *testing.T) {
	itemDef := &Schema{
		Type:                 "object",
		AdditionalProperties: boolPtr(false),
		Properties: map[string]*Schema{
			"id": {Type: "string"},
		},
		Required: []string{"id"},
	}
	extDef := &Schema{
		Type:                 "object",
		AdditionalProperties: boolPtr(false),
		Properties: map[string]*Schema{
			"id":    {Type: "string"},
			"extra": {Type: "string"},
		},
		Required: []string{"id", "extra"},
	}
	idx := newDefIndex(map[string]*Schema{
		"A":   itemDef.clone(),
		"B":   itemDef.clone(),
		"Ext": extDef,
	})

	eqBranches := []*Schema{
		{Type: "array", Items: &Schema{Ref: "#/$defs/A"}},
		{Type: "array", Items: &Schema{Ref: "#/$defs/B"}},
	}
	if got := idx.dropSupersededArrayBranches(eqBranches); len(got) != 2 {
		t.Fatalf("equivalent branches dropped: got %d, want 2", len(got))
	}

	subBranches := []*Schema{
		{Type: "array", Items: &Schema{Ref: "#/$defs/Ext"}},
		{Type: "array", Items: &Schema{Ref: "#/$defs/A"}},
	}
	got := idx.dropSupersededArrayBranches(subBranches)
	if len(got) != 1 || got[0].Items.RefName() != "Ext" {
		t.Fatalf("got %+v, want only Ext branch kept", got)
	}

	openSub := extDef.clone()
	openSub.AdditionalProperties = nil
	openIdx := newDefIndex(map[string]*Schema{
		"A":       itemDef.clone(),
		"OpenExt": openSub,
	})
	openBranches := []*Schema{
		{Type: "array", Items: &Schema{Ref: "#/$defs/OpenExt"}},
		{Type: "array", Items: &Schema{Ref: "#/$defs/A"}},
	}
	if got := openIdx.dropSupersededArrayBranches(openBranches); len(got) != 2 {
		t.Fatalf("open extension dropped closed base: got %d branches, want 2", len(got))
	}

	minOne := 1
	minTwo := 2
	minItemsProtected := []*Schema{
		{Type: "array", Items: &Schema{Ref: "#/$defs/Ext"}},
		{Type: "array", Items: &Schema{Ref: "#/$defs/A"}, MinItems: &minOne},
	}
	if got := idx.dropSupersededArrayBranches(minItemsProtected); len(got) != 2 {
		t.Fatalf("dropped branch with stricter minItems: got %d branches, want 2", len(got))
	}

	minItemsCovered := []*Schema{
		{Type: "array", Items: &Schema{Ref: "#/$defs/Ext"}, MinItems: &minTwo, PrefixItems: []*Schema{{Ref: "#/$defs/Ext"}}},
		{Type: "array", Items: &Schema{Ref: "#/$defs/A"}, MinItems: &minOne, PrefixItems: []*Schema{{Ref: "#/$defs/A"}}},
	}
	if got := idx.dropSupersededArrayBranches(minItemsCovered); len(got) != 1 || got[0].Items.RefName() != "Ext" {
		t.Fatalf("got %+v, want Ext branch kept when MinItems and PrefixItems are covered", got)
	}

	prefixProtected := []*Schema{
		{Type: "array", Items: &Schema{Ref: "#/$defs/Ext"}, PrefixItems: []*Schema{{Ref: "#/$defs/A"}}},
		{Type: "array", Items: &Schema{Ref: "#/$defs/A"}, PrefixItems: []*Schema{{Ref: "#/$defs/Ext"}}},
	}
	if got := idx.dropSupersededArrayBranches(prefixProtected); len(got) != 2 {
		t.Fatalf("dropped branch with stricter prefixItems[0]: got %d branches, want 2", len(got))
	}

	anyOfBase := itemDef.clone()
	anyOfBase.AnyOf = []*Schema{{Required: []string{"id"}}}
	notBase := itemDef.clone()
	notBase.Not = &Schema{Required: []string{"extra"}}
	constraintIdx := newDefIndex(map[string]*Schema{
		"Ext":       extDef,
		"AnyOfBase": anyOfBase,
		"NotBase":   notBase,
	})
	for _, baseName := range []string{"AnyOfBase", "NotBase"} {
		branches := []*Schema{
			{Type: "array", Items: &Schema{Ref: "#/$defs/Ext"}},
			{Type: "array", Items: &Schema{Ref: "#/$defs/" + baseName}},
		}
		if got := constraintIdx.dropSupersededArrayBranches(branches); len(got) != 2 {
			t.Fatalf("%s with item-level constraint was dropped: got %d branches, want 2", baseName, len(got))
		}
	}

	siblingConstrained := []*Schema{
		{Type: "array", Items: &Schema{Ref: "#/$defs/A"}, MinItems: &minTwo},
		{Type: "array", Items: &Schema{Ref: "#/$defs/A", Properties: map[string]*Schema{"id": {Const: json.RawMessage(`"fixed"`)}}}, MinItems: &minOne},
	}
	if got := idx.dropSupersededArrayBranches(siblingConstrained); len(got) != 2 {
		t.Fatalf("dropped branch whose item schema carries sibling properties alongside $ref: got %d branches, want 2", len(got))
	}
}

func TestInlineBasesTransitiveAllOfAndRefProperty(t *testing.T) {
	defs := map[string]*Schema{
		"A": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties:           map[string]*Schema{"a": {Type: "string"}},
			Required:             []string{"a"},
		},
		"ItemBase": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties:           map[string]*Schema{"id": {Type: "string"}},
			Required:             []string{"id"},
		},
		"ItemSub": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties:           map[string]*Schema{"extra": {Type: "string"}},
			AllOf:                []*Schema{{Ref: "#/$defs/ItemBase"}},
			Required:             []string{"extra"},
		},
		"ZMiddle": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties: map[string]*Schema{
				"b":    {Type: "string"},
				"item": {Ref: "#/$defs/ItemBase"},
			},
			AllOf: []*Schema{{Ref: "#/$defs/A"}},
		},
		"Child": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties: map[string]*Schema{
				"item": {Ref: "#/$defs/ItemSub"},
			},
			AllOf: []*Schema{{Ref: "#/$defs/ZMiddle"}},
		},
	}

	newDefIndex(defs).inlineBases()

	child := defs["Child"]
	if len(child.AllOf) != 0 {
		t.Fatalf("Child.AllOf = %+v, want all object refs inlined", child.AllOf)
	}
	for _, prop := range []string{"a", "b", "item"} {
		if child.Properties[prop] == nil {
			t.Fatalf("Child missing inherited property %q", prop)
		}
	}
	item := child.Properties["item"]
	if item.Properties["id"] == nil || item.Properties["extra"] == nil {
		t.Fatalf("Child.item properties = %+v, want both id and extra", item.Properties)
	}
	if item.Type != "object" {
		t.Fatalf("Child.item.Type = %q, want %q", item.Type, "object")
	}
}

func TestInheritPreservesTypeAndNonObjectBounds(t *testing.T) {
	minZero := json.Number("0")
	maxTen := json.Number("10")
	defs := map[string]*Schema{
		"Item": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties:           map[string]*Schema{"id": {Type: "string"}},
			Required:             []string{"id"},
		},
		"A": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties: map[string]*Schema{
				"n":   {Type: "integer", Minimum: &minZero},
				"doc": {Description: "documented ref", Ref: "#/$defs/Item"},
			},
			Required: []string{"n", "doc"},
		},
		"B": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties: map[string]*Schema{
				"n": {Type: "integer", Maximum: &maxTen},
			},
			Required: []string{"n"},
		},
		"Doc": {
			Type:                 "object",
			AdditionalProperties: boolPtr(false),
			Properties: map[string]*Schema{
				"doc": {Description: "local ref", Ref: "#/$defs/Item"},
			},
			AllOf: []*Schema{{Ref: "#/$defs/A"}, {Ref: "#/$defs/B"}},
		},
	}

	root := &Schema{Dialect: schemaDialect, Defs: defs}
	newDefIndex(defs).inlineBases()

	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	schemaDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("schema.json", schemaDoc); err != nil {
		t.Fatalf("AddResource: %v", err)
	}
	sch, err := c.Compile("schema.json#/$defs/Doc")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	valid := map[string]any{"n": 5, "doc": map[string]any{"id": "1"}}
	rawVal, _ := json.Marshal(valid)
	docVal, _ := jsonschema.UnmarshalJSON(bytes.NewReader(rawVal))
	if err := sch.Validate(docVal); err != nil {
		t.Fatalf("valid document failed: %v", err)
	}

	for _, bad := range []map[string]any{
		{"n": -1, "doc": map[string]any{"id": "1"}},
		{"n": 12, "doc": map[string]any{"id": "1"}},
		{"n": 5, "doc": "scalar"},
	} {
		rawBad, _ := json.Marshal(bad)
		docBad, _ := jsonschema.UnmarshalJSON(bytes.NewReader(rawBad))
		if err := sch.Validate(docBad); err == nil {
			t.Fatalf("expected %v to fail validation, but it passed", bad)
		}
	}
}
