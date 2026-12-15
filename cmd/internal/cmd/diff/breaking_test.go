// SPDX-License-Identifier: Apache-2.0

package diff

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/oasdiff/oasdiff/checker"
)

func hasID(changes []Change, id string) bool {
	for _, c := range changes {
		if c.ID == id {
			return true
		}
	}
	return false
}

func TestBreakingChanges(t *testing.T) {
	base, err := loadWrapped("testdata/base.yaml")
	if err != nil {
		t.Fatalf("load base: %v", err)
	}
	cases := []struct {
		name   string
		rev    string
		wantID string // "" means expect zero ERR changes
	}{
		{"identical", "testdata/base.yaml", ""},
		{"removed_required", "testdata/rev_remove.yaml", "response-property-became-optional"},
		{"deleted_required_property", "testdata/rev_delete_required_property.yaml", "response-required-property-removed"},
		{"added_required", "testdata/rev_add.yaml", "new-required-request-property"},
		{"enum_narrowed", "testdata/rev_enum_narrow.yaml", "request-property-enum-value-removed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rev, err := loadWrapped(tc.rev)
			if err != nil {
				t.Fatalf("load rev: %v", err)
			}
			got, err := breakingChanges(base, rev)
			if err != nil {
				t.Fatalf("breakingChanges: %v", err)
			}
			if tc.wantID == "" {
				if len(got) != 0 {
					t.Fatalf("expected no breaking changes, got %d: %+v", len(got), got)
				}
				return
			}
			if !hasID(got, tc.wantID) {
				t.Fatalf("expected change ID %q, got %+v", tc.wantID, got)
			}
		})
	}
}

func TestBreakingChangesReportsRemovedRequestProperty(t *testing.T) {
	base, err := loadWrapped("testdata/base.yaml")
	if err != nil {
		t.Fatalf("load base: %v", err)
	}
	rev, err := loadWrapped("testdata/rev_delete_required_property.yaml")
	if err != nil {
		t.Fatalf("load rev: %v", err)
	}
	got, err := breakingChanges(base, rev)
	if err != nil {
		t.Fatalf("breakingChanges: %v", err)
	}
	if !hasID(got, checker.RequestPropertyRemovedId) {
		t.Fatalf("expected removed request property, got %+v", got)
	}
}

// TestBreakingChangesExemptsExperimental confirms that a schema carrying
// x-status "experimental" is exempted from the gate: loadWrapped maps it to
// oasdiff's x-stability-level "alpha", which the default (beta) threshold
// filters out before the breaking-change checks run. A break that would fail
// for a stable schema must produce zero ERR changes here.
func TestBreakingChangesExemptsExperimental(t *testing.T) {
	base, err := loadWrapped("testdata/base_experimental.yaml")
	if err != nil {
		t.Fatalf("load base: %v", err)
	}
	rev, err := loadWrapped("testdata/rev_experimental_break.yaml")
	if err != nil {
		t.Fatalf("load rev: %v", err)
	}
	got, err := breakingChanges(base, rev)
	if err != nil {
		t.Fatalf("breakingChanges: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected experimental schema to be exempt, got %d changes: %+v", len(got), got)
	}
}

// TestBreakingChangesCarriesSchema confirms each reported change carries the
// schema name (the internal "/_schema/" wrapper stripped) so multi-schema
// output is attributable and the allowlist can be keyed per schema.
func TestBreakingChangesCarriesSchema(t *testing.T) {
	base, err := loadWrapped("testdata/base.yaml")
	if err != nil {
		t.Fatalf("load base: %v", err)
	}
	rev, err := loadWrapped("testdata/rev_remove.yaml")
	if err != nil {
		t.Fatalf("load rev: %v", err)
	}
	got, err := breakingChanges(base, rev)
	if err != nil {
		t.Fatalf("breakingChanges: %v", err)
	}
	if len(got) == 0 {
		t.Fatalf("expected at least one breaking change")
	}
	for _, c := range got {
		if c.Schema != "ControlEvaluation" {
			t.Fatalf("expected schema %q, got %+v", "ControlEvaluation", c)
		}
	}
}

func TestLoadAllowlistOpenErrorPropagates(t *testing.T) {
	// A directory opens but cannot be read as a file; the scan/read (or on some
	// platforms the open) must surface a non-nil error rather than being silenced.
	dir := t.TempDir()
	if _, err := loadAllowlist(dir); err == nil {
		t.Fatalf("expected error for directory path, got nil")
	}

	// A non-existent path must also error rather than returning a nil map silently.
	missing := filepath.Join(dir, "does-not-exist.txt")
	got, err := loadAllowlist(missing)
	if err == nil {
		t.Fatalf("expected error for missing path, got nil")
	}
	if got != nil {
		t.Fatalf("expected nil map on error, got %+v", got)
	}
}

func TestLoadAllowlistEmptyPath(t *testing.T) {
	got, err := loadAllowlist("")
	if err != nil {
		t.Fatalf("loadAllowlist(\"\"): %v", err)
	}
	if got == nil {
		t.Fatalf("expected non-nil empty map for empty path")
	}
	if len(got) != 0 {
		t.Fatalf("expected empty map, got %+v", got)
	}
}

func TestLoadAllowlistParsesEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "allow.txt")
	content := "# a comment\n\nfirst-id\n  second-id  \n# another\nthird-id\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("writing allowlist: %v", err)
	}
	got, err := loadAllowlist(path)
	if err != nil {
		t.Fatalf("loadAllowlist: %v", err)
	}
	for _, id := range []string{"first-id", "second-id", "third-id"} {
		if !got[id] {
			t.Fatalf("expected %q in allowlist, got %+v", id, got)
		}
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 entries, got %+v", got)
	}
}

