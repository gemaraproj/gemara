// SPDX-License-Identifier: Apache-2.0

package projection

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewCue2OpenAPICmdStructure(t *testing.T) {
	cmd := NewCue2OpenAPICmd()
	if cmd.Use != "cue2openapi" {
		t.Fatalf("expected Use to be 'cue2openapi', got %q", cmd.Use)
	}

	flags := []string{"schema", "output", "manifest", "root", "version", "title"}
	for _, f := range flags {
		if cmd.Flags().Lookup(f) == nil {
			t.Errorf("expected flag --%s to be defined on cue2openapi command", f)
		}
	}
}

func TestCue2OpenAPICmdHelp(t *testing.T) {
	cmd := NewCue2OpenAPICmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--help"})
	t.Cleanup(func() {
		cmd.SetOut(nil)
		cmd.SetErr(nil)
		cmd.SetArgs(nil)
	})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error running cue2openapi --help: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "cue2openapi") {
		t.Errorf("expected help output to mention 'cue2openapi', got:\n%s", out)
	}
	if !strings.Contains(out, "--schema") {
		t.Errorf("expected help output to document '--schema', got:\n%s", out)
	}
}

func TestCue2OpenAPICmdExecution(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test invoking CUE generation in -short mode")
	}

	tmpDir := t.TempDir()
	outYaml := filepath.Join(tmpDir, "openapi.yaml")
	manifestJSON := filepath.Join(tmpDir, "manifest.json")

	cmd := NewCue2OpenAPICmd()
	cmd.SetArgs([]string{
		"--schema", "../../../..",
		"--output", outYaml,
		"--manifest", manifestJSON,
		"--title", "Gemara CLI Test Title",
		"--version", "v9.9.9",
		"--root", "#EvaluationLog",
	})
	t.Cleanup(func() {
		cmd.SetArgs(nil)
	})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("cue2openapi execution failed: %v", err)
	}

	yamlContent, err := os.ReadFile(outYaml)
	if err != nil {
		t.Fatalf("reading generated openapi.yaml: %v", err)
	}
	if !strings.Contains(string(yamlContent), "Gemara CLI Test Title") {
		t.Errorf("expected openapi.yaml to contain title 'Gemara CLI Test Title'")
	}
	if !strings.Contains(string(yamlContent), "v9.9.9") {
		t.Errorf("expected openapi.yaml to contain version 'v9.9.9'")
	}

	manifestContent, err := os.ReadFile(manifestJSON)
	if err != nil {
		t.Fatalf("reading generated manifest.json: %v", err)
	}
	if len(manifestContent) == 0 {
		t.Errorf("expected manifest.json to be non-empty")
	}
}

func TestCue2OpenAPICmdExecutionWithoutManifest(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test invoking CUE generation in -short mode")
	}

	tmpDir := t.TempDir()
	outYaml := filepath.Join(tmpDir, "openapi.yaml")

	cmd := NewCue2OpenAPICmd()
	cmd.SetArgs([]string{
		"--schema", "../../../..",
		"--output", outYaml,
		"--manifest", "",
	})
	t.Cleanup(func() {
		cmd.SetArgs(nil)
	})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("cue2openapi execution without manifest failed: %v", err)
	}

	if _, err := os.Stat(outYaml); err != nil {
		t.Fatalf("expected output file to exist: %v", err)
	}
}

func TestCue2OpenAPICmdInvalidSchema(t *testing.T) {
	cmd := NewCue2OpenAPICmd()
	tmpDir := t.TempDir()
	nonExistent := filepath.Join(tmpDir, "does-not-exist")

	cmd.SetArgs([]string{
		"--schema", nonExistent,
		"--output", filepath.Join(tmpDir, "out.yaml"),
	})
	t.Cleanup(func() {
		cmd.SetArgs(nil)
	})

	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected error when running cue2openapi on nonexistent schema dir, got nil")
	}
}

func TestCue2OpenAPICmdCollidingOutputAndManifestPaths(t *testing.T) {
	tests := []struct {
		name     string
		output   func(dir string) string
		manifest func(dir string) string
	}{
		{
			name:     "identical paths",
			output:   func(dir string) string { return filepath.Join(dir, "out.json") },
			manifest: func(dir string) string { return filepath.Join(dir, "out.json") },
		},
		{
			name:     "equivalent relative and cleaned paths",
			output:   func(dir string) string { return filepath.Join(dir, "sub", "..", "out.json") },
			manifest: func(dir string) string { return filepath.Join(dir, "out.json") },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			cmd := NewCue2OpenAPICmd()
			cmd.SetArgs([]string{
				"--schema", "../../../..",
				"--output", tc.output(tmpDir),
				"--manifest", tc.manifest(tmpDir),
			})
			t.Cleanup(func() {
				cmd.SetArgs(nil)
			})

			err := cmd.Execute()
			if err == nil {
				t.Fatalf("expected error when output and manifest paths collide, got nil")
			}
			if !strings.Contains(err.Error(), "must not refer to the same file") {
				t.Fatalf("expected colliding path error message, got: %v", err)
			}
		})
	}
}

func TestCue2OpenAPICmdRejectsInputFileDestinations(t *testing.T) {
	const moduleCue = "module: \"example.com/verify@v1\"\nlanguage: version: \"v0.15.1\"\n"
	const schemaCue = "@gemara(status=\"stable\")\npackage verify\n\n#Widget: {id: string}\n"

	tests := []struct {
		name string
		flag string
		file string
	}{
		{"output is a CUE source", "--output", "schema.cue"},
		{"output is the module file", "--output", filepath.Join("cue.mod", "module.cue")},
		{"output is VERSION", "--output", "VERSION"},
		{"manifest is a CUE source", "--manifest", "schema.cue"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{
				"schema.cue":                           schemaCue,
				filepath.Join("cue.mod", "module.cue"): moduleCue,
				"VERSION":                              "v1.2.3\n",
			}
			for name, content := range files {
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			args := []string{"--schema", dir}
			target := filepath.Join(dir, tc.file)
			if tc.flag == "--manifest" {
				args = append(args, "--output", filepath.Join(dir, "openapi.yaml"))
			}
			args = append(args, tc.flag, target)

			cmd := NewCue2OpenAPICmd()
			cmd.SetArgs(args)
			cmd.SilenceUsage = true
			t.Cleanup(func() { cmd.SetArgs(nil) })

			err := cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), "is an input file") {
				t.Fatalf("expected an input-file error, got %v", err)
			}
			got, readErr := os.ReadFile(target)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(got) != files[tc.file] {
				t.Errorf("input file %s was modified:\n%s", tc.file, got)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "openapi.yaml")); statErr == nil {
				t.Errorf("openapi.yaml was written even though the command failed")
			}
		})
	}
}
