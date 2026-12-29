// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="experimental")
package gemara

import "list"

@go(gemara)

// AuditLog records results from an audit performed against a target resource
#AuditLog: {
	#Log
	metadata: type: "AuditLog"

	// owner defines the RACI roles responsible for managing the audit
	owner?: #RACI @go(Owner)

	// stakeholders defines the parties, roles, and assignments for this audit
	stakeholders?: #Stakeholders @go(Stakeholders,optional=nillable)

	// summary provides the high-level conclusion.
	// It must contain at least one character that is not whitespace.
	summary: string & =~_#NotBlank

	// criteria defines the acceptable state for the audited resource
	criteria: [#ArtifactMapping, ...#ArtifactMapping]

	// results records audit results against the criteria
	results: [#AuditResult, ...#AuditResult] @go(Results,type=[]*AuditResult)

	// result ids must be unique, and each result's criteria-reference must name one of the declared criteria
	if results != _|_ {
		_uniqueResultIds: {for i, r in results {(r.id): "results[\(i)]"}}
		let _validCriteriaIds = [for c in criteria {c."reference-id"}]

		// Unify the valid ID list with a list.Contains constraint to require each result scores against declared criteria
		for i, r in results {
			_criteriaValidation: "\(i)": _validCriteriaIds & list.Contains(r."criteria-reference"."reference-id")
		}
	}

	// Within one evidence list an id appears once: listing an item twice in the
	// same place says nothing. Every rule here skips an item with no id, which
	// the schema already reports where the id is missing.
	for i, r in results
	if r.evidence != _|_ {
		let positions = {
			for k, item in r.evidence
			if item.id != _|_ {
				(item.id): "\(k)": k
			}
		}
		for id, ks in positions
		if len(ks) > 1 {
			_evidenceIDRepeatedInList: "\(i)": (id): error("evidence id \(id) appears more than once in one evidence list")
		}
	}

	// Items are grouped by id, keyed by where each sits in the log, and each
	// occurrence is compared with the first occurrence of its id, so a log where
	// many results cite one item validates in linear time.

	// Across the log an evidence id names exactly one evidence item. The same
	// item may appear under its id in another result's evidence, which is how
	// one artifact supports several results; two different items may not share
	// an id.
	for id, occurrences in {
		for i, r in results
		if r.evidence != _|_
		for k, item in r.evidence
		if item.id != _|_ {
			(item.id): "results.\(i).evidence.\(k)": item
		}
	} {
		if len(occurrences) > 1 {
			let at = [for o, _ in occurrences {o}]
			let items = [for o in occurrences {o}]
			for n, item in items
			if n > 0 {
				_evidenceIDReuse: "evidence id \(id) names two different evidence items in this log: \(at[n]) differs from \(at[0])": true & (item == items[0])
			}
		}
	}

	// The source check below and the reuse check above are assignments rather
	// than conditions. An assignment involving an incomplete item stays
	// incomplete and waits, while a condition fails on it and hides every other
	// error in the log.
	//
	// The declared ids are field names, so a mapping reference with no id leaves
	// them incomplete and the source checks wait until the id is supplied; the
	// missing id is reported where it is missing. They are read by iterating
	// metadata's fields, because selecting mapping-references directly fails as
	// a whole when any one entry is invalid, and every sourced item would then be
	// reported as undeclared.

	// The mapping-reference ids declared in this log's metadata, which an
	// evidence source's reference-id must name.
	_declaredReferenceIDs: {for k, refs in metadata if k == "mapping-references" for r in refs {(r.id): true}}

	// An evidence source names where the evidence came from, so its reference-id
	// must be a mapping reference declared in this log's metadata.
	for r in results
	if r.evidence != _|_
	for item in r.evidence
	if item.id != _|_
	if item.source != _|_ {
		_evidenceSourceDeclared: "evidence \(item.id) names a source that is not declared in metadata.mapping-references": true & _declaredReferenceIDs[item.source."reference-id"]
	}

	// when an owner is declared, stakeholders must be defined and every role named in owner must be declared in stakeholders.roles
	if owner != _|_ {
		stakeholders: #Stakeholders
		let _validRoleIds = [for r in stakeholders.roles {r.id}]

		for j, roleId in owner.responsible {
			_auditOwnerValidationResp: "\(j)": _validRoleIds & list.Contains(roleId)
		}
		for j, roleId in owner.accountable {
			_auditOwnerValidationAcct: "\(j)": _validRoleIds & list.Contains(roleId)
		}
		if owner.consulted != _|_ {
			for j, roleId in owner.consulted {
				_auditOwnerValidationCons: "\(j)": _validRoleIds & list.Contains(roleId)
			}
		}
		if owner.informed != _|_ {
			for j, roleId in owner.informed {
				_auditOwnerValidationInfo: "\(j)": _validRoleIds & list.Contains(roleId)
			}
		}
	}
}

// ResultType classifies the nature of an audit result
#ResultType: "Gap" | "Finding" | "Observation" | "Strength" @go(-)

// AuditResult records a single result with supporting evidence and recommendations.
#AuditResult: {
	// id uniquely identifies this result.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// title describes this result at a glance.
	// It must contain at least one character that is not whitespace.
	title: string & =~_#NotBlank

	// type classifies the nature of this result
	type: #ResultType

	// description explains the result in detail.
	// It must contain at least one character that is not whitespace.
	description: string & =~_#NotBlank

	// criteria-reference maps this result to specific criteria entries
	"criteria-reference": #MultiEntryMapping @go(CriteriaReference)

	// evidence records the data sources that support this result
	evidence?: [#Evidence, ...#Evidence] @go(Evidence,type=[]Evidence)
	evidence?: [#_EvidenceStrict, ...#_EvidenceStrict]

	// recommendations records corrective actions for this result
	recommendations?: [#Recommendation, ...#Recommendation] @go(Recommendations)
}

// Recommendation provides a corrective action for an audit result
#Recommendation: {
	// id uniquely identifies this recommendation
	id?: string

	// text describes the recommended corrective action.
	// It must contain at least one character that is not whitespace.
	text: string & =~_#NotBlank

	// required indicates whether this recommendation is a mandatory corrective action
	required: *false | bool @gemara(default=false)
}
