// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")
package gemara

import (
	"list"
	"strings"
)

@go(gemara)

// ThreatCatalog describes a set of topically-associated threats
#ThreatCatalog: {
	#Catalog
	metadata: type: "ThreatCatalog"

	// threats is a list of threats defined by this catalog
	threats?: [#Threat, ...#Threat] @go(Threats)

	// when threats are listed, groups is required, threat ids must be unique, and each threat's group must be a declared group id
	if threats != _|_ {
		_uniqueThreatIds: {for i, t in threats {(t.id): "threats[\(i)]"}}
		groups: [#Group, ...#Group]
		let _validGroupIds = [for g in groups {g.id}]

		// Report each threat whose group names no declared group; the
		// conflict message names the offending value first and lists the valid ids
		for i, t in threats if t.group != _|_ if !list.Contains(_validGroupIds, t.group) {
			_groupValidation: "\(i)": "\(t.group) is not a declared group, must be one of: \(strings.Join(_validGroupIds, ", "))" & t.group
		}
	}
}

// Threat describes a specifically-scoped opportunity for a negative impact to the organization
#Threat: {
	// id allows this entry to be referenced by other elements
	id: string

	// title describes this threat at a glance
	title: string

	// description provides a detailed explanation of an opportunity for negative impact
	description: string

	// group references by id a catalog group that this threat belongs to
	group: string @go(Group)

	// capabilities documents the relationship between this threat and a system capability
	capabilities: [#MultiEntryMapping, ...#MultiEntryMapping]

	// vectors documents the relationship between this threat and one or more vectors
	vectors?: [#MultiEntryMapping, ...#MultiEntryMapping] @go(Vectors)

	// actors describes the relevant internal or external threat actors
	actors?: [#Actor, ...#Actor]
}
