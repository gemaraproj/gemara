// SPDX-License-Identifier: Apache-2.0

package diff

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/oasdiff/oasdiff/checker"
)

func TestBreakingChangesReportsNewRequestConstraints(t *testing.T) {
	tests := []struct {
		name       string
		baseline   map[string]any
		constraint map[string]any
		bodyID     string
		propertyID string
	}{
		{
			name:       "maximum",
			baseline:   map[string]any{"type": "integer"},
			constraint: map[string]any{"maximum": 10},
			bodyID:     "request-body-max-set",
			propertyID: "request-property-max-set",
		},
		{
			name:       "minimum",
			baseline:   map[string]any{"type": "integer"},
			constraint: map[string]any{"minimum": 1},
			bodyID:     "request-body-min-set",
			propertyID: "request-property-min-set",
		},
		{
			name:       "exclusive maximum",
			baseline:   map[string]any{"type": "integer"},
			constraint: map[string]any{"maximum": 10, "exclusiveMaximum": true},
			bodyID:     "request-body-exclusive-max-set",
			propertyID: "request-property-exclusive-max-set",
		},
		{
			name:       "exclusive minimum",
			baseline:   map[string]any{"type": "integer"},
			constraint: map[string]any{"minimum": 1, "exclusiveMinimum": true},
			bodyID:     "request-body-exclusive-min-set",
			propertyID: "request-property-exclusive-min-set",
		},
		{
			name:       "maximum string length",
			baseline:   map[string]any{"type": "string"},
			constraint: map[string]any{"maxLength": 8},
			bodyID:     "request-body-max-length-set",
			propertyID: "request-property-max-length-set",
		},
		{
			name:       "minimum array size",
			baseline:   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			constraint: map[string]any{"minItems": 1},
			// kin-openapi loads an omitted minItems as zero.
			bodyID:     "request-body-min-items-increased",
			propertyID: "request-property-min-items-increased",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			candidate := maps.Clone(tt.baseline)
			maps.Copy(candidate, tt.constraint)
			t.Run("request body", func(t *testing.T) {
				assertRequestConstraintChange(t, tt.baseline, candidate, tt.bodyID)
			})
			t.Run("request property", func(t *testing.T) {
				assertRequestConstraintChange(t, requestPropertySchema(tt.baseline), requestPropertySchema(candidate), tt.propertyID)
			})
		})
	}
}

func TestStrictSchemaSeverityLevelsForNewRequestConstraints(t *testing.T) {
	levels := strictSchemaSeverityLevels()
	for _, id := range []string{
		checker.RequestBodyMaxSetId,
		checker.RequestPropertyMaxSetId,
		checker.RequestBodyMinSetId,
		checker.RequestPropertyMinSetId,
		checker.RequestBodyExclusiveMaxSetId,
		checker.RequestPropertyExclusiveMaxSetId,
		checker.RequestBodyExclusiveMinSetId,
		checker.RequestPropertyExclusiveMinSetId,
		checker.RequestBodyMaxLengthSetId,
		checker.RequestPropertyMaxLengthSetId,
		checker.RequestBodyMinItemsSetId,
		checker.RequestPropertyMinItemsSetId,
	} {
		if level, ok := levels[id]; !ok || level != checker.ERR {
			t.Errorf("expected a severity override of ERR for %s, got %v (present: %t)", id, level, ok)
		}
	}
}

func TestBreakingChangesPreservesRequestConstraintControls(t *testing.T) {
	unbounded := requestPropertySchema(map[string]any{"type": "integer"})
	bounded := requestPropertySchema(map[string]any{"type": "integer", "maximum": 10})

	t.Run("experimental schema can add a maximum", func(t *testing.T) {
		opts := breakingCheckOpts{
			basePath:      writeRequestConstraintSpec(t, "experimental", map[string]map[string]any{"Artifact": unbounded}),
			candidatePath: writeRequestConstraintSpec(t, "experimental", map[string]map[string]any{"Artifact": bounded}),
		}
		assertRequestConstraintExitCode(t, opts, 0)
	})

	t.Run("stable schema can add an enum value", func(t *testing.T) {
		baseline := requestPropertySchema(map[string]any{"type": "string", "enum": []string{"Passed", "Failed"}})
		candidate := requestPropertySchema(map[string]any{"type": "string", "enum": []string{"Passed", "Failed", "Unavailable"}})
		opts := breakingCheckOpts{
			basePath:      writeRequestConstraintSpec(t, "stable", map[string]map[string]any{"Artifact": baseline}),
			candidatePath: writeRequestConstraintSpec(t, "stable", map[string]map[string]any{"Artifact": candidate}),
		}
		assertRequestConstraintExitCode(t, opts, 0)
	})

	t.Run("exceptions apply to the named schema", func(t *testing.T) {
		basePath := writeRequestConstraintSpec(t, "stable", map[string]map[string]any{"ArtifactA": unbounded, "ArtifactB": unbounded})
		candidatePath := writeRequestConstraintSpec(t, "stable", map[string]map[string]any{"ArtifactA": bounded, "ArtifactB": bounded})
		for _, tt := range []struct {
			name      string
			allowlist string
			want      int
		}{
			{"one exception", "request-property-max-set ArtifactA\n", 1},
			{"both exceptions", "request-property-max-set ArtifactA\nrequest-property-max-set ArtifactB\n", 0},
		} {
			t.Run(tt.name, func(t *testing.T) {
				allowPath := filepath.Join(t.TempDir(), "allow")
				if err := os.WriteFile(allowPath, []byte(tt.allowlist), 0o600); err != nil {
					t.Fatal(err)
				}
				assertRequestConstraintExitCode(t, breakingCheckOpts{
					basePath:      basePath,
					candidatePath: candidatePath,
					allowPath:     allowPath,
				}, tt.want)
			})
		}
	})
}

func assertRequestConstraintExitCode(t *testing.T, opts breakingCheckOpts, want int) {
	t.Helper()

	code, err := runBreakingCheck(opts)
	if err != nil {
		t.Fatal(err)
	}
	if code != want {
		t.Errorf("breaking check exited %d, want %d", code, want)
	}
}

func assertRequestConstraintChange(t *testing.T, baseline, candidate map[string]any, wantID string) {
	t.Helper()

	const name = "Artifact"
	basePath := writeRequestConstraintSpec(t, "stable", map[string]map[string]any{name: baseline})
	candidatePath := writeRequestConstraintSpec(t, "stable", map[string]map[string]any{name: candidate})
	base, err := loadWrapped(basePath)
	if err != nil {
		t.Fatal(err)
	}
	rev, err := loadWrapped(candidatePath)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := breakingChanges(base, rev)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(changes, func(c Change) bool { return c.ID == wantID && c.Schema == name }) {
		t.Errorf("expected ERR[%s] on %s, got %+v", wantID, name, changes)
	}
}

func requestPropertySchema(property map[string]any) map[string]any {
	return map[string]any{
		"type":       "object",
		"properties": map[string]any{"value": property},
	}
}

func writeRequestConstraintSpec(t *testing.T, status string, schemas map[string]map[string]any) string {
	t.Helper()

	components := make(map[string]map[string]any, len(schemas))
	for name, schema := range schemas {
		components[name] = maps.Clone(schema)
		components[name]["x-status"] = status
	}
	doc := map[string]any{
		"openapi":    "3.0.3",
		"info":       map[string]any{"title": "Request constraint test", "version": "1.0.0"},
		"paths":      map[string]any{},
		"components": map[string]any{"schemas": components},
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "openapi.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
