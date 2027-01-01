// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")
package gemara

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
		_declaredGroupIds: {for g in groups {(g.id): true}}

		// Look up each entry's group in the declared group ids, so an unknown group is named in the error
		for i, c in capabilities {
			_groupValidation: "capabilities[\(i)].group names \(c.group), which is not a group id in this catalog": true & _declaredGroupIds[c.group]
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
