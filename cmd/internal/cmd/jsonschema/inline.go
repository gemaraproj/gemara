// SPDX-License-Identifier: Apache-2.0

package jsonschema

// Draft 2020-12 evaluates additionalProperties without looking through $ref,
// so a closed schema that extends another by $ref rejects every inherited
// field. defIndex copies the base's properties and required fields into the
// extending schema, drops the $ref, and closes the result.

type defIndex struct {
	defs     map[string]*Schema
	resolved map[string]bool
}

func newDefIndex(defs map[string]*Schema) *defIndex {
	return &defIndex{defs: defs, resolved: make(map[string]bool)}
}

// inlineBases flattens every extension in defs: definitions that are a $ref
// plus refinements, nested schemas with $ref next to properties, and $ref
// entries inside allOf.
func (x *defIndex) inlineBases() {
	for _, name := range sortedKeys(x.defs) {
		x.resolve(name)
	}
	for _, name := range sortedKeys(x.defs) {
		x.inlineNested(x.defs[name])
	}
}

// resolve flattens definition name onto its base, once.
func (x *defIndex) resolve(name string) {
	if x.resolved[name] {
		return
	}
	x.resolved[name] = true

	if def := x.defs[name]; def != nil {
		if base := x.objectBase(def); base != nil {
			x.inherit(def, base)
		}
	}
}

// inlineNested flattens extensions found anywhere below s.
func (x *defIndex) inlineNested(s *Schema) {
	if len(s.Properties) > 0 {
		if base := x.objectBase(s); base != nil {
			x.inherit(s, base)
		}
	}

	if s.AllOf != nil {
		var kept []*Schema
		for _, item := range s.AllOf {
			if base := x.objectBase(item); base != nil {
				x.inherit(s, base)
				continue
			}
			kept = append(kept, item)
		}
		s.AllOf = kept
	}

	for _, c := range s.children() {
		x.inlineNested(c)
	}
}

// objectBase returns the definition s.$ref points at, flattened first, when
// that definition describes an object. Otherwise it returns nil.
func (x *defIndex) objectBase(s *Schema) *Schema {
	name := s.RefName()
	if name == "" {
		return nil
	}
	x.resolve(name)
	base := x.defs[name]
	if base == nil || !x.isObject(base, nil) {
		return nil
	}
	return base
}

// inherit copies base's properties and required fields into ext, drops
// ext's $ref and closes ext. A property both define is merged recursively
// when the base side is an object.
func (x *defIndex) inherit(ext, base *Schema) {
	if ext.Properties == nil {
		ext.Properties = make(map[string]*Schema)
	}
	for _, name := range sortedKeys(base.Properties) {
		baseProp := base.Properties[name]
		extProp, ok := ext.Properties[name]
		switch {
		case !ok:
			ext.Properties[name] = baseProp.clone()
		case baseProp.RefName() != "":
			if b := x.objectBase(baseProp); b != nil {
				x.inherit(extProp, b)
			}
		case x.isObject(baseProp, nil):
			x.inherit(extProp, baseProp)
		}
	}

	required := ext.Required
	ext.Required = nil
	ext.addRequired(required...)
	ext.addRequired(base.Required...)

	ext.Ref = ""
	ext.AdditionalProperties = boolPtr(false)
}

// isObject reports whether s is an object schema, directly or through
// $ref or allOf. seen guards against reference cycles.
func (x *defIndex) isObject(s *Schema, seen map[string]bool) bool {
	if s == nil {
		return false
	}
	if s.Type == "object" || len(s.Properties) > 0 {
		return true
	}
	if name := s.RefName(); name != "" {
		if seen == nil {
			seen = make(map[string]bool)
		}
		if seen[name] {
			return false
		}
		seen[name] = true
		if target := x.defs[name]; target != nil {
			return x.isObject(target, seen)
		}
	}
	for _, item := range s.AllOf {
		if x.isObject(item, seen) {
			return true
		}
	}
	return false
}
