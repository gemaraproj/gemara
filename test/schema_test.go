// SPDX-License-Identifier: Apache-2.0

package schema_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	cueyaml "cuelang.org/go/encoding/yaml"
)

// The schema test cases live in test-data/fixtures.yaml, which
// manifest_test.go checks. This file builds the schema they run against.

var schemaValue cue.Value
var schemaCtx *cue.Context

func TestAssessmentIdentity(t *testing.T) {
	data, err := os.ReadFile("./test-data/good-evaluation-log-execution.yaml")
	if err != nil {
		t.Fatal(err)
	}
	def := schemaValue.LookupPath(cue.ParsePath("#EvaluationLog"))

	// ctx renders the method block the fixture uses.
	ctx := func(ref, entry string) string {
		return "    method:\n      reference-id: " + ref + "\n      entry-id: " + entry
	}
	planRef := "    plan:\n      reference-id: security-policy\n      entry-id: AP-AC-01\n"
	probeExecutor := "    executor:\n      id: pvtr-github-repo\n      name: PVTR GitHub Repository Probe\n      type: Software\n      uri: \"https://github.com/revanite-io/pvtr-github-repo\"\n"
	reviewExecutor := "    executor:\n      id: platform-security\n      name: Platform Security Review\n      type: Human\n      contact:\n        name: Platform Security\n        affiliation: Example Org\n"
	// The probe's parameter values sit with its plan, so removing the plan removes them too.
	probeParams := "    # The values this run used for the plan's parameters.\n    parameter-values:\n    - id: mfa-methods\n      value: totp\n    - id: scope\n      value: organization\n"
	probe := planRef + ctx("security-policy", "EM-AC-01-probe") + "\n" + probeParams
	review := planRef + ctx("security-policy", "EM-AC-01-review") + "\n"

	tests := []struct {
		name         string
		replacements []string
		wantErr      bool
		errContains  string
	}{
		{
			name:         "cited plan with empty method",
			replacements: []string{"entry-id: EM-AC-01-probe", `entry-id: ""`},
			wantErr:      true,
			errContains:  `.method."entry-id"`,
		},
		{
			name:         "fallback with empty method",
			replacements: []string{"entry-id: EM-BASELINE-SCAN", `entry-id: ""`},
			wantErr:      true,
			errContains:  `.method."entry-id"`,
		},
		{
			// Parameters are declared on an assessment plan, so values with no plan
			// have nothing to be values of.
			name: "parameter values without a plan",
			replacements: []string{
				"entry-id: EM-BASELINE-SCAN\n",
				"entry-id: EM-BASELINE-SCAN\n    parameter-values:\n    - id: scope\n      value: organization\n",
			},
			wantErr:     true,
			errContains: "_parameterValuesNeedPlan",
		},
		{
			name: "two values for one parameter",
			replacements: []string{
				"      value: organization\n",
				"      value: organization\n    - id: scope\n      value: repository\n",
			},
			wantErr:     true,
			errContains: "_uniqueParameterValues",
		},
		{
			name: "cited plan with a method from another policy",
			replacements: []string{
				ctx("security-policy", "EM-AC-01-probe"), ctx("other-policy", "EM-AC-01-probe"),
			},
			wantErr:     true,
			errContains: `.method."reference-id"`,
		},
		{
			name: "distinct plans and methods containing slashes",
			replacements: []string{
				"entry-id: AP-AC-01\n" + ctx("security-policy", "EM-AC-01-probe"),
				"entry-id: AP/AC-01\n" + ctx("security-policy", "X"),
				"entry-id: AP-AC-01\n" + ctx("security-policy", "EM-AC-01-review"),
				"entry-id: AP\n" + ctx("security-policy", "AC-01/X"),
				"id: platform-security", "id: pvtr-github-repo",
			},
		},
		{
			name: "duplicate identities containing slashes",
			replacements: []string{
				"entry-id: AP-AC-01", "entry-id: AP/AC-01",
				"entry-id: EM-AC-01-probe", "entry-id: AC-01/X",
				"entry-id: EM-AC-01-review", "entry-id: AC-01/X",
				"id: platform-security", "id: pvtr-github-repo",
			},
			wantErr:     true,
			errContains: "_uniqueAssessments",
		},
		{
			name: "one method run by two executors under a cited plan",
			replacements: []string{
				ctx("security-policy", "EM-AC-01-review"), ctx("security-policy", "EM-AC-01-probe"),
			},
		},
		{
			name: "one method run twice by one executor under a cited plan",
			replacements: []string{
				ctx("security-policy", "EM-AC-01-review"), ctx("security-policy", "EM-AC-01-probe"),
				"id: platform-security", "id: pvtr-github-repo",
			},
			wantErr:     true,
			errContains: "_uniqueAssessments",
		},
		{
			// The key marks an omitted executor as "absent", so an executor whose id
			// is "absent" must not collide with one that is left out.
			name: "executor id absent differs from an omitted executor under a cited plan",
			replacements: []string{
				ctx("security-policy", "EM-AC-01-review"), ctx("security-policy", "EM-AC-01-probe"),
				reviewExecutor, "",
				"id: pvtr-github-repo", "id: absent",
			},
		},
		{
			name: "two plan-less records with no method and no executor",
			replacements: []string{
				probe, "", review, "", probeExecutor, "", reviewExecutor, "",
			},
		},
		{
			name: "two plan-less records with different executors",
			replacements: []string{
				probe, "", review, "",
			},
		},
		{
			name: "two plan-less records with the same executor and no method",
			replacements: []string{
				probe, "", review, "",
				"id: platform-security", "id: pvtr-github-repo",
			},
		},
		{
			name: "same plan id and method under two policies",
			replacements: []string{
				"reference-id: security-policy\n      entry-id: AP-AC-01\n" + ctx("security-policy", "EM-AC-01-review"),
				"reference-id: other-policy\n      entry-id: AP-AC-01\n" + ctx("other-policy", "EM-AC-01-probe"),
				"id: platform-security", "id: pvtr-github-repo",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := strings.NewReplacer(tt.replacements...).Replace(string(data))
			validationErr := cueyaml.Validate([]byte(input), def)
			if tt.wantErr && validationErr == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !tt.wantErr && validationErr != nil {
				t.Fatalf("unexpected validation error: %v", validationErr)
			}
			if validationErr != nil && !strings.Contains(validationErr.Error(), tt.errContains) {
				t.Errorf("error %q does not contain %q", validationErr.Error(), tt.errContains)
			}
		})
	}
}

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
