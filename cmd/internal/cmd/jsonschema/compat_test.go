// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"encoding/json"
	"os/exec"
	"testing"
)

// requireCue skips t when the cue CLI is not available on PATH.
func requireCue(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("cue"); err != nil {
		t.Skip("cue binary not found on PATH; skipping test")
	}
}

// generateMap runs Generate and returns the document as untyped JSON, so
// tests can inspect it the same way a downstream consumer would.
func generateMap(g *Generator) (map[string]any, error) {
	doc, err := g.Generate()
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	return m, json.Unmarshal(b, &m)
}
