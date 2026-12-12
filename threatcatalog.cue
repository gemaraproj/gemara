// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")
package gemara

import "list"

@go(gemara)

// ThreatCatalog describes a set of topically-associated threats
#ThreatCatalog: {
	#Catalog
	metadata: type: "ThreatCatalog"

	// the artifact aliases declared in metadata.mapping-references, computed by #Catalog
	_declaredReferenceIDs: _

	// threats is a list of threats defined by this catalog
	threats?: [#Threat, ...#Threat] @go(Threats)

	// when threats are listed, groups is required, threat ids must be unique, each threat's group must be a declared group id, and each threat's capability and vector mappings must name artifact aliases declared in metadata.mapping-references
	if threats != _|_ {
		_uniqueThreatIds: {for i, t in threats {(t.id): "threats[\(i)]"}}
		groups: [#Group, ...#Group]
		let _validGroupIds = [for g in groups {g.id}]

		// Unify the valid ID list with a list.Contains constraint to require each entry's value exists
		for i, t in threats {
			_groupValidation: "\(i)": _validGroupIds & list.Contains(t.group)
		}

		// each capability and vector mapping must name an artifact alias declared in metadata.mapping-references
		for i, t in threats {
			for j, m in t.capabilities {
				_mappingAliasDeclared: "threats[\(i)].capabilities[\(j)].reference-id \(m."reference-id") is not declared in metadata.mapping-references": true & _declaredReferenceIDs[m."reference-id"]
			}
			if t.vectors != _|_ {
				for j, m in t.vectors {
					_mappingAliasDeclared: "threats[\(i)].vectors[\(j)].reference-id \(m."reference-id") is not declared in metadata.mapping-references": true & _declaredReferenceIDs[m."reference-id"]
				}
			}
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
