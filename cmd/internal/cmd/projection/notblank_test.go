// SPDX-License-Identifier: Apache-2.0

package projection

import (
	"path/filepath"
	"slices"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	"github.com/getkin/kin-openapi/openapi3"
)

// blankAllowed lists required strings in experimental schemas that may be
// blank, with the reason.
var blankAllowed = map[string]string{
	"RetentionObligation.anchor": "must match collected-at or a declared retention anchor id, and neither can be blank",
	"Statement.text":             "good-aigf.yaml has statements that carry only a title and recommendations",
}

// notBlankCases has a value for every character that _#NotBlank treats as
// whitespace, since one missing from the class would let a value that looks
// empty through.
var notBlankCases = []struct {
	name  string
	value string
	blank bool
}{
	{"empty", "", true},
	{"space", " ", true},
	{"tab", "\t", true},
	{"newline", "\n", true},
	{"vertical tab", "\v", true},
	{"form feed", "\f", true},
	{"carriage return", "\r", true},
	{"mixed ASCII whitespace", " \t\r\n ", true},
	{"no-break space", "\u00a0", true},
	{"ogham space mark", "\u1680", true},
	{"en quad", "\u2000", true},
	{"em quad", "\u2001", true},
	{"en space", "\u2002", true},
	{"em space", "\u2003", true},
	{"three-per-em space", "\u2004", true},
	{"four-per-em space", "\u2005", true},
	{"six-per-em space", "\u2006", true},
	{"figure space", "\u2007", true},
	{"punctuation space", "\u2008", true},
	{"thin space", "\u2009", true},
	{"hair space", "\u200a", true},
	{"line separator", "\u2028", true},
	{"paragraph separator", "\u2029", true},
	{"narrow no-break space", "\u202f", true},
	{"medium mathematical space", "\u205f", true},
	{"ideographic space", "\u3000", true},
	{"byte order mark", "\ufeff", true},
	{"single character", "a", false},
	{"padded text", "  text  ", false},
	{"text after a no-break space", "\u00a0x", false},
	{"inner spaces", "two words", false},
	{"non-Latin text", "\u65e5\u672c", false},
	// JavaScript's \s does not match U+200B, so it counts as content.
	{"zero width space", "\u200b", false},
}

// generatedDoc converts the repository's schemas and loads the result.
func generatedDoc(t *testing.T) *openapi3.T {
	t.Helper()
	out := filepath.Join(t.TempDir(), "projection.yaml")
	writeGenerated(t, out, "", "")
	doc, err := openapi3.NewLoader().LoadFromFile(out)
	if err != nil {
		t.Fatalf("the generated document does not load as OpenAPI 3: %v", err)
	}
	return doc
}

// CUE and OpenAPI validators must agree on which values are blank. Every field
// shares one pattern, so checking one field on each side is enough.
func TestNotBlankMeansTheSameInCUEAndOpenAPI(t *testing.T) {
	insts := load.Instances([]string{"."}, &load.Config{Dir: filepath.Join("..", "..", "..", "..")})
	schema := cuecontext.New().BuildInstance(insts[0])
	inCUE := schema.LookupPath(cue.ParsePath("#Risk.title"))
	if err := inCUE.Err(); err != nil {
		t.Fatalf("cannot look up #Risk.title: %v", err)
	}
	inOpenAPI := generatedDoc(t).Components.Schemas["Risk"].Value.Properties["title"].Value

	for _, tc := range notBlankCases {
		t.Run(tc.name, func(t *testing.T) {
			cueErr := inCUE.Unify(schema.Context().Encode(tc.value)).Validate(cue.Concrete(true))
			if rejected := cueErr != nil; rejected != tc.blank {
				t.Errorf("CUE: rejected %q = %t, want %t (%v)", tc.value, rejected, tc.blank, cueErr)
			}
			apiErr := inOpenAPI.VisitJSON(tc.value)
			if rejected := apiErr != nil; rejected != tc.blank {
				t.Errorf("OpenAPI: rejected %q = %t, want %t (%v)", tc.value, rejected, tc.blank, apiErr)
			}
		})
	}
}

// Every required string in an experimental schema must reject a blank value,
// so a new field cannot leave the rule out by accident.
func TestExperimentalRequiredStringsRejectBlankValues(t *testing.T) {
	checked := 0
	allowed := map[string]bool{}
	for name, ref := range generatedDoc(t).Components.Schemas {
		if ref.Value.Extensions["x-status"] != "experimental" {
			continue
		}
		// A definition that embeds another lists its own required fields in an
		// inline allOf entry.
		required := slices.Clone(ref.Value.Required)
		for _, part := range ref.Value.AllOf {
			if part.Ref == "" {
				required = append(required, part.Value.Required...)
			}
		}
		for prop, p := range ref.Value.Properties {
			// A $ref points to a definition with its own rule, such as an enum.
			if p.Ref != "" || !p.Value.Type.Is(openapi3.TypeString) || !slices.Contains(required, prop) {
				continue
			}
			field := name + "." + prop
			accepted := p.Value.VisitJSON(" ") == nil
			if _, ok := blankAllowed[field]; ok {
				allowed[field] = true
				if !accepted {
					t.Errorf("%s rejects a blank value; remove it from blankAllowed", field)
				}
				continue
			}
			checked++
			if accepted {
				t.Errorf("%s accepts a blank value; add & =~_#NotBlank, or list it in blankAllowed with the reason", field)
			}
		}
	}
	if checked == 0 {
		t.Error("found no required strings in experimental schemas")
	}
	for field := range blankAllowed {
		if !allowed[field] {
			t.Errorf("blankAllowed names %s, which is not a required string in an experimental schema", field)
		}
	}
	t.Logf("checked %d fields", checked)
}