func TestFilterAllowed(t *testing.T) {
	changes := []Change{
		{ID: "a", Schema: "Foo", Text: "x"},
		{ID: "b", Schema: "Foo", Text: "y"},
	}
	got := filterAllowed(changes, map[string]bool{"a Foo": true})
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("expected only [b], got %+v", got)
	}
}

func TestFilterAllowedSchemaScoped(t *testing.T) {
	changes := []Change{
		{ID: "a", Schema: "Foo", Text: "x"},
		{ID: "a", Schema: "Bar", Text: "y"},
	}
	// A schema-scoped entry drops only the matching change, not every change
	// sharing the check ID.
	got := filterAllowed(changes, map[string]bool{"a Foo": true})
	if len(got) != 1 || got[0].Schema != "Bar" {
		t.Fatalf("expected only the Bar change to remain, got %+v", got)
	}
	// A bare check ID (no schema) matches nothing: entries must be schema-scoped.
	got = filterAllowed(changes, map[string]bool{"a": true})
	if len(got) != 2 {
		t.Fatalf("expected a bare ID to drop nothing, got %+v", got)
	}
}

func TestBreakingChangesDetectsNewlySetRequestConstraints(t *testing.T) {
	writeDoc := func(t *testing.T, name, body string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return p
	}

	cases := []struct {
		name   string
		base   string
		rev    string
		wantID string
	}{
		{
			name: "request_property_max_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    EvaluationLog:
      type: object
      properties:
        steps-executed: {type: integer}
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    EvaluationLog:
      type: object
      properties:
        steps-executed: {type: integer, maximum: 1}
`,
			wantID: checker.RequestPropertyMaxSetId,
		},
		{
			name: "request_body_max_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    StepCount:
      type: integer
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    StepCount:
      type: integer
      maximum: 1
`,
			wantID: checker.RequestBodyMaxSetId,
		},
		{
			name: "request_property_exclusive_max_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Score:
      type: object
      properties:
        value: {type: number}
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Score:
      type: object
      properties:
        value: {type: number, maximum: 100, exclusiveMaximum: true}
`,
			wantID: checker.RequestPropertyExclusiveMaxSetId,
		},
		{
			name: "request_body_exclusive_max_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    ScoreValue:
      type: number
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    ScoreValue:
      type: number
      maximum: 100
      exclusiveMaximum: true
`,
			wantID: checker.RequestBodyExclusiveMaxSetId,
		},
		{
			name: "request_property_min_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    EvaluationLog:
      type: object
      properties:
        steps-executed: {type: integer}
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    EvaluationLog:
      type: object
      properties:
        steps-executed: {type: integer, minimum: 1}
`,
			wantID: checker.RequestPropertyMinSetId,
		},
		{
			name: "request_body_min_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    StepCount:
      type: integer
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    StepCount:
      type: integer
      minimum: 1
`,
			wantID: checker.RequestBodyMinSetId,
		},
		{
			name: "request_property_exclusive_min_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Score:
      type: object
      properties:
        value: {type: number}
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Score:
      type: object
      properties:
        value: {type: number, minimum: 0, exclusiveMinimum: true}
`,
			wantID: checker.RequestPropertyExclusiveMinSetId,
		},
		{
			name: "request_body_exclusive_min_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    ScoreValue:
      type: number
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    ScoreValue:
      type: number
      minimum: 0
      exclusiveMinimum: true
`,
			wantID: checker.RequestBodyExclusiveMinSetId,
		},
		{
			name: "request_property_max_length_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Metadata:
      type: object
      properties:
        id: {type: string}
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Metadata:
      type: object
      properties:
        id: {type: string, maxLength: 64}
`,
			wantID: checker.RequestPropertyMaxLengthSetId,
		},
		{
			name: "request_body_max_length_set",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Identifier:
      type: string
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Identifier:
      type: string
      maxLength: 64
`,
			wantID: checker.RequestBodyMaxLengthSetId,
		},
		{
			name: "request_property_min_items_increased_from_unset",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Control:
      type: object
      properties:
        tags:
          type: array
          items: {type: string}
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    Control:
      type: object
      properties:
        tags:
          type: array
          minItems: 1
          items: {type: string}
`,
			// kin-openapi defaults unset minItems to 0, so adding minItems: 1 emits
			// min-items-increased; MinItemsSetId is also promoted in case a loader
			// produces a nil From value.
			wantID: checker.RequestPropertyMinItemsIncreasedId,
		},
		{
			name: "request_body_min_items_increased_from_unset",
			base: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    TagList:
      type: array
      items: {type: string}
`,
			rev: `openapi: 3.0.3
info: {title: Gemara, version: v1.0.0}
components:
  schemas:
    TagList:
      type: array
      minItems: 1
      items: {type: string}
`,
			wantID: checker.RequestBodyMinItemsIncreasedId,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			basePath := writeDoc(t, "base.yaml", tc.base)
			revPath := writeDoc(t, "rev.yaml", tc.rev)
			base, err := loadWrapped(basePath)
			if err != nil {
				t.Fatalf("load base: %v", err)
			}
			rev, err := loadWrapped(revPath)
			if err != nil {
				t.Fatalf("load rev: %v", err)
			}
			got, err := breakingChanges(base, rev)
			if err != nil {
				t.Fatalf("breakingChanges: %v", err)
			}
			if !hasID(got, tc.wantID) {
				t.Fatalf("expected change ID %q, got %+v", tc.wantID, got)
			}
		})
	}
}
