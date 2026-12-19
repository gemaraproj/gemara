// SPDX-License-Identifier: Apache-2.0

package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
)

// TestRequiredFieldsCannotBeOmitted fails when a document could leave out a
// field the schema declares as required and still validate.
//
// CUE reports a missing `field: T` only because T is not concrete. When the
// schema's own value is already complete, such as a literal or a struct whose
// fields are all optional, it stands in for the field the document left out and
// nothing is reported. Such a field needs the required marker, `field!: T`. The
// OpenAPI projection lists both spellings under `required`, so without this
// check the two contracts can disagree unnoticed.
func TestRequiredFieldsCannotBeOmitted(t *testing.T) {
	defs, err := schemaValue.Fields(cue.Definitions(true))
	if err != nil {
		t.Fatalf("list definitions: %v", err)
	}
	checked := 0
	for defs.Next() {
		if !defs.Selector().IsDefinition() || defs.Value().IncompleteKind() != cue.StructKind {
			continue
		}
		checked++
		for _, path := range omittableFields(t, defs.Value(), defs.Selector().String()) {
			t.Errorf("%s is declared as required, but a document that omits it validates; "+
				"mark it required (field!: T), or optional (field?: T) if it may be left out", path)
		}
	}
	if checked == 0 {
		t.Fatal("no struct definitions found; the check did not run")
	}
}

// omittableFields returns the path of every regular field under v whose schema
// value is complete without any data. A field with a @gemara(default=...)
// attribute is documented as optional on the wire, so it is skipped. A struct
// that does need data is searched too, because an artifact narrows
// metadata.type from outside #Metadata.
func omittableFields(t *testing.T, v cue.Value, path string) []string {
	t.Helper()
	fields, err := v.Fields(cue.Optional(true))
	if err != nil {
		t.Fatalf("list fields of %s: %v", path, err)
	}
	var out []string
	for fields.Next() {
		sel, field := fields.Selector(), fields.Value()
		if sel.ConstraintType()&(cue.OptionalConstraint|cue.RequiredConstraint) != 0 {
			continue
		}
		attr := field.Attribute("gemara")
		if _, hasDefault, err := attr.Lookup(0, "default"); err == nil && hasDefault {
			continue
		}
		fieldPath := path + "." + sel.String()
		if field.Validate(cue.Concrete(true)) == nil {
			out = append(out, fieldPath)
		} else if field.IncompleteKind() == cue.StructKind {
			out = append(out, omittableFields(t, field, fieldPath)...)
		}
	}
	return out
}
