// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="experimental")
package gemara

import "list"

@go(gemara)

// A VectorCatalog is a structured collection of documented vectors,
// serving as a centralized reference for known attack methods and exploitation pathways that may be relevant to a particular domain, framework, or security model.
#VectorCatalog: {
	#Catalog
	metadata: type: "VectorCatalog"

	// vectors is a list of attack vectors documented in this catalog
	vectors?: [#Vector, ...#Vector] @go(Vectors)

	// when vectors are listed, groups is required, vector ids must be unique, each vector's group must be a declared group id, and each vector's applicability must name declared applicability groups
	if vectors != _|_ {
		_uniqueVectorIds: {for i, v in vectors {(v.id): "vectors[\(i)]"}}
		groups: [#Group, ...#Group]
		let _validGroupIds = [for g in groups {g.id}]

		// Unify the valid ID list with a list.Contains constraint to require each entry's value exists
		for i, v in vectors {
			_groupValidation: "\(i)": _validGroupIds & list.Contains(v.group)
		}
		let _validApplicabilityIds = [if metadata."applicability-groups" != _|_ for ag in metadata."applicability-groups" {ag.id}]
		for i, v in vectors if v.applicability != _|_ {
			for j, a in v.applicability {
				_applicabilityValidation: "\(i)-\(j)": _validApplicabilityIds & list.Contains(a)
			}
		}
	}
}

// A Vector represents a method, pathway, or technique through which a threat may be realized or an attack may be carried out.
#Vector: {
	// id allows this vector to be referenced by other elements.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// title describes the vector.
	// It must contain at least one character that is not whitespace.
	title: string & =~_#NotBlank

	// description explains how the attack vector works.
	// It must contain at least one character that is not whitespace.
	description: string & =~_#NotBlank

	// group references by id a catalog group that this vector belongs to.
	// It must contain at least one character that is not whitespace.
	group: string & =~_#NotBlank @go(Group)

	// applicability specifies the contexts in which this vector can manifest
	applicability?: [string, ...string] @go(Applicability)
}
