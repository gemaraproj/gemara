// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="experimental")
package gemara

@go(gemara)

// PrincipleCatalog describes a set of related principles and relevant metadata
#PrincipleCatalog: {
	#Catalog
	metadata: type: "PrincipleCatalog"

	// principles is a list of unique principles defined by this catalog
	principles?: [#Principle, ...#Principle] @go(Principles)

	// when principles are listed, groups is required, principle ids must be unique, and each principle's group must be a declared group id
	if principles != _|_ {
		_uniquePrinciplesIds: {for i, p in principles {(p.id): "principles[\(i)]"}}
		groups: [#Group, ...#Group]
		_declaredGroupIds: {for g in groups {(g.id): true}}

		// Look up each entry's group in the declared group ids, so an unknown group is named in the error
		for i, p in principles {
			_groupValidation: "principles[\(i)].group names \(p.group), which is not a group id in this catalog": true & _declaredGroupIds[p.group]
		}
	}
}

// Principle represents a foundational value or tenet that guides governance, design, and operational decisions
#Principle: {
	// id allows this entry to be referenced by other elements
	id: string

	// title describes the principle at a glance
	title: string

	// description explains the principle and its expected outcomes
	description: string

	// group references by id a catalog group that this principle belongs to
	group: string @go(Group)

	// rationale provides the context for this principle
	rationale?: string
}
