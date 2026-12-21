// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")
package gemara

import "list"

@go(gemara)

// ControlCatalog describes a set of related controls and relevant metadata
#ControlCatalog: {
	#Catalog
	metadata: type: "ControlCatalog"

	// controls is a list of unique controls defined by this catalog
	controls?: [#Control, ...#Control] @go(Controls)

	// when controls are listed, groups and metadata.applicability-groups are required, control ids must be unique, each control's group must be a declared group id, each assessment requirement's applicability must name declared applicability groups, and when metadata.mapping-references is set, each replaced-by, guideline, or threat reference-id must be declared in it
	if controls != _|_ {
		_uniqueControlIds: {for i, c in controls {(c.id): "controls[\(i)]"}}
		groups: [#Group, ...#Group]
		metadata: "applicability-groups": [#Group, ...#Group]
		let _validGroupIds = [for g in groups {g.id}]
		let _validApplicabilityIds = [for ag in metadata."applicability-groups" {ag.id}]

		// Unify the valid ID list with a list.Contains constraint to require each entry's value exists
		for i, c in controls {
			_groupValidation: "\(i)": _validGroupIds & list.Contains(c.group)
			for j, ar in c."assessment-requirements" {
				for k, a in ar.applicability {
					_applicabilityValidation: "\(i)-\(j)-\(k)": _validApplicabilityIds & list.Contains(a)
				}
			}
		}

		if metadata."mapping-references" != _|_ {
			let _validRefIds = [for k, v in metadata if k == "mapping-references" for r in v if r.id != _|_ {r.id}]
			for i, c in controls {
				if c."replaced-by" != _|_ {
					_controlReplacedByRefValidation: "\(i)": _validRefIds & list.Contains(c."replaced-by"."reference-id")
				}
				for j, ar in c."assessment-requirements" {
					if ar."replaced-by" != _|_ {
						_arReplacedByRefValidation: "\(i)-\(j)": _validRefIds & list.Contains(ar."replaced-by"."reference-id")
					}
				}
				if c.guidelines != _|_ {
					for j, g in c.guidelines {
						_guidelineRefValidation: "\(i)-\(j)": _validRefIds & list.Contains(g."reference-id")
					}
				}
				if c.threats != _|_ {
					for j, th in c.threats {
						_threatRefValidation: "\(i)-\(j)": _validRefIds & list.Contains(th."reference-id")
					}
				}
			}
		}
	}
}

// Control describes a safeguard or countermeasure with a clear objective and assessment requirements
#Control: {
	// id allows this entry to be referenced by other elements
	id: string

	// title describes the purpose of this control at a glance
	title: string

	// objective is a unified statement of intent, which may encompass multiple situationally applicable requirements
	objective: string

	// group references by id a catalog group that this control belongs to
	group: string @go(Group)

	// assessment-requirements is a list of requirements that must be verified to confirm the control objective has been met
	"assessment-requirements": [#AssessmentRequirement, ...#AssessmentRequirement] @go(AssessmentRequirements)

	// guidelines documents relationships between this control and Layer 1 guideline artifacts
	guidelines?: [#MultiEntryMapping, ...#MultiEntryMapping] @go(Guidelines)

	// threats documents relationships between this control and Layer 2 threat artifacts
	threats?: [#MultiEntryMapping, ...#MultiEntryMapping] @go(Threats)

	// state is the lifecycle state of this control
	state: #Lifecycle @gemara(default="Active") @go(State) @yaml("state,omitempty")

	// replaced-by references the control that supersedes this one when deprecated or retired
	"replaced-by"?: #EntryMapping @go(ReplacedBy,optional=nillable) @yaml("replaced-by,omitempty")

	// remarks is prose recording context or reasoning for content maintainers; it is not intended to be presented to consumers
	remarks?: string
}

// AssessmentRequirement describes a tightly scoped, verifiable condition that must be satisfied and confirmed by an evaluator
#AssessmentRequirement: {
	// id allows this entry to be referenced by other elements
	id: string

	// text is the body of the requirement, typically written as a MUST condition
	text: string

	// applicability is a list of strings describing the situations where this text functions as a requirement for its parent control
	applicability: [string, ...string]

	// recommendation provides readers with non-binding suggestions to aid in evaluation or enforcement of the requirement
	recommendation?: string

	// state is the lifecycle state of this assessment requirement
	state: #Lifecycle @gemara(default="Active") @go(State) @yaml("state,omitempty")

	// replaced-by references the assessment requirement that supersedes this one when deprecated or retired
	"replaced-by"?: #EntryMapping @go(ReplacedBy,optional=nillable) @yaml("replaced-by,omitempty")

	// remarks is prose recording context or reasoning for content maintainers; it is not intended to be presented to consumers
	remarks?: string

	// retired assessment requirements must not have a recommendation
	if state == "Retired" {
		recommendation?: _|_
	}
}
