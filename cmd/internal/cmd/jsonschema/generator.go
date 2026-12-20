// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
)

const schemaDialect = "https://json-schema.org/draft/2020-12/schema"

// strictHelpers maps each hidden strict helper to the definition it refines.
// References to a helper are rewritten to its base; the helper's rules are
// added to the base by applyHelperRules.
var strictHelpers = map[string]string{
	"_AssessmentLogStrict": "AssessmentLog",
	"_EvidenceStrict":      "Evidence",
	"_MappingStrict":       "Mapping",
}

// Generator produces a canonical JSON Schema document from CUE definitions.
type Generator struct {
	schemaDir string
	cueBin    string
}

// NewGenerator creates a Generator targeting the specified CUE package directory.
func NewGenerator(schemaDir string) *Generator {
	return &Generator{
		schemaDir: schemaDir,
		cueBin:    "cue",
	}
}

// WithCueBin overrides the path to the cue binary.
func (g *Generator) WithCueBin(path string) *Generator {
	if path != "" {
		g.cueBin = path
	}
	return g
}

// DiscoverDefinitions returns all top-level exported definition names (#Name, excluding #_).
func (g *Generator) DiscoverDefinitions() ([]string, error) {
	absDir, err := filepath.Abs(g.schemaDir)
	if err != nil {
		return nil, fmt.Errorf("resolving schema directory: %w", err)
	}

	insts := load.Instances([]string{"."}, &load.Config{Dir: absDir})
	if len(insts) == 0 {
		return nil, fmt.Errorf("no CUE package found in %s", g.schemaDir)
	}
	inst := insts[0]
	if inst.Err != nil {
		return nil, fmt.Errorf("loading CUE package in %s: %w", g.schemaDir, inst.Err)
	}

	ctx := cuecontext.New()
	v := ctx.BuildInstance(inst)
	if err := v.Err(); err != nil {
		return nil, fmt.Errorf("building CUE instance in %s: %w", g.schemaDir, err)
	}

	it, err := v.Fields(cue.Definitions(true))
	if err != nil {
		return nil, fmt.Errorf("enumerating CUE definitions: %w", err)
	}

	var names []string
	for it.Next() {
		sel := it.Selector().String()
		if strings.HasPrefix(sel, "#") && !strings.HasPrefix(sel, "#_") {
			names = append(names, sel)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no definitions found in %s", g.schemaDir)
	}
	sort.Strings(names)
	return names, nil
}

// Generate builds the JSON Schema document containing all discovered definitions in $defs.
func (g *Generator) Generate() (*Schema, error) {
	if _, err := exec.LookPath(g.cueBin); err != nil {
		return nil, fmt.Errorf("cue binary %q not found on PATH: %w", g.cueBin, err)
	}

	names, err := g.DiscoverDefinitions()
	if err != nil {
		return nil, err
	}

	absDir, err := filepath.Abs(g.schemaDir)
	if err != nil {
		return nil, fmt.Errorf("resolving schema directory: %w", err)
	}

	defs := make(map[string]*Schema)
	for _, name := range names {
		export, err := g.exportDefinition(absDir, name)
		if err != nil {
			return nil, err
		}
		for k, v := range export.Defs {
			defs[normalizeDefName(k)] = v
		}
		export.Defs, export.Dialect = nil, ""

		// A root that is only a $ref must not replace the definition it points at.
		key := normalizeDefName(name)
		if _, imported := defs[key]; imported && export.isBareRef() {
			continue
		}
		defs[key] = export
	}

	for k := range defs {
		if strings.HasPrefix(k, "_") {
			delete(defs, k)
		}
	}

	// Helper rules go on base definitions before inlineBases copies them onto
	// inline-extended schemas (such as AssessmentLog.evidence.items) and before
	// relaxControlEvaluationAssessmentLogs copies AssessmentLog.
	if err := g.applyHelperRules(defs, absDir); err != nil {
		return nil, fmt.Errorf("applying helper rules: %w", err)
	}
	newDefIndex(defs).inlineBases()
	if err := relaxControlEvaluationAssessmentLogs(defs); err != nil {
		return nil, fmt.Errorf("scoping assessment logs: %w", err)
	}

	return &Schema{Dialect: schemaDialect, Defs: defs}, nil
}

// exportDefinition runs `cue def` for one definition and decodes the result,
// with every $ref rewritten to a plain #/$defs/<Name> pointer.
func (g *Generator) exportDefinition(absDir, name string) (*Schema, error) {
	cmd := exec.CommandContext(context.Background(), g.cueBin, "def", "-e", name, "--out", "jsonschema", ".")
	cmd.Dir = absDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("cue def for %s failed in %s: %w (output: %s)", name, absDir, err, string(out))
	}

	export, err := decodeSchema(out)
	if err != nil {
		return nil, fmt.Errorf("parsing JSON Schema exported for %s: %w", name, err)
	}
	export.walk(func(s *Schema) {
		if s.Ref != "" {
			s.Ref = normalizeRef(s.Ref)
		}
		normalizeArrayLength(s)
	})
	return export, nil
}

// normalizeRef turns cue's encoded references (#/$defs/#Name, %22-quoted
// names) into #/$defs/Name, and points strict helpers at their base.
func normalizeRef(ref string) string {
	name, ok := strings.CutPrefix(ref, defsPrefix)
	if !ok {
		return ref
	}
	name = strings.TrimPrefix(name, "#")
	name = strings.NewReplacer("%23", "", "%22", "").Replace(name)
	if base, ok := strictHelpers[name]; ok {
		name = base
	}
	return defsPrefix + name
}

func normalizeDefName(raw string) string {
	name := strings.TrimPrefix(raw, "#")
	if strings.HasPrefix(name, "\"") && strings.HasSuffix(name, "\"") {
		name = name[1 : len(name)-1]
	}
	return name
}

// Write writes the canonical JSON Schema to outputPath.
func (g *Generator) Write(outputPath string) error {
	schema, err := g.Generate()
	if err != nil {
		return err
	}

	b, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling JSON Schema: %w", err)
	}
	b = append(b, '\n')

	dir := filepath.Dir(outputPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating directory %s: %w", dir, err)
		}
	}

	return os.WriteFile(outputPath, b, 0o644)
}

// normalizeArrayLength moves minLength to minItems on arrays. cue v0.15
// emits minLength for [X, ...X], which Draft 2020-12 ignores on arrays.
func normalizeArrayLength(s *Schema) {
	if s.Type == "array" && s.MinLength != nil {
		s.MinItems, s.MinLength = s.MinLength, nil
	}
}
