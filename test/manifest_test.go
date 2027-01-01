// SPDX-License-Identifier: Apache-2.0

package schema_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	cueerrors "cuelang.org/go/cue/errors"
	cuejson "cuelang.org/go/encoding/json"
	cueyaml "cuelang.org/go/encoding/yaml"
)

// manifestPath is the fixture manifest, relative to this directory. Paths
// inside it are relative to the repository root.
const manifestPath = "test-data/fixtures.yaml"

// manifestSchema is the shape of fixtures.yaml. It is closed, so a misspelt
// key fails here instead of being ignored. schema.expect is a portable result
// that tools outside CUE can use, in the style of the expect codes in the
// bundle conformance test data proposed in #648. It is required (expect!), so
// a row cannot leave it out and have CUE pick the outcome from the other
// keys. cue-error, cue-excludes, and cue-only are specific to CUE, so the
// format leaves them optional; TestFixtureManifest still requires cue-error on
// invalid rows.
const manifestSchema = `
#Fixture: close({
	files: [string, ...string]
	definition: =~"^#"
	description: string & !=""
	schema: close({expect!: "ok"}) | close({
		expect!: "invalid"
		"cue-error"?: string & !=""
		"cue-excludes"?: [string & !="", ...string & !=""]
		"cue-only"?: string & !=""
	})
})
fixtures: [...#Fixture]
`

type fixture struct {
	Files       []string `json:"files"`
	Definition  string   `json:"definition"`
	Description string   `json:"description"`
	Schema      struct {
		Expect      string   `json:"expect"`
		CueError    string   `json:"cue-error"`
		CueExcludes []string `json:"cue-excludes"`
		CueOnly     string   `json:"cue-only"`
	} `json:"schema"`
}

// loadManifest reads fixtures.yaml, checks it against manifestSchema and
// returns its rows.
func loadManifest(t *testing.T) []fixture {
	t.Helper()
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	file, err := cueyaml.Extract(manifestPath, data)
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	shape := schemaCtx.CompileString(manifestSchema)
	v := shape.Unify(schemaCtx.BuildFile(file))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("manifest does not match its schema: %v", cueerrors.Details(err, nil))
	}
	var m struct {
		Fixtures []fixture `json:"fixtures"`
	}
	if err := v.Decode(&m); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	return m.Fixtures
}

// TestFixtureManifest validates each listed file against its definition and
// checks the outcome its row records: ok, or invalid with an error that
// contains the row's cue-error substring and, when the row lists
// cue-excludes, no error that contains any of them.
func TestFixtureManifest(t *testing.T) {
	for _, f := range loadManifest(t) {
		if len(f.Files) != 1 {
			t.Errorf("%v: schema outcomes are per file; list one file per row", f.Files)
			continue
		}
		file := f.Files[0]
		t.Run(strings.TrimPrefix(file, "test/test-data/")+" "+f.Definition, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", file))
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			def := schemaValue.LookupPath(cue.ParsePath(f.Definition))
			if def.Err() != nil {
				t.Fatalf("lookup %s: %v", f.Definition, def.Err())
			}
			var verr error
			switch filepath.Ext(file) {
			case ".json":
				verr = cuejson.Validate(data, def)
			case ".yaml", ".yml":
				verr = cueyaml.Validate(data, def)
			default:
				t.Fatalf("unsupported extension %q", filepath.Ext(file))
			}
			switch {
			case f.Schema.Expect == "ok" && verr != nil:
				t.Errorf("listed as ok (%s), but: %v", f.Description, verr)
			case f.Schema.Expect == "invalid" && verr == nil:
				t.Errorf("listed as invalid (%s), but it validates", f.Description)
			case f.Schema.Expect == "ok":
				// Valid as listed.
			case f.Schema.CueError == "":
				// Without a cue-error, a bad fixture that fails for the
				// wrong reason would still pass.
				t.Errorf("listed as invalid (%s), but has no cue-error; add part of one of these messages:\n%s", f.Description, cueerrors.Details(verr, nil))
			default:
				if !anyErrorContains(verr, f.Schema.CueError) {
					t.Errorf("no error contains %q; got:\n%s", f.Schema.CueError, cueerrors.Details(verr, nil))
				}
			}
			if len(f.Schema.CueExcludes) > 0 {
				checkExcludes(t, data, file, def, f.Schema.CueExcludes)
			}
		})
	}
}

