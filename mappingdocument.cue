// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="experimental")
package gemara

import "list"

@go(gemara)

// MappingDocument captures the user's intent for how entries in a source artifact relate to entries in a target artifact
#MappingDocument: {
	// title describes the purpose of this mapping document at a glance
	title: string

	// metadata provides detailed data about this document
	metadata: #Metadata @go(Metadata)
	metadata: type: "MappingDocument"
	metadata: "mapping-references": [#MappingReference, ...#MappingReference]

	// source-reference identifies the artifact being mapped from; must match a mapping-reference id
	SR="source-reference": #TypedMapping @go(SourceReference)

	// target-reference identifies the artifact being mapped to; must match a mapping-reference id
	TR="target-reference": #TypedMapping @go(TargetReference)

	// mappings is one or more atomic relationships between entries in the referenced artifacts
	mappings: [#_MappingStrict, ...#_MappingStrict] @go(Mappings,type=[]Mapping)

	// mapping ids must be unique
	_uniqueMappingIds: {for i, m in mappings {(m.id): "mappings[\(i)]"}}

	if metadata."mapping-references" != _|_ {
		let _validRefIds = [for r in metadata."mapping-references" {r.id}]

		// Validate that source and target references match declared mapping-references in metadata,
		// and ensure that source-reference and target-reference name distinct artifacts.
		_sourceRefValidation: _validRefIds & list.Contains(SR."reference-id")
		_targetRefValidation: _validRefIds & list.Contains(TR."reference-id")
		_distinctReferences:  true & (SR."reference-id" != TR."reference-id")
	}

	if metadata."applicability-groups" != _|_ {
		let _validApplicabilityIds = [for ag in metadata."applicability-groups" {ag.id}]

		// When metadata."applicability-groups" is declared, validate that target applicability
		// entries match declared groups. Ensures semantic consistency without breaking OpenAPI projections.
		for i, m in mappings {
			if m.targets != _|_ {
				for j, t in m.targets {
					if t.applicability != _|_ {
						for k, a in t.applicability {
							_applicabilityValidation: "\(i)-\(j)-\(k)": _validApplicabilityIds & list.Contains(a)
						}
					}
				}
			}
		}
	}

	// remarks is prose regarding this mapping document
	remarks?: string
}

// TypedMapping extends ArtifactMapping with a required entry-type for all entries in this direction
#TypedMapping: {
	#ArtifactMapping

	// entry-type identifies the type of atomic unit entries in this direction
	"entry-type": #EntryType @go(EntryType)
}

// _MappingStrict layers the "targets required when not no-match" rule on top of #Mapping
#_MappingStrict: {
	@go(-)
} & #Mapping & {
	relationship: #RelationshipType
	if relationship != "no-match" {
		targets: [#MappingTarget, ...#MappingTarget]
	}
}

// MappingTarget identifies a target entry with optional per-target metadata
#MappingTarget: {
	// entry-id identifies the specific entry in the target artifact
	"entry-id": string @go(EntryId)

	// strength is the author's estimate of how completely the source satisfies this target; range 1-10
	strength?: int & >=1 & <=10 @go(Strength)

	"confidence-level"?: #ConfidenceLevel @go(ConfidenceLevel)

	// applicability constrains the contexts in which this target mapping holds; when metadata.applicability-groups is declared, each value must match a declared group id
	applicability?: [string, ...string] @go(Applicability)

	// rationale explains why this relationship exists for this target
	rationale?: string

	// remarks is general prose regarding this target mapping
	remarks?: string
}

// Mapping represents a relationship between a source entry and one or more target entries.
// A mapping MUST include targets unless its relationship is no-match.
#Mapping: {
	// id allows this mapping to be referenced by other elements
	id: string

	// source identifies the entry being mapped from by its entry-id
	source: string @go(Source)

	// targets identifies the entries being mapped to; absent when relationship is no-match
	targets?: [#MappingTarget, ...#MappingTarget] @go(Targets)

	// relationship describes the nature of the mapping between source and all targets
	relationship: #RelationshipType @go(Relationship)

	// remarks is general prose regarding this mapping
	remarks?: string
}

// RelationshipType enumerates the nature of the mapping between entries.
#RelationshipType:
	// source fulfills the target's objective
	"implements" |
	// target fulfills the source's objective (requirements-to-implementation direction)
	"implemented-by" |
	// source contributes to, but does not fully satisfy, the target
	"supports" |
	// target contributes to, but does not fully satisfy, the source
	"supported-by" |
	// source and target express the same intent
	"equivalent" |
	// source fully contains the target's scope and more
	"subsumes" |
	// target fully contains the source's scope and more
	"subsumed-by" |
	// source has no counterpart in the target artifact
	"no-match" |
	// source and target are related but the nature is unspecified
	"relates-to" @go(-)

// EntryType enumerates the atomic units within Gemara artifacts that can participate in mappings
#EntryType: "Guideline" | "Statement" | "Control" | "AssessmentRequirement" | "Capability" | "Threat" | "Risk" | "Vector" | "Principle" @go(-)
