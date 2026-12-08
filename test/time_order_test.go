// SPDX-License-Identifier: Apache-2.0

package schema_test

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	cueerrors "cuelang.org/go/cue/errors"
)

// endBeforeStartMessage is the text of the error the schema raises when an
// end is earlier than its start.
const endBeforeStartMessage = "is earlier than start"

// timeOrderCases are start/end pairs run through every definition that
// records both. Each is compared as an instant, so several of them are pairs a
// plain string comparison would get wrong; those say so in their name.
var timeOrderCases = []struct {
	name       string
	start, end string
	wantValid  bool
}{
	{"same string", "2025-08-22T16:02:00Z", "2025-08-22T16:02:00Z", true},
	{"one second later", "2025-08-22T16:02:00Z", "2025-08-22T16:02:01Z", true},
	{"one second earlier", "2025-08-22T16:02:01Z", "2025-08-22T16:02:00Z", false},
	{"a year earlier", "2025-08-22T16:02:00Z", "2024-08-22T16:02:00Z", false},

	// Fractional seconds: "." sorts before "Z", so a string comparison
	// orders a whole second after any fraction of it.
	{"fractional end, text trap", "2025-08-22T16:02:00Z", "2025-08-22T16:02:00.5Z", true},
	{"fractional start, text trap", "2025-08-22T16:02:00.5Z", "2025-08-22T16:02:00Z", false},
	{"one nanosecond later", "2025-08-22T16:02:00.000000001Z", "2025-08-22T16:02:00.000000002Z", true},
	{"one nanosecond earlier", "2025-08-22T16:02:00.000000002Z", "2025-08-22T16:02:00.000000001Z", false},
	{"same instant, different precision", "2025-08-22T16:02:00.5Z", "2025-08-22T16:02:00.500000000Z", true},
	{"same instant, trailing zero", "2025-08-22T16:02:00.50Z", "2025-08-22T16:02:00.5Z", true},

	// Offsets: the wall-clock text and the instant can order differently.
	{"same instant, different offsets", "2025-08-22T16:02:00Z", "2025-08-22T11:02:00-05:00", true},
	{"minus zero offset equals UTC", "2025-08-22T16:02:00-00:00", "2025-08-22T16:02:00Z", true},
	{"offset start, text trap", "2025-08-22T18:02:00+02:00", "2025-08-22T16:30:00Z", true},
	{"offset end, text trap", "2025-08-22T16:02:00Z", "2025-08-22T17:00:00+02:00", false},
	{"half-hour offset, text trap", "2025-08-22T16:05:00Z", "2025-08-22T18:05:00+02:30", false},
	{"both offset, end later", "2025-08-22T09:00:00+05:00", "2025-08-22T01:00:00-04:00", true},

	// Calendar boundaries.
	{"day boundary", "2025-08-22T23:59:59.999999999Z", "2025-08-23T00:00:00Z", true},
	{"year boundary", "2025-12-31T23:59:59Z", "2026-01-01T00:00:00Z", true},
	{"across the date line, later", "2026-01-01T00:30:00+14:00", "2025-12-31T11:00:00-12:00", true},
	{"across the date line, earlier", "2025-12-31T11:00:00-12:00", "2026-01-01T00:30:00+14:00", false},
	{"leap day, earlier once offset applied", "2028-02-29T12:00:00Z", "2028-03-01T00:00:00+13:00", false},
}

// timeOrderDocuments builds, for one start/end pair, a minimal valid value of
// each definition that records a start and an end.
func timeOrderDocuments(start, end string) map[string]map[string]any {
	return map[string]map[string]any{
		"#AssessmentLog": {
			"requirement":   map[string]any{"reference-id": "OSPS-B", "entry-id": "OSPS-AC-01.01"},
			"description":   "Verify that multi-factor authentication is required.",
			"result":        "Passed",
			"message":       "Multi-factor authentication is required",
			"applicability": []any{"Maturity Level 1"},
			"steps":         []any{"example.com/steps.orgRequiresMFA"},
			"start":         start,
			"end":           end,
		},
		"#ActionResult": {
			"disposition": "Enforced",
			"method":      map[string]any{"reference-id": "security-policy", "entry-id": "EM-GATE-01"},
			"start":       start,
			"end":         end,
			"steps":       []any{"example.com/enforcement/gate.BlockMerge"},
			"justification": map[string]any{
				"assessments": []any{map[string]any{
					"result": "Failed",
					"log":    map[string]any{"reference-id": "eval-log", "entry-id": "OSPS-DO-01.01"},
				}},
			},
		},
		"#ImplementationDetails": {
			"start": start,
			"end":   end,
			"notes": "Phase 1 rollout",
		},
	}
}

// TestEndNotBeforeStart checks that every definition recording a start and an
// end accepts an end at or after the start and rejects an earlier one, with
// the error that names the rule, comparing the two as instants.
func TestEndNotBeforeStart(t *testing.T) {
	for _, tc := range timeOrderCases {
		for def, doc := range timeOrderDocuments(tc.start, tc.end) {
			t.Run(def+"/"+tc.name, func(t *testing.T) {
				schema := schemaValue.LookupPath(cue.ParsePath(def))
				if err := schema.Err(); err != nil {
					t.Fatalf("lookup %s: %v", def, err)
				}
				err := schema.Unify(schemaCtx.Encode(doc)).Validate(cue.Concrete(true))
				if tc.wantValid {
					if err != nil {
						t.Fatalf("start %s, end %s: want valid, got %v", tc.start, tc.end, cueerrors.Details(err, nil))
					}
					return
				}
				if err == nil {
					t.Fatalf("start %s, end %s: want an error, the end is earlier than the start", tc.start, tc.end)
				}
				if details := cueerrors.Details(err, nil); !strings.Contains(details, endBeforeStartMessage) {
					t.Fatalf("start %s, end %s: want an error containing %q, got %v", tc.start, tc.end, endBeforeStartMessage, details)
				}
			})
		}
	}
}

// TestEndNotBeforeStartNeedsBoth checks that the rule only applies when both
// times are recorded: an assessment log may record either alone.
func TestEndNotBeforeStartNeedsBoth(t *testing.T) {
	schema := schemaValue.LookupPath(cue.ParsePath("#AssessmentLog"))
	for _, missing := range []string{"start", "end"} {
		t.Run("without "+missing, func(t *testing.T) {
			doc := timeOrderDocuments("2025-08-22T16:02:00Z", "2024-08-22T16:02:00Z")["#AssessmentLog"]
			delete(doc, missing)
			if err := schema.Unify(schemaCtx.Encode(doc)).Validate(cue.Concrete(true)); err != nil {
				t.Fatalf("want valid without %s, got %v", missing, cueerrors.Details(err, nil))
			}
		})
	}
}