// anyErrorContains reports whether any error in err contains substr, not
// just the first that err.Error() shows. e.Error() has no file positions, so
// the match does not depend on where the repo is checked out.
func anyErrorContains(err error, substr string) bool {
	for _, e := range cueerrors.Errors(err) {
		if strings.Contains(e.Error(), substr) {
			return true
		}
	}
	return false
}

// checkExcludes fails when any error the document has contains one of
// excludes: an invalid document must fail for its own reason, and not also
// report errors against parts of it that are valid. Validate without
// cue.All can stop before reporting every error, so the document is unified
// with the definition and validated whole, which reports them all; checking
// only some could miss the very error an exclude is there to catch.
func checkExcludes(t *testing.T, data []byte, file string, def cue.Value, excludes []string) {
	t.Helper()
	// YAML is a superset of JSON, so this reads both kinds of fixture.
	parsed, err := cueyaml.Extract(file, data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	all := def.Unify(schemaCtx.BuildFile(parsed)).Validate(cue.All(), cue.Concrete(true))
	if all == nil {
		t.Fatal("cue-excludes needs an invalid document, but it validates")
	}
	for _, x := range excludes {
		if anyErrorContains(all, x) {
			t.Errorf("errors contain cue-excludes entry %q:\n%s", x, cueerrors.Details(all, nil))
		}
	}
}

// TestFixtureManifestListsEveryFile fails when a file under test-data or
// examples has no row, so a fixture cannot be added without saying what it is
// for.
func TestFixtureManifestListsEveryFile(t *testing.T) {
	fixtures := loadManifest(t)
	listed := map[string]bool{}
	rows := map[string]bool{}
	var firsts []string
	for _, f := range fixtures {
		firsts = append(firsts, f.Files[0])
		key := strings.Join(f.Files, " ") + " " + f.Definition
		if rows[key] {
			t.Errorf("%v %s is listed more than once", f.Files, f.Definition)
		}
		rows[key] = true
		for _, file := range f.Files {
			listed[file] = true
			if _, err := os.Stat(filepath.Join("..", file)); err != nil {
				t.Errorf("listed file %s: %v", file, err)
			}
		}
	}
	for _, root := range []string{"test-data", filepath.Join("..", "examples")} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || path == filepath.FromSlash(manifestPath) {
				return err
			}
			// Relative to the repository root, as in the manifest.
			rel := filepath.ToSlash(filepath.Join("test", path))
			if !listed[rel] {
				t.Errorf("%s has no row in %s; add one, for example:\n%s", rel, manifestPath, rowTemplate(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// Sorted rows put concurrent additions in different places in the file.
	for i := 1; i < len(firsts); i++ {
		if firsts[i] < firsts[i-1] {
			t.Errorf("rows in %s are not sorted by their first file: %s comes after %s", manifestPath, firsts[i], firsts[i-1])
			break
		}
	}
}

// rowTemplate drafts a manifest row for an unlisted file, ready to paste and
// finish. The definition comes from the file's metadata.type and the outcome
// from its bad- prefix; both are guesses for the author to check.
func rowTemplate(rel string) string {
	def := "#?"
	if data, err := os.ReadFile(filepath.Join("..", rel)); err == nil {
		// YAML is a superset of JSON, so this reads both kinds of fixture.
		if file, err := cueyaml.Extract(rel, data); err == nil {
			typ := schemaCtx.BuildFile(file).LookupPath(cue.ParsePath("metadata.type"))
			if s, err := typ.String(); err == nil && s != "" {
				def = "#" + s
			}
		}
	}
	schema := "      expect: ok\n"
	if strings.HasPrefix(filepath.Base(rel), "bad") {
		schema = "      expect: invalid\n      cue-error: '<part of the CUE error message>'\n"
	}
	return "  - files: [" + rel + "]\n" +
		"    definition: '" + def + "'\n" +
		"    description: '<what this fixture tests>'\n" +
		"    schema:\n" + schema
}
