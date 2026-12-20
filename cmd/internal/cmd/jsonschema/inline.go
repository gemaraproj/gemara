// SPDX-License-Identifier: Apache-2.0

package jsonschema

import "reflect"

// Draft 2020-12 evaluates additionalProperties without looking through $ref,
// so a closed schema that extends another by $ref rejects every inherited
// field. defIndex copies the base's properties and required fields into the
// extending schema, drops the $ref, and closes the result.

type defIndex struct {
	defs     map[string]*Schema
	resolved map[string]bool
}

func newDefIndex(defs map[string]*Schema) *defIndex {
	return &defIndex{
		defs:     defs,
		resolved: make(map[string]bool),
	}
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
		x.inlineAllOf(def)
	}
}

// inlineNested flattens extensions found anywhere below s.
func (x *defIndex) inlineNested(s *Schema) {
	if len(s.Properties) > 0 {
		if base := x.objectBase(s); base != nil {
			x.inherit(s, base)
		}
	}

	x.inlineAllOf(s)

	for _, c := range s.children() {
		x.inlineNested(c)
	}
}

// inlineAllOf flattens object $ref entries in s.AllOf, including any $refs
// transitively inherited from base.AllOf.
func (x *defIndex) inlineAllOf(s *Schema) {
	if len(s.AllOf) == 0 {
		return
	}
	queue := append([]*Schema(nil), x.dropSupersededArrayBranches(s.AllOf)...)
	s.AllOf = nil
	var kept []*Schema
	inherited := make(map[string]bool)
	for i := 0; i < len(queue); i++ {
		item := queue[i]
		if base := x.objectBase(item); base != nil {
			refName := item.RefName()
			if !inherited[refName] {
				inherited[refName] = true
				before := len(s.AllOf)
				x.inherit(s, base)
				if len(s.AllOf) > before {
					queue = append(queue, s.AllOf[before:]...)
					s.AllOf = s.AllOf[:before]
				}
			}
			continue
		}
		kept = append(kept, item)
	}
	s.AllOf = kept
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
// when the base side is an object, and conjoined with allOf otherwise so
// non-object constraints from both definitions are preserved.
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
				if ep := x.objectBase(extProp); ep != nil && ep != b && ep != extProp {
					x.inherit(extProp, ep)
				}
				x.inherit(extProp, b)
			} else {
				ext.Properties[name] = mergeNonObjectProperty(extProp, baseProp)
			}
		case x.isObject(baseProp, nil):
			x.inherit(extProp, baseProp)
		default:
			ext.Properties[name] = mergeNonObjectProperty(extProp, baseProp)
		}
	}

	required := ext.Required
	ext.Required = nil
	ext.addRequired(required...)
	ext.addRequired(base.Required...)

	for _, branch := range base.AllOf {
		ext.AllOf = append(ext.AllOf, branch.clone())
	}

	if ext.Type == "" {
		ext.Type = "object"
	}
	ext.Ref = ""
	ext.AdditionalProperties = boolPtr(false)
}

func sameSchemaBody(a, b *Schema) bool {
	if a == nil || b == nil {
		return a == b
	}
	ac := *a
	bc := *b
	ac.Description = ""
	bc.Description = ""
	return reflect.DeepEqual(ac, bc)
}

func mergeNonObjectProperty(extProp, baseProp *Schema) *Schema {
	if sameSchemaBody(extProp, baseProp) {
		return extProp
	}
	baseCopy := baseProp.clone()
	if extProp.AllOf != nil && reflect.DeepEqual(*extProp, Schema{Description: extProp.Description, AllOf: extProp.AllOf}) {
		for _, existing := range extProp.AllOf {
			if sameSchemaBody(existing, baseCopy) {
				return extProp
			}
		}
		extProp.AllOf = append(extProp.AllOf, baseCopy)
		return extProp
	}
	return &Schema{AllOf: []*Schema{extProp, baseCopy}}
}

