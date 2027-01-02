// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="experimental")
package gemara

import "list"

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
		let _validGroupIds = [for g in groups {g.id}]

		// Unify the valid ID list with a list.Contains constraint to require each entry's value exists
		for i, p in principles {
			_groupValidation: "\(i)": _validGroupIds & list.Contains(p.group)
		}
	}
}

// Principle represents a foundational value or tenet that guides governance, design, and operational decisions
#Principle: {
	// id allows this entry to be referenced by other elements.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// title describes the principle at a glance.
	// It must contain at least one character that is not whitespace.
	title: string & =~_#NotBlank

	// description explains the principle and its expected outcomes.
	// It must contain at least one character that is not whitespace.
	description: string & =~_#NotBlank

	// group references by id a catalog group that this principle belongs to.
	// It must contain at least one character that is not whitespace.
	group: string & =~_#NotBlank @go(Group)

	// rationale provides the context for this principle
	rationale?: string
}
