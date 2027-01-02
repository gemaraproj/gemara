// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")
package gemara

import (
	"list"
	"strings"
)

@go(gemara)

// CapabilityCatalog describes a collection of system capabilities
#CapabilityCatalog: {
	#Catalog
	metadata: type: "CapabilityCatalog"

	// capabilities is a list of capabilities defined by this catalog
	capabilities?: [#Capability, ...#Capability] @go(Capabilities)

	// when capabilities are listed, groups is required, capability ids must be unique, and each capability's group must be a declared group id
	if capabilities != _|_ {
		_uniqueCapabilityIds: {for i, c in capabilities {(c.id): "capabilities[\(i)]"}}
		groups: [#Group, ...#Group]
		let _validGroupIds = [for g in groups {g.id}]

		// Report each capability whose group names no declared group; the
		// conflict message names the offending value first and lists the valid ids
		for i, c in capabilities if c.group != _|_ if !list.Contains(_validGroupIds, c.group) {
			_groupValidation: "\(i)": "\(c.group) is not a declared group, must be one of: \(strings.Join(_validGroupIds, ", "))" & c.group
		}
	}
}

// Capability describes a system capability such as a feature, component or object.
#Capability: {
	// id allows this entry to be referenced by other elements
	id: string

	// title describes this capability at a glance
	title: string

	// description provides a detailed overview of this capability
	description: string

	// group references by id a catalog group that this capability belongs to
	group: string @go(Group)
}
