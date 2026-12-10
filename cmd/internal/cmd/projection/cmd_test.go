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

func TestCue2OpenAPICmdRejectsPositionalArgs(t *testing.T) {
	schemaDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(schemaDir, "cue.mod"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(schemaDir, "cue.mod", "module.cue"), []byte("module: \"example.com/p@v0\"\nlanguage: version: \"v0.15.1\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(schemaDir, "schema.cue"), []byte("@gemara(status=\"stable\")\npackage p\n#A: {id: string}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("single positional arg creates no files", func(t *testing.T) {
		outDir := t.TempDir()
		outYaml := filepath.Join(outDir, "openapi.yaml")
		manifestJSON := filepath.Join(outDir, "manifest.json")

		cmd := NewCue2OpenAPICmd()
		cmd.SetArgs([]string{"--schema", schemaDir, "--output", outYaml, "--manifest", manifestJSON, "unexpected.cue"})
		t.Cleanup(func() { cmd.SetArgs(nil) })

		err := cmd.Execute()
		if err == nil {
			t.Fatal("expected cue2openapi to reject unexpected positional arg, got nil")
		}
		if _, statErr := os.Stat(outYaml); !os.IsNotExist(statErr) {
			t.Errorf("expected %s not to be created, stat err = %v", outYaml, statErr)
		}
		if _, statErr := os.Stat(manifestJSON); !os.IsNotExist(statErr) {
			t.Errorf("expected %s not to be created, stat err = %v", manifestJSON, statErr)
		}
	})

	t.Run("multiple positional args preserve sentinel files", func(t *testing.T) {
		outDir := t.TempDir()
		outYaml := filepath.Join(outDir, "openapi.yaml")
		manifestJSON := filepath.Join(outDir, "manifest.json")
		const outSentinel = "sentinel-openapi"
		const manifestSentinel = "sentinel-manifest"
		if err := os.WriteFile(outYaml, []byte(outSentinel), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(manifestJSON, []byte(manifestSentinel), 0o644); err != nil {
			t.Fatal(err)
		}

		cmd := NewCue2OpenAPICmd()
		cmd.SetArgs([]string{"--schema", schemaDir, "--output", outYaml, "--manifest", manifestJSON, "extra1.cue", "extra2.cue"})
		t.Cleanup(func() { cmd.SetArgs(nil) })

		err := cmd.Execute()
		if err == nil {
			t.Fatal("expected cue2openapi to reject multiple positional args, got nil")
		}
		if got, err := os.ReadFile(outYaml); err != nil || string(got) != outSentinel {
			t.Errorf("output file was modified: %q (err=%v)", got, err)
		}
		if got, err := os.ReadFile(manifestJSON); err != nil || string(got) != manifestSentinel {
			t.Errorf("manifest file was modified: %q (err=%v)", got, err)
		}
	})

	t.Run("args after double dash", func(t *testing.T) {
		outDir := t.TempDir()
		outYaml := filepath.Join(outDir, "openapi.yaml")

		cmd := NewCue2OpenAPICmd()
		cmd.SetArgs([]string{"--schema", schemaDir, "--output", outYaml, "--", "unexpected.cue"})
		t.Cleanup(func() { cmd.SetArgs(nil) })

		if err := cmd.Execute(); err == nil {
			t.Fatal("expected cue2openapi to reject positional arg after --, got nil")
		}
		if _, statErr := os.Stat(outYaml); !os.IsNotExist(statErr) {
			t.Errorf("expected %s not to be created, stat err = %v", outYaml, statErr)
		}
	})

	t.Run("rejects before RunE schema loading", func(t *testing.T) {
		outDir := t.TempDir()
		nonExistent := filepath.Join(outDir, "missing-schema")

		cmd := NewCue2OpenAPICmd()
		cmd.SetArgs([]string{"--schema", nonExistent, "--output", filepath.Join(outDir, "out.yaml"), "unexpected.cue"})
		t.Cleanup(func() { cmd.SetArgs(nil) })

		err := cmd.Execute()
		if err == nil {
			t.Fatal("expected error for unexpected positional arg, got nil")
		}
		if strings.Contains(err.Error(), "missing-schema") || strings.Contains(err.Error(), "no CUE package") {
			t.Fatalf("expected arg validation before RunE, got schema loading error: %v", err)
		}
	})
}
