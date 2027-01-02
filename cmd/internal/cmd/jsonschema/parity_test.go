// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"bytes"
	"encoding/json"
	"os"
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
			Expect  string `yaml:"expect"`
			CueOnly string `yaml:"cue-only"`
		} `yaml:"schema"`
	} `yaml:"fixtures"`
}

// TestGeneratedSchemaRejectsBadFixtures runs every `expect: invalid` fixture in
// test/test-data/fixtures.yaml through the generated JSON Schema. Rows with
// `schema.cue-only` document rules that Draft 2020-12 JSON Schema cannot express
// (uniqueness, in-artifact references, cross-field conditionals) and must pass
// JSON Schema validation; all other invalid rows must be rejected by it.
func TestGeneratedSchemaRejectsBadFixtures(t *testing.T) {
	requireCue(t)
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

	for _, row := range manifest.Fixtures {
		if row.Schema.Expect != "invalid" || len(row.Files) != 1 {
			continue
		}
		relPath := row.Files[0]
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
			reason := row.Schema.CueOnly
			isCueOnly := reason != ""
			if err == nil && !isCueOnly {
				t.Errorf("%s (%s) passed JSON Schema %s, but cue vet rejects it; if JSON Schema cannot express this rule, set schema.cue-only on its row in test/test-data/fixtures.yaml", relPath, row.Description, defName)
			}
			if err != nil && isCueOnly {
				t.Errorf("%s is marked cue-only (%s), but JSON Schema rejected it: %v", relPath, reason, err)
			}
		})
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