// dropSupersededArrayBranches removes an array branch whose item $ref and
// array-level constraints are subsumed by another array branch in the same allOf
// (for example, Catalog.groups `#Group` superseded by RiskCatalog.groups `#RiskCategory`).
func (x *defIndex) dropSupersededArrayBranches(branches []*Schema) []*Schema {
	drop := make([]bool, len(branches))
	for i, sub := range branches {
		for j, base := range branches {
			if i == j || drop[j] {
				continue
			}
			if x.arrayBranchSubsumes(sub, base) && !x.arrayBranchSubsumes(base, sub) {
				drop[j] = true
			}
		}
	}
	var out []*Schema
	hasDrop := false
	for _, d := range drop {
		if d {
			hasDrop = true
			break
		}
	}
	if !hasDrop {
		return branches
	}
	for i, b := range branches {
		if !drop[i] {
			out = append(out, b)
		}
	}
	return out
}

func (x *defIndex) arrayBranchSubsumes(sub, base *Schema) bool {
	if sub == nil || base == nil || sub.Type != "array" || base.Type != "array" {
		return false
	}
	if len(base.AllOf) > 0 || len(base.AnyOf) > 0 || base.Not != nil || len(base.Enum) > 0 || len(base.Const) > 0 {
		return false
	}
	if len(sub.AllOf) > 0 || len(sub.AnyOf) > 0 || sub.Not != nil || len(sub.Enum) > 0 || len(sub.Const) > 0 {
		return false
	}
	if base.MinItems != nil && (sub.MinItems == nil || *sub.MinItems < *base.MinItems) {
		return false
	}
	if !x.subsumesItemSchema(sub.Items, base.Items) {
		return false
	}
	for k, basePrefix := range base.PrefixItems {
		subAtK := sub.Items
		if k < len(sub.PrefixItems) {
			subAtK = sub.PrefixItems[k]
		}
		if !x.subsumesItemSchema(subAtK, basePrefix) {
			return false
		}
	}
	for k := len(base.PrefixItems); k < len(sub.PrefixItems); k++ {
		if !x.subsumesItemSchema(sub.PrefixItems[k], base.Items) {
			return false
		}
	}
	return true
}

func (x *defIndex) subsumesItemSchema(sub, base *Schema) bool {
	if sub == nil || base == nil {
		return false
	}
	if reflect.DeepEqual(sub, base) {
		return true
	}
	if !base.isBareRef() {
		return false
	}
	subName := sub.RefName()
	baseName := base.RefName()
	if subName == "" || baseName == "" {
		return false
	}
	if subName == baseName {
		return true
	}
	x.resolve(subName)
	x.resolve(baseName)
	subDef := x.defs[subName]
	baseDef := x.defs[baseName]
	if subDef == nil || baseDef == nil {
		return false
	}
	return x.isSupersetObject(subDef, baseDef)
}

func (x *defIndex) isSupersetObject(sub, base *Schema) bool {
	if !x.isObject(sub, nil) || !x.isObject(base, nil) || len(base.Properties) == 0 {
		return false
	}
	if len(base.AllOf) > 0 || len(base.AnyOf) > 0 || base.Not != nil ||
		len(base.Enum) > 0 || len(base.Const) > 0 ||
		base.Maximum != nil || base.Minimum != nil || base.MinLength != nil ||
		base.Pattern != "" || base.Format != "" {
		return false
	}
	if base.AdditionalProperties != nil && !*base.AdditionalProperties {
		if sub.AdditionalProperties == nil || *sub.AdditionalProperties {
			return false
		}
	}
	for _, req := range base.Required {
		if !contains(sub.Required, req) {
			return false
		}
	}
	for name, baseProp := range base.Properties {
		subProp := sub.Properties[name]
		if subProp == nil || !reflect.DeepEqual(subProp, baseProp) {
			return false
		}
	}
	return true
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
