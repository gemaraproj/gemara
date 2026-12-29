// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")
package gemara

import "list"

@go(gemara)

// _blank lists the characters JavaScript's \s matches. CUE's \S comes from RE2 and
// treats a no-break space as visible, so spelling the set out keeps CUE and OpenAPI
// validators in agreement.
let _blank = "\\t\\n\\v\\f\\r \u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

// _#NotBlank matches a string with at least one character that is not whitespace.
// Required strings in every schema file share it as =~_#NotBlank. It is a hidden
// definition because a let is visible in this file only.
_#NotBlank: "[^\(_blank)]"

// Entity represents a human, group, or tool
#Entity: {
	// id uniquely identifies the entity and allows this entry to be referenced by other elements.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// name is the name of the entity.
	// It must contain at least one character that is not whitespace.
	name: string & =~_#NotBlank

	// type specifies the type of entity interacting in the workflow
	type: #EntityType

	// version is the version of the entity (for tools; if applicable)
	version?: string

	// description provides additional context about the entity
	description?: string

	// uri is a general URI for the entity information. Any URI scheme is accepted
	// (e.g. https, file, oci, s3, arn) so entities hosted outside http(s) can be
	// referenced. It is the named #URL type rather than a second copy of the same
	// pattern, so the two cannot drift apart.
	uri?: #URL @go(Uri,type=string)
}

// Actor represents an entity (human, group, or tool) that performs actions in evaluations or participates as a stakeholder
#Actor: {
	#Entity

	// contact is contact information for the actor
	contact?: #Contact @go(Contact)
}

// Resource represents an entity that exists in the system and can be evaluated
#Resource: {
	#Entity

	// environment describes where the resource exists (e.g., production, staging, development, specific region)
	environment?: string @go(Environment)

	// owner is the contact information for the person or group responsible for managing or owning this resource
	owner?: #Contact @go(Owner)
}

// EntityType specifies what entity is interacting in the workflow
#EntityType: "Human" | "Group" | "Software" | "Software Assisted" @go(-)

// Contact is the contact information for a person or group
#Contact: {
	// name is the preferred descriptor for the contact entity
	name: string

	// affiliation is the organization with which the contact entity is associated, such as a team, school, or employer
	affiliation?: string @go(Affiliation,type=*string)

	// email is the preferred email address to reach the contact
	email?: #Email @go(Email,type=*Email)

	// social is a social media handle or other profile for the contact, such as GitHub
	social?: string @go(Social,type=*string)
}

// Email represents a validated email address pattern
#Email: =~"^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}$"

// RACI defines the roles responsible for managing an artifact
#RACI: {
	// responsible identifies the roles executing work to manage or mitigate the artifact
	responsible: [string, ...string]

	// accountable identifies the roles ultimately accountable for the outcome
	accountable: [string, ...string]

	// consulted identifies roles whose input is required when assessing or responding to the artifact
	consulted?: [string, ...string]

	// informed identifies roles that should be notified about changes to the artifact status
	informed?: [string, ...string]
}

// Role defines a governance, operational, or interest role that can be bound to parties
#Role: {
	// id uniquely identifies this role
	id: string

	// title is the human-readable name of the role
	title: string

	// description describes the responsibilities or nature of this role
	description?: string @go(Description)
}

// RoleAssignment binds one or more parties to a specific role
#RoleAssignment: {
	// role-id identifies the role being assigned
	"role-id": string @go(RoleID) @yaml("role-id")

	// party-ids lists the parties assigned to this role
	"party-ids": [string, ...string] @go(PartyIDs) @yaml("party-ids")
}

// Stakeholders defines the reusable parties, roles, and optional standing assignments
#Stakeholders: {
	// parties lists the entities taking part by holding a stake
	parties: [#Actor, ...#Actor] @go(Parties)

	// roles lists the roles defined for this context
	roles: [#Role, ...#Role] @go(Roles)

	// assignments optionally declares standing party-to-role bindings
	assignments?: [#RoleAssignment, ...#RoleAssignment] @go(Assignments)

	// party ids must be unique
	if parties != _|_ {
		_uniquePartyIds: {for i, p in parties {(p.id): "parties[\(i)]"}}
	}

	// role ids must be unique
	if roles != _|_ {
		_uniqueRoleIds: {for i, r in roles {(r.id): "roles[\(i)]"}}
	}

	// every role and party referenced in an assignment must be declared in stakeholders.roles and stakeholders.parties
	if assignments != _|_ && roles != _|_ && parties != _|_ {
		let _validRoleIds = [for r in roles {r.id}]
		let _validPartyIds = [for p in parties {p.id}]

		for i, a in assignments {
			_roleValidation: "\(i)": _validRoleIds & list.Contains(a."role-id")
			for j, pId in a."party-ids" {
				_partyValidation: "\(i)_\(j)": _validPartyIds & list.Contains(pId)
			}
		}
	}
}
