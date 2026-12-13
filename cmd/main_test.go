// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMainHelp(t *testing.T) {
	origArgs := os.Args
	t.Cleanup(func() {
		os.Args = origArgs
	})

	os.Args = []string{"gemara-tools", "--help"}
	main()
}

func TestCLIErrorOutput(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "gemara-tools")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if output, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gemara-tools: %v\n%s", err, output)
	}

	tests := []struct {
		name       string
		args       []string
		message    string
		wantOutput []string
	}{
		{
			name:       "unknown root flag",
			args:       []string{"--nonexistent-flag"},
			message:    "unknown flag: --nonexistent-flag",
			wantOutput: []string{"Usage:", "gemara-tools [command]"},
		},
		{
			name:       "unknown command",
			args:       []string{"cue2openap"},
			message:    `unknown command "cue2openap" for "gemara-tools"`,
			wantOutput: []string{"Did you mean this?\n\tcue2openapi", "Run 'gemara-tools --help' for usage."},
		},
		{
			name:    "unknown subcommand flag",
			args:    []string{"breaking-check", "--badflag"},
			message: "unknown flag: --badflag",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := exec.CommandContext(t.Context(), binary, tt.args...).CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
				t.Fatalf("expected exit status 1, got %v\n%s", err, output)
			}

			text := string(output)
			if count := strings.Count(text, tt.message); count != 1 {
				t.Errorf("expected error %q once, got %d occurrences in:\n%s", tt.message, count, text)
			}
			for _, want := range tt.wantOutput {
				if !strings.Contains(text, want) {
					t.Errorf("expected output to contain %q, got:\n%s", want, text)
				}
			}
		})
	}
}
