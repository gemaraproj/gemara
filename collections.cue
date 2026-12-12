// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")
package gemara

@go(gemara)

// Catalog describes a set of topically-associated entries
#Catalog: {
	// title describes the purpose of this catalog at a glance
	title: string

	// metadata provides detailed data about this catalog
	metadata: #Metadata @go(Metadata)

	// groups contains a list of groups that can be referenced by entries in this catalog
	groups?: [#Group, ...#Group]

	// extends references catalogs that this catalog builds upon
	extends?: [...#ArtifactMapping] @go(Extends)

	imports?: [#MultiEntryMapping, ...#MultiEntryMapping]

	// group ids must be unique
	if groups != _|_ {
		_uniqueGroupIds: {for i, g in groups {(g.id): "groups[\(i)]"}}
	}

	// when extends is set, metadata.mapping-references is required
	if extends != _|_ {
		metadata: "mapping-references": [#MappingReference, ...#MappingReference]
	}

	// when imports are listed, metadata.mapping-references is required
	if imports != _|_ {
		metadata: "mapping-references": [#MappingReference, ...#MappingReference]
	}

	// A mapping's outer reference-id is an artifact alias, so it must name a
	// mapping reference declared in this catalog's metadata. MultiEntryMapping
	// entries[].reference-id identifies an entry in the referenced artifact, not
	// an alias, and is not checked. Catalog types add the same check for the
	// mapping fields on their own entries.
	//
	// As in EvaluationLog, the ids are read by iterating metadata's fields, so
	// one invalid mapping reference does not make every alias look undeclared,
	// and each check is an assignment, so an incomplete alias waits instead of
	// hiding other errors.

	// the artifact aliases declared in metadata.mapping-references
	_declaredReferenceIDs: {for k, refs in metadata if k == "mapping-references" for r in refs {(r.id): true}}

	// each extends entry must name an artifact alias declared in metadata.mapping-references
	if extends != _|_ {
		for i, e in extends {
			_mappingAliasDeclared: "extends[\(i)].reference-id \(e."reference-id") is not declared in metadata.mapping-references": true & _declaredReferenceIDs[e."reference-id"]
		}
	}

	// each import must name an artifact alias declared in metadata.mapping-references; its entries are entry ids, not aliases
	if imports != _|_ {
		for i, m in imports {
			_mappingAliasDeclared: "imports[\(i)].reference-id \(m."reference-id") is not declared in metadata.mapping-references": true & _declaredReferenceIDs[m."reference-id"]
		}
	}
}

// Log describes a set of recorded entries from a measurement activity
#Log: {
	// metadata provides detailed data about this log
	metadata: #Metadata @go(Metadata)

	// target identifies the resource being evaluated
	target: #Resource @go(Target)
}

// Lifecycle represents the lifecycle state of a guideline, control, or assessment requirement
#Lifecycle: *"Active" | "Draft" | "Deprecated" | "Retired" @go(-)

// ConfidenceLevel indicates the evaluator's confidence level in an assessment result.
#ConfidenceLevel: "Undetermined" | "Low" | "Medium" | "High" @go(-)
