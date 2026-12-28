// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

const defsPrefix = "#/$defs/"

// Schema is the subset of Draft 2020-12 that `cue def --out jsonschema` emits.
// Decoding rejects any other keyword, so a cue upgrade that changes the output
// shape fails generation instead of passing through unexamined.
//
// Fields are declared in byte order of their JSON names so the encoded output
// keeps the sorted key order of a map[string]any encoding.
type Schema struct {
	// Bool is set when the schema is the boolean form: true accepts any
	// value, false accepts none. All other fields are then empty.
	Bool *bool `json:"-"`

	Defs                 map[string]*Schema `json:"$defs,omitempty"`
	Ref                  string             `json:"$ref,omitempty"`
	Dialect              string             `json:"$schema,omitempty"`
	AdditionalProperties *bool              `json:"additionalProperties,omitempty"`
	AllOf                []*Schema          `json:"allOf,omitempty"`
	AnyOf                []*Schema          `json:"anyOf,omitempty"`
	Const                json.RawMessage    `json:"const,omitempty"`
	Description          string             `json:"description,omitempty"`
	Enum                 []json.RawMessage  `json:"enum,omitempty"`
	Format               string             `json:"format,omitempty"`
	Items                *Schema            `json:"items,omitempty"`
	Maximum              *json.Number       `json:"maximum,omitempty"`
	MinItems             *int               `json:"minItems,omitempty"`
	MinLength            *int               `json:"minLength,omitempty"`
	Minimum              *json.Number       `json:"minimum,omitempty"`
	Not                  *Schema            `json:"not,omitempty"`
	Pattern              string             `json:"pattern,omitempty"`
	PrefixItems          []*Schema          `json:"prefixItems,omitempty"`
	Properties           map[string]*Schema `json:"properties,omitempty"`
	Required             []string           `json:"required,omitempty"`
	Type                 string             `json:"type,omitempty"`
}

// decodeSchema strictly decodes cue's JSON Schema output.
func decodeSchema(raw []byte) (*Schema, error) {
	var s Schema
	if err := s.UnmarshalJSON(raw); err != nil {
		return nil, err
	}
	return &s, nil
}

// UnmarshalJSON decodes either schema form and rejects unknown keywords at
// every level.
func (s *Schema) UnmarshalJSON(raw []byte) error {
	switch trimmed := string(bytes.TrimSpace(raw)); trimmed {
	case "true", "false":
		*s = Schema{Bool: boolPtr(trimmed == "true")}
		return nil
	}
	type plain Schema // plain has no methods, so decoding it doesn't recurse here
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	return dec.Decode((*plain)(s))
}

// MarshalJSON encodes the boolean form as a bare true or false.
func (s *Schema) MarshalJSON() ([]byte, error) {
	if s.Bool != nil {
		return json.Marshal(*s.Bool)
	}
	type plain Schema
	return json.Marshal((*plain)(s))
}

// RefName returns the $defs name a local $ref points at, or "" if there is none.
// It is safe on a nil receiver.
func (s *Schema) RefName() string {
	if s == nil {
		return ""
	}
	name, ok := strings.CutPrefix(s.Ref, defsPrefix)
	if !ok {
		return ""
	}
	return name
}

// isBareRef reports whether s is only a $ref with no other keywords.
// It is safe on a nil receiver.
func (s *Schema) isBareRef() bool {
	return s != nil && s.Ref != "" && reflect.DeepEqual(*s, Schema{Ref: s.Ref})
}

// children returns every direct subschema of s.
func (s *Schema) children() []*Schema {
	if s == nil {
		return nil
	}
	var out []*Schema
	for _, k := range sortedKeys(s.Defs) {
		out = append(out, s.Defs[k])
	}
	for _, k := range sortedKeys(s.Properties) {
		out = append(out, s.Properties[k])
	}
	if s.Items != nil {
		out = append(out, s.Items)
	}
	if s.Not != nil {
		out = append(out, s.Not)
	}
	out = append(out, s.PrefixItems...)
	out = append(out, s.AllOf...)
	out = append(out, s.AnyOf...)
	return out
}

// prop returns the named property schema, or nil. It is safe on a nil receiver,
// so lookups chain: s.prop("a").prop("b").
func (s *Schema) prop(name string) *Schema {
	if s == nil {
		return nil
	}
	return s.Properties[name]
}

// replaceChildren replaces every direct subschema c of s with fn(c).
func (s *Schema) replaceChildren(fn func(*Schema) *Schema) {
	if s == nil {
		return
	}
	for k, c := range s.Defs {
		s.Defs[k] = fn(c)
	}
	for k, c := range s.Properties {
		s.Properties[k] = fn(c)
	}
	if s.Items != nil {
		s.Items = fn(s.Items)
	}
	if s.Not != nil {
		s.Not = fn(s.Not)
	}
	for _, list := range [][]*Schema{s.PrefixItems, s.AllOf, s.AnyOf} {
		for i, c := range list {
			list[i] = fn(c)
		}
	}
}

// walk calls fn on s and every schema below it, parents first.
func (s *Schema) walk(fn func(*Schema)) {
	if s == nil {
		return
	}
	fn(s)
	for _, c := range s.children() {
		c.walk(fn)
	}
}

// clone returns a deep copy of s.
func (s *Schema) clone() *Schema {
	b, err := json.Marshal(s)
	if err != nil {
		panic(fmt.Sprintf("cloning schema: %v", err))
	}
	c, err := decodeSchema(b)
	if err != nil {
		panic(fmt.Sprintf("cloning schema: %v", err))
	}
	return c
}

// addRequired appends names to s.Required, skipping ones already present.
func (s *Schema) addRequired(names ...string) {
	for _, n := range names {
		if !contains(s.Required, n) {
			s.Required = append(s.Required, n)
		}
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func boolPtr(b bool) *bool { return &b }

func stringEnum(values []string) []json.RawMessage {
	out := make([]json.RawMessage, len(values))
	for i, v := range values {
		out[i], _ = json.Marshal(v)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
