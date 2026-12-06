// SPDX-License-Identifier: Apache-2.0

package projection

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stabilityError runs the check over files parsed as they are written.
func stabilityError(t *testing.T, files map[string]string) error {
	t.Helper()
	inst := instanceOf(t, files)
	statuses, err := fileStatuses(inst)
	if err != nil {
		t.Fatal(err)
	}
	uses, err := definitionUses(inst.Files)
	if err != nil {
		return err
	}
	return checkStableReferences(uses, statuses)
}

func TestCheckStableReferences(t *testing.T) {
	const stable, experimental, deprecated = "@gemara(status=\"stable\")\npackage p\n", "@gemara(status=\"experimental\")\npackage p\n", "@gemara(status=\"deprecated\")\npackage p\n"
	tests := []struct {
		name  string
		files map[string]string
		want  []string // substrings of the error; nil when the files pass
	}{
		{
			name: "stable references stable",
			files: map[string]string{
				"a.cue": stable + "#A: b: #B\n",
				"b.cue": stable + "#B: string\n",
			},
		},
		{
			name: "experimental references experimental and stable",
			files: map[string]string{
				"a.cue": stable + "#A: string\n",
				"b.cue": experimental + "#B: {a: #A, c: #C}\n#C: string\n",
			},
		},
		{
			name: "a name in a comment is not a reference",
			files: map[string]string{
				"a.cue": stable + "// #B is experimental, so #A does not use it.\n#A: string\n",
				"b.cue": experimental + "#B: string\n",
			},
		},
		{
			name: "stable references experimental",
			files: map[string]string{
				"a.cue": stable + "#A: b: #B\n",
				"b.cue": experimental + "#B: string\n",
			},
			want: []string{"a.cue:3:8: stable a.cue names #B, which experimental b.cue declares"},
		},
		{
			// Deprecated is still stable, only on its way to being replaced.
			name: "stable references deprecated",
			files: map[string]string{
				"a.cue": stable + "#A: b: #B\n",
				"b.cue": deprecated + "#B: string\n",
			},
		},
		{
			name: "deprecated references stable and deprecated",
			files: map[string]string{
				"a.cue": deprecated + "#A: {b: #B, c: #C}\n#C: string\n",
				"b.cue": stable + "#B: string\n",
			},
		},
		{
			// A deprecated file is held to the same rule as a stable one.
			name: "deprecated references experimental",
			files: map[string]string{
				"a.cue": deprecated + "#A: b: #B\n",
				"b.cue": experimental + "#B: string\n",
			},
			want: []string{"a.cue:3:8: deprecated a.cue names #B, which experimental b.cue declares"},
		},
		{
			name: "deprecated file adds to a stable definition",
			files: map[string]string{
				"a.cue": stable + "#A: b: string\n#C: a: #A\n",
				"b.cue": deprecated + "#A: c?: string\n",
			},
		},
		{
			// Only the experimental part of #A is reported, from each file
			// that names it.
			name: "a stable definition declared in stable, deprecated and experimental files",
			files: map[string]string{
				"a.cue": stable + "#A: b: string\n",
				"b.cue": deprecated + "#A: c?: string\n",
				"c.cue": experimental + "#A: d?: string\n",
			},
			want: []string{"a.cue:3:1: stable a.cue names #A, which experimental c.cue declares", "b.cue:3:1: deprecated b.cue names #A, which experimental c.cue declares"},
		},
		{
			name: "experimental file adds to a deprecated definition",
			files: map[string]string{
				"a.cue": deprecated + "#A: b: string\n",
				"b.cue": experimental + "#A: c?: string\n",
			},
			want: []string{"a.cue:3:1: deprecated a.cue names #A, which experimental b.cue declares"},
		},
		{
			// CUE merges both declarations into one #A, so the experimental
			// field is part of the stable schema.
			name: "experimental file adds to a stable definition",
			files: map[string]string{
				"a.cue": stable + "#A: b: string\n",
				"b.cue": experimental + "#A: c?: string\n",
			},
			want: []string{"a.cue:3:1: stable a.cue names #A, which experimental b.cue declares"},
		},
		{
			name: "reference inside a cross-field rule",
			files: map[string]string{
				"a.cue": stable + "#A: {\n\tb?: string\n\tif b != _|_ {\n\t\tc: #B\n\t}\n}\n",
				"b.cue": experimental + "#B: string\n",
			},
			want: []string{"a.cue:6:6: stable a.cue names #B"},
		},
		{
			name: "hidden definitions count",
			files: map[string]string{
				"a.cue": stable + "#A: b: #_B & _#C\n",
				"b.cue": experimental + "#_B: string\n_#C: string\n",
			},
			want: []string{"names #_B, which experimental b.cue", "names _#C, which experimental b.cue"},
		},
		{
			// Every use is listed, so one run shows all of them.
			name: "each use is reported",
			files: map[string]string{
				"a.cue": stable + "#A: {b: #B, c: #B}\n",
				"b.cue": experimental + "#B: string\n",
			},
			want: []string{"a.cue:3:9: stable a.cue names #B", "a.cue:3:16: stable a.cue names #B"},
		},
		{
			name: "a use is reported once per declaring file",
			files: map[string]string{
				"a.cue": stable + "#A: b: #B\n",
				"b.cue": experimental + "#B: c?: string\n#B: d?: string\n",
			},
			want: []string{"a.cue:3:8: stable a.cue names #B, which experimental b.cue declares"},
		},
		{
			// _t is visible in every file of the package, so a.cue's #A would
			// take the experimental pattern without naming a definition.
			name: "a top-level hidden field is refused",
			files: map[string]string{
				"a.cue": stable + "#A: b: _t\n",
				"b.cue": experimental + "_t: =~\"^exp\"\n",
			},
			want: []string{"a schema file may not declare a top-level field that isn't a definition (#X, #_X or _#X), since any file of the package can refer to it and the stable-reference check only follows definitions:\n  b.cue:3:1: _t"},
		},
		{
			name: "a definition selected from a top-level hidden field is refused",
			files: map[string]string{
				"a.cue": stable + "#A: b: _types.#B\n",
				"b.cue": experimental + "_types: #B: string\n",
			},
			want: []string{"b.cue:3:1: _types"},
		},
		{
			name: "a top-level regular field is refused",
			files: map[string]string{
				"a.cue": stable + "#A: b: t\n",
				"b.cue": experimental + "t: string\n",
			},
			want: []string{"b.cue:3:1: t"},
		},
		{
			// The position is the field's, not the label's after the alias,
			// and a label written over two lines is cut to its first.
			name: "an aliased field and a multi-line label are refused",
			files: map[string]string{
				"a.cue": stable + "#A: string\n",
				"b.cue": experimental + "X=_t: 1\n[=~\"^a\" |\n\t=~\"^b\"]: int\n",
			},
			want: []string{"b.cue:3:1: _t", "b.cue:4:1: [=~\"^a\" | ..."},
		},
		{
			name: "a hidden field in a top-level embedded struct is refused",
			files: map[string]string{
				"a.cue": stable + "#A: b: _t\n",
				"b.cue": experimental + "{\n\t_t: string\n}\n",
			},
			want: []string{"b.cue:4:2: _t"},
		},
		{
			// The rules in the schemas keep their helpers in hidden fields
			// inside a definition. Another file can only reach one through
			// the definition, which the check already follows.
			name: "a hidden field inside a definition is allowed",
			files: map[string]string{
				"a.cue": stable + "#A: {\n\t_t: string\n\tb:  _t\n}\n",
				"b.cue": experimental + "#B: _t: int\n",
			},
		},
		{
			name: "each non-stable declaring file is reported",
			files: map[string]string{
				"a.cue": stable + "#A: b: #B\n",
				"b.cue": experimental + "#B: c?: string\n",
				"c.cue": experimental + "#B: d?: string\n",
			},
			want: []string{"names #B, which experimental b.cue declares", "names #B, which experimental c.cue declares"},
		},
		{
			// A top-level embedded struct adds its fields to the package, so
			// b.cue declares part of #A here too.
			name: "experimental file adds to a stable definition through a top-level embedding",
			files: map[string]string{
				"a.cue": stable + "#A: b: string\n",
				"b.cue": experimental + "{\n\t#A: c?: string\n}\n",
			},
			want: []string{"stable a.cue names #A, which experimental b.cue declares"},
		},
		{
			name: "experimental file adds to a stable definition through a parenthesized embedding",
			files: map[string]string{
				"a.cue": stable + "#A: b: string\n",
				"b.cue": experimental + "({\n\t#A: c?: string\n})\n",
			},
			want: []string{"stable a.cue names #A, which experimental b.cue declares"},
		},
		{
			// value binds to the #B nested in #A, not to b.cue's #B.
			name: "a nested definition shadows a package-level one",
			files: map[string]string{
				"a.cue": stable + "#A: {\n\t#B: string\n\tvalue: #B\n\tlist: [for x in [1] {#B}]\n}\n",
				"b.cue": experimental + "#B: int\n",
			},
		},
		{
			name: "a nested label is not a package-level declaration",
			files: map[string]string{
				"a.cue": stable + "#A: #B: string\n",
				"b.cue": experimental + "#B: int\n",
			},
		},
		{
			// Inside #A, c names the package-level #C, which only b.cue declares.
			name: "a reference from inside a definition still binds to the package",
			files: map[string]string{
				"a.cue": stable + "#A: {\n\t#B: string\n\tdeep: {x: #B, y: #C}\n}\n",
				"b.cue": experimental + "#B: int\n#C: string\n",
			},
			want: []string{"a.cue:5:19: stable a.cue names #C, which experimental b.cue declares"},
		},
		{
			name: "experimental file adds to a stable definition through an aliased label",
			files: map[string]string{
				"a.cue": stable + "#A: b: string\n",
				"b.cue": experimental + "X=#A: c?: string\n#D: X\n",
			},
			want: []string{"stable a.cue names #A, which experimental b.cue declares"},
		},
		{
			name: "an aliased nested label is not a package-level declaration",
			files: map[string]string{
				"a.cue": stable + "#A: {X=#B: string, c: X}\n",
				"b.cue": experimental + "#B: int\n",
			},
		},
		{
			name: "a reference to a same-file definition is reported where it appears",
			files: map[string]string{
				"a.cue": stable + "#C: #A\n#A: b: string\n",
				"b.cue": experimental + "#A: c?: string\n",
			},
			want: []string{"a.cue:3:5: stable a.cue names #A, which experimental b.cue declares", "a.cue:4:1: stable a.cue names #A, which experimental b.cue declares"},
		},
		{
			// Embedding L merges its #X into the package-level #X, which the
			// syntax alone doesn't show.
			name: "a top-level embedding of a let is refused",
			files: map[string]string{
				"a.cue": stable + "let L = {#X: {s?: string}}\nL\n",
				"b.cue": experimental + "#X: {e?: string}\n",
			},
			want: []string{"only a struct literal can be embedded at the top level of a schema file, so the stable-reference check can see which definitions it adds to:\n  a.cue:4:1"},
		},
		{
			name: "a top-level embedding of a definition is refused",
			files: map[string]string{
				"a.cue": stable + "#A: {#X: {s?: string}}\n#A\n",
				"b.cue": experimental + "#X: {e?: string}\n",
			},
			want: []string{"a.cue:4:1"},
		},
		{
			// b.cue adds a.cue's nested #A to the package-level #A.
			name: "an experimental file embedding a stable definition is refused",
			files: map[string]string{
				"a.cue": stable + "#A: {value: string}\n#Container: {#A: {value: string}}\n",
				"b.cue": experimental + "#Container\n",
			},
			want: []string{"b.cue:3:1"},
		},
		{
			name: "a top-level embedded unification is refused",
			files: map[string]string{
				"a.cue": stable + "#A: b: string\n",
				"b.cue": experimental + "{#A: c?: string} & {}\n",
			},
			want: []string{"b.cue:3:1"},
		},
		{
			name: "an embedding inside a top-level comprehension is refused",
			files: map[string]string{
				"a.cue": stable + "for k, v in {a: {#X: string}} {\n\tv\n}\n",
			},
			want: []string{"a.cue:4:2"},
		},
		{
			name: "a selector names a definition of another package",
			files: map[string]string{
				"a.cue": stable + "import \"example.com/q\"\n#A: b: q.#B\n",
				"b.cue": experimental + "#B: string\n",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := stabilityError(t, tt.files)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("err = nil, want one containing %q", tt.want)
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("err = %v\nwant it to contain %q", err, w)
				}
			}
			if n := strings.Count(err.Error(), "\n  "); n != len(tt.want) {
				t.Errorf("err lists %d problem(s), want %d:\n%v", n, len(tt.want), err)
			}
		})
	}
}

