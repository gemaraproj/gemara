// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="experimental")
package gemara

import (
	"list"
	"strings"
)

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

		// Report each principle whose group names no declared group; the
		// conflict message names the offending value first and lists the valid ids
		for i, p in principles if p.group != _|_ if !list.Contains(_validGroupIds, p.group) {
			_groupValidation: "\(i)": "\(p.group) is not a declared group, must be one of: \(strings.Join(_validGroupIds, ", "))" & p.group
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
