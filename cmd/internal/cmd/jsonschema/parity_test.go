// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// TestGeneratedSchemaRejectsBadFixtures runs fixtures that `cue vet` rejects
// through the generated schema. Each one breaks a rule JSON Schema can express.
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

	fixtures := []struct {
		file    string
		defName string
	}{
		// start is required once an assessment has executed (#_AssessmentLogStrict).
		{"bad-evaluation-log-missing-start.yaml", "EvaluationLog"},
		// [X, ...X] lists need at least one item.
		{"bad-risk-empty-risks.yaml", "RiskCatalog"},
		{"bad-guidance-empty-list.yaml", "GuidanceCatalog"},
		{"bad-capability-empty-capabilities.yaml", "CapabilityCatalog"},
		{"bad-vector-empty-list.yaml", "VectorCatalog"},
		{"bad-principle-empty-list.yaml", "PrincipleCatalog"},
	}
	for _, tc := range fixtures {
		t.Run(tc.file, func(t *testing.T) {
			sch, err := c.Compile("schema.json#/$defs/" + tc.defName)
			if err != nil {
				t.Fatalf("Compile %s: %v", tc.defName, err)
			}
			if err := sch.Validate(loadFixture(t, schemaDir, tc.file)); err == nil {
				t.Errorf("%s passed %s, but cue vet rejects it", tc.file, tc.defName)
			}
		})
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

func loadFixture(t *testing.T, schemaDir, file string) any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(schemaDir, "test", "test-data", file))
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