// A stable schema that references an experimental type must stop generation
// of a real document, not only make the unit fail. Prep must also read names
// before prepare strips comprehensions, or a reference that only appears
// inside a cross-field rule would go unchecked.
func TestStableReferenceInsideRuleFailsGeneration(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"cue.mod/module.cue": "module: \"example.com/p@v0\"\nlanguage: version: \"v0.15.1\"\n",
		"a.cue":              "@gemara(status=\"stable\")\npackage p\n\n// A has a rule.\n#A: {\n\tb?: string\n\t// c is required when b is set.\n\tif b != _|_ {\n\t\tc: #B\n\t}\n}\n",
		"b.cue":              "@gemara(status=\"experimental\")\npackage p\n\n// B is experimental.\n#B: string\n",
	}
	for name, src := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := NewConverter("", "")
	if err := c.Load(dir); err != nil {
		t.Fatal(err)
	}
	if err := c.Prep(); err != nil {
		t.Fatal(err)
	}
	if err := c.Convert(dir, WithVersion("test")); err != nil {
		t.Fatal(err)
	}
	err := c.Post()
	if err == nil || !strings.Contains(err.Error(), "\n  a.cue:9:6: stable a.cue names #B, which experimental b.cue declares") {
		t.Fatalf("err = %v, want the reference inside the rule reported", err)
	}
}

