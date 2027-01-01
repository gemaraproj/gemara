// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")

package gemara

import "time"

@go(gemara)

// Datetime represents an ISO 8601 formatted datetime string
#Datetime: time.Format("2006-01-02T15:04:05Z07:00") @gemara(format="date-time") @go(Datetime,format="date-time")

// Group represents a classification or grouping that can be used in different contexts with semantic meaning derived from its usage
#Group: {
	// id allows this entry to be referenced by other elements
	id: string

	// title describes the purpose of this group at a glance
	title: string

	// description explains the significance and traits of entries to this group
	description: string
}

// Metadata represents common metadata fields shared across all layers
#Metadata: {
	// id allows this entry to be referenced by other elements
	id: string

	// type identifies the kind of Gemara artifact for unambiguous parsing
	type: #ArtifactType

	// gemara-version declares which version of the Gemara specification this artifact conforms to
	"gemara-version": =~"^v?(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)(?:-((?:0|[1-9][0-9]*|[0-9]*[a-zA-Z-][0-9a-zA-Z-]*)(?:\\.(?:0|[1-9][0-9]*|[0-9]*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\\+([0-9a-zA-Z-]+(?:\\.[0-9a-zA-Z-]+)*))?$" @go(GemaraVersion) @yaml("gemara-version")

	// version is the version identifier of this artifact
	version?: string

	// date is the publication or effective date of this artifact
	date?: #Datetime @go(Date)

	// description provides a high-level summary of the artifact's purpose and scope
	description: string

	// author is the person or group primarily responsible for this artifact
	author: #Actor

	// mapping-references is a list of external documents referenced within this artifact
	MR="mapping-references"?: [#MappingReference, ...#MappingReference] @go(MappingReferences) @yaml("mapping-references,omitempty")

	// applicability-groups declares the ids that applicability fields on entries in this artifact (such as assessment requirements, guidelines, and vectors) may name; #CatalogImport.applicability instead names ids from the imported catalog's metadata.applicability-groups.
	// Each entry is a #Group. These ids are separate from a catalog's groups and from #Dimensions.groups.
	AG="applicability-groups"?: [#Group, ...#Group] @go(ApplicabilityGroups) @yaml("applicability-groups,omitempty")

	// draft indicates whether this artifact is a pre-release version; open to modification
	draft?: bool

	// lexicon references a controlled vocabulary or glossary for this artifact via an #ArtifactMapping;
	// its reference-id is the id of an entry in this artifact's metadata.mapping-references, where an optional url may be set
	lexicon?: #ArtifactMapping @go(Lexicon,optional=nillable)

	// mapping-reference ids must be unique
	if MR != _|_ {
		_uniqueRefIds: {for i, r in MR {(r.id): "mapping-references[\(i)]"}}
	}

	// applicability group ids must be unique
	if AG != _|_ {
		_uniqueGroupsIds: {for i, c in AG {(c.id): "applicability-groups[\(i)]"}}
	}
}

// ArtifactType identifies the kind of Gemara artifact for unambiguous parsing
#ArtifactType: "CapabilityCatalog" | "ControlCatalog" | "GuidanceCatalog" | "ThreatCatalog" | "RiskCatalog" | "Policy" | "MappingDocument" | "Lexicon" | "EvaluationLog" | "EnforcementLog" | "VectorCatalog" | "PrincipleCatalog" | "AuditLog" @go(-)
