// SPDX-License-Identifier: Apache-2.0

package jsonschema

import "encoding/json"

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