// Reports print the base name of a file, as evaluationlog.cue:142:14, so CI
// output doesn't carry the path of the runner's checkout.
func TestStabilityPositionsHaveNoDirectory(t *testing.T) {
	dir := t.TempDir()
	const stable, experimental = "@gemara(status=\"stable\")\npackage p\n", "@gemara(status=\"experimental\")\npackage p\n"
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name: "a reference",
			files: map[string]string{
				filepath.Join(dir, "a.cue"): stable + "#A: b: #B\n",
				filepath.Join(dir, "b.cue"): experimental + "#B: string\n",
			},
			want: "\n  a.cue:3:8: stable a.cue names #B, which experimental b.cue declares",
		},
		{
			name: "a refused embedding",
			files: map[string]string{
				filepath.Join(dir, "a.cue"): stable + "#A: {#X: string}\n#A\n",
			},
			want: "\n  a.cue:4:1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := stabilityError(t, tt.files)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
			if strings.Contains(err.Error(), dir) {
				t.Errorf("err = %v, want no %s in it", err, dir)
			}
		})
	}

	_, info, _, err := loadPrepared("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range info.DefinitionUses {
		if !strings.HasPrefix(u.pos, filepath.Base(u.file)+":") || strings.ContainsAny(u.pos, `/\`) {
			t.Fatalf("%s in %s is printed as %q, want its base name, line and column", u.name, u.file, u.pos)
		}
	}
}

func TestRepositorySchemasReferenceOnlyStableTypes(t *testing.T) {
	_, info, inst, err := loadPrepared("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	statuses, err := fileStatuses(inst)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkStableReferences(info.DefinitionUses, statuses); err != nil {
		t.Fatal(err)
	}
	var names int
	for _, u := range info.DefinitionUses {
		if u.decl {
			names++
		}
	}
	if names == 0 {
		t.Fatal("no top-level definitions were found; definitionUses is not reading the schemas")
	}
}
