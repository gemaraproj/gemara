// SPDX-License-Identifier: Apache-2.0

package diff

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rulesDoc returns an OpenAPI document with a Control schema carrying the given
// x-status and x-rules, plus a Catalog schema with one rule of its own so the
// document is never a pre-x-rules baseline unless noRules is set.
func rulesDoc(status string, rules []string, noRules bool) string {
	var b strings.Builder
	b.WriteString("openapi: 3.0.3\ninfo: {title: Gemara, version: v1.0.0}\ncomponents:\n  schemas:\n")
	b.WriteString("    Control:\n      type: object\n      properties:\n        id: {type: string}\n")
	if status != "" {
		b.WriteString("      x-status: " + status + "\n")
	}
	if len(rules) > 0 {
		b.WriteString("      x-rules:\n")
		for _, r := range rules {
			b.WriteString("        - " + r + "\n")
		}
	}
	b.WriteString("    Catalog:\n      type: object\n      properties:\n        title: {type: string}\n")
	if !noRules {
		b.WriteString("      x-rules:\n        - group ids must be unique\n")
	}
	return b.String()
}

func loadRulesDoc(t *testing.T, name, doc string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBreakingChangesReportsAddedRule(t *testing.T) {
	cases := []struct {
		name string
		base string
		rev  string
		want []string // x-rule-added texts expected on Control
	}{
		{
			name: "rule added to stable schema",
			base: rulesDoc("stable", []string{"control ids must be unique"}, false),
			rev:  rulesDoc("stable", []string{"control ids must be unique", "requirement ids must be unique within a control"}, false),
			want: []string{`added the rule "requirement ids must be unique within a control"`},
		},
		{
			name: "schema without x-status counts as stable",
			base: rulesDoc("", []string{"control ids must be unique"}, false),
			rev:  rulesDoc("", []string{"control ids must be unique", "a new rule"}, false),
			want: []string{`added the rule "a new rule"`},
		},
		{
			name: "reworded rule",
			base: rulesDoc("stable", []string{"control ids must be unique"}, false),
			rev:  rulesDoc("stable", []string{"control ids and titles must be unique"}, false),
			want: []string{`added the rule "control ids and titles must be unique"`},
		},
		{
			name: "first rule on a stable schema",
			base: rulesDoc("stable", nil, false),
			rev:  rulesDoc("stable", []string{"control ids must be unique"}, false),
			want: []string{`added the rule "control ids must be unique"`},
		},
		{
			name: "identical rules",
			base: rulesDoc("stable", []string{"control ids must be unique"}, false),
			rev:  rulesDoc("stable", []string{"control ids must be unique"}, false),
		},
		{
			name: "removed rule",
			base: rulesDoc("stable", []string{"control ids must be unique", "a second rule"}, false),
			rev:  rulesDoc("stable", []string{"control ids must be unique"}, false),
		},
		{
			name: "experimental in base",
			base: rulesDoc("experimental", []string{"control ids must be unique"}, false),
			rev:  rulesDoc("stable", []string{"control ids must be unique", "a new rule"}, false),
		},
		{
			name: "experimental in rev",
			base: rulesDoc("stable", []string{"control ids must be unique"}, false),
			rev:  rulesDoc("experimental", []string{"control ids must be unique", "a new rule"}, false),
		},
		{
			name: "baseline predates x-rules",
			base: rulesDoc("stable", nil, true),
			rev:  rulesDoc("stable", []string{"control ids must be unique"}, false),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base, err := loadWrapped(loadRulesDoc(t, "base.yaml", tc.base))
			if err != nil {
				t.Fatalf("load base: %v", err)
			}
			rev, err := loadWrapped(loadRulesDoc(t, "rev.yaml", tc.rev))
			if err != nil {
				t.Fatalf("load rev: %v", err)
			}
			got, err := breakingChanges(base, rev)
			if err != nil {
				t.Fatalf("breakingChanges: %v", err)
			}
			// Only rule changes are under test. Other checks still run: a
			// demotion to experimental is reported as api-stability-decreased.
			var texts []string
			for _, c := range got {
				if c.ID != ruleAddedID {
					continue
				}
				if c.Schema != "Control" {
					t.Fatalf("expected schema Control, got %+v", c)
				}
				texts = append(texts, c.Text)
			}
			if strings.Join(texts, "\n") != strings.Join(tc.want, "\n") {
				t.Fatalf("got %q, want %q", texts, tc.want)
			}
		})
	}
}

func TestBreakingChangesIgnoresRulesOnNewSchema(t *testing.T) {
	base, err := loadWrapped(loadRulesDoc(t, "base.yaml", rulesDoc("stable", []string{"control ids must be unique"}, false)))
	if err != nil {
		t.Fatalf("load base: %v", err)
	}
	rev := rulesDoc("stable", []string{"control ids must be unique"}, false) +
		"    Threat:\n      type: object\n      x-status: stable\n      x-rules:\n        - threat ids must be unique\n"
	revDoc, err := loadWrapped(loadRulesDoc(t, "rev.yaml", rev))
	if err != nil {
		t.Fatalf("load rev: %v", err)
	}
	got, err := breakingChanges(base, revDoc)
	if err != nil {
		t.Fatalf("breakingChanges: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("a new schema is not breaking, got %+v", got)
	}
}

func TestAddedRuleIsAllowlistedPerSchema(t *testing.T) {
	changes := []Change{
		{ID: ruleAddedID, Schema: "Control", Text: `added the rule "x"`},
		{ID: ruleAddedID, Schema: "Catalog", Text: `added the rule "y"`},
	}
	got := filterAllowed(changes, map[string]bool{"x-rule-added Control": true})
	if len(got) != 1 || got[0].Schema != "Catalog" {
		t.Fatalf("expected only the Catalog change to remain, got %+v", got)
	}
}

func TestBreakingCheckNotesSkippedRuleComparison(t *testing.T) {
	cases := []struct {
		name string
		base string
		want bool
	}{
		{name: "baseline without x-rules", base: rulesDoc("stable", nil, true), want: true},
		{name: "baseline with x-rules", base: rulesDoc("stable", []string{"control ids must be unique"}, false), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			old := notices
			notices = &buf
			t.Cleanup(func() { notices = old })

			rev := rulesDoc("stable", []string{"control ids must be unique"}, false)
			_, err := runBreakingCheck(breakingCheckOpts{
				basePath:      loadRulesDoc(t, "base.yaml", tc.base),
				candidatePath: loadRulesDoc(t, "rev.yaml", rev),
			})
			if err != nil {
				t.Fatalf("runBreakingCheck: %v", err)
			}
			got := strings.Contains(buf.String(), "lists no x-rules")
			if got != tc.want {
				t.Fatalf("note printed = %v, want %v (output %q)", got, tc.want, buf.String())
			}
		})
	}
}
