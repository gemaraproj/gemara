// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="experimental")
package gemara

import "list"

@go(gemara)

// Policy represents a policy document with metadata, contacts, scope, imports, implementation plan, risks, and adherence requirements.
#Policy: {
	// title names the policy at a glance.
	// It must contain at least one character that is not whitespace.
	title:    string & =~_#NotBlank
	metadata: #Metadata
	metadata: type: "Policy"
	contacts:     #RACI
	stakeholders: #Stakeholders @go(Stakeholders)
	stakeholders: {
		assignments: [#RoleAssignment, ...#RoleAssignment]
	}
	scope:                  #Scope
	imports:                #Imports
	"implementation-plan"?: #ImplementationPlan @go(ImplementationPlan)
	risks?:                 #Risks
	adherence:              #Adherence

	// every role named in a RACI slot must be declared in stakeholders.roles, and every accountable role must have an assignment
	if len(stakeholders.roles) > 0 {
		let _validRoleIds = [for r in stakeholders.roles {r.id}]
		let _assignedRoleIds = [for a in stakeholders.assignments {a."role-id"}]

		for j, roleId in contacts.responsible {
			_policyRoleValidationResp: "\(j)": _validRoleIds & list.Contains(roleId)
		}
		for j, roleId in contacts.accountable {
			_policyRoleValidationAcct: "\(j)":    _validRoleIds & list.Contains(roleId)
			_policyAccountableValidation: "\(j)": _assignedRoleIds & list.Contains(roleId)
		}
		if contacts.consulted != _|_ {
			for j, roleId in contacts.consulted {
				_policyRoleValidationCons: "\(j)": _validRoleIds & list.Contains(roleId)
			}
		}
		if contacts.informed != _|_ {
			for j, roleId in contacts.informed {
				_policyRoleValidationInfo: "\(j)": _validRoleIds & list.Contains(roleId)
			}
		}
	}
}

// Scope defines what is included and excluded from policy applicability.
#Scope: {
	in:   #Dimensions
	out?: #Dimensions
}

// Dimensions specify the applicability criteria for a policy
#Dimensions: {
	// technologies is an optional list of technology categories or services
	technologies?: [string, ...string]
	// geopolitical is an optional list of geopolitical regions
	geopolitical?: [string, ...string]
	// sensitivity is an optional list of data classification levels
	sensitivity?: [string, ...string]
	// users is an optional list of user roles
	users?: [string, ...string]
	groups?: [string, ...string]
}

// Imports defines external policies, controls, and guidelines required by this policy.
#Imports: {
	policies?: [#ArtifactMapping, ...#ArtifactMapping]
	catalogs?: [#CatalogImport, ...#CatalogImport]
	guidance?: [#GuidanceImport, ...#GuidanceImport]
}

// ImplementationPlan defines when and how the policy becomes active.
#ImplementationPlan: {
	"notification-process"?: string                 @go(NotificationProcess)
	"evaluation-timeline":   #ImplementationDetails @go(EvaluationTimeline)
	"enforcement-timeline":  #ImplementationDetails @go(EnforcementTimeline)
}

// ImplementationDetails specifies the timeline for policy implementation.
#ImplementationDetails: {
	start: #Datetime
	end?:  #Datetime
	// notes describes how this part of the plan is carried out.
	// It must contain at least one character that is not whitespace.
	notes: string & =~_#NotBlank
}

// Risks defines mitigated and accepted risks addressed by this policy.
#Risks: {
	// Mitigated risks only need reference-id and risk-id (no justification required)
	mitigated?: [#MitigatedRisk, ...#MitigatedRisk]
	// Accepted risks require rationale (justification) and may include scope. Controls addressing these risks are implicitly identified through threat mappings.
	accepted?: [#AcceptedRisk, ...#AcceptedRisk]

	// when mitigated risks are listed, each mitigated risk id must be unique
	if mitigated != _|_ {
		_uniqueMitigatedRiskIds: {for i, m in mitigated {(m.id): "mitigated[\(i)]"}}
	}

	// when accepted risks are listed, each accepted risk id must be unique, and when target-id is set, it must match an entry in risks.mitigated
	if accepted != _|_ {
		_uniqueAcceptedRiskIds: {for i, a in accepted {(a.id): "accepted[\(i)]"}}

		let _validMitigatedIds = [if mitigated != _|_ for m in mitigated {m.id}]
		for i, a in accepted {
			if a."target-id" != _|_ {
				_targetValidation: "\(i)": _validMitigatedIds & list.Contains(a."target-id")
			}
		}
	}
}

// MitigatedRisk represents a risk addressed by the policy
#MitigatedRisk: {
	// id uniquely identifies this mitigated risk entry so it can be referenced by accepted risks.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// risk references the risk being mitigated
	risk: #EntryMapping
}

// AcceptedRisk documents a risk the organization has chosen to accept,
// optionally linking it to a mitigated risk when the acceptance covers
// residual risk after partial mitigation.
#AcceptedRisk: {
	// id uniquely identifies this accepted risk entry.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// target-id optionally links this acceptance to a mitigated risk entry; when set it must match the id of an entry in risks.mitigated
	"target-id"?: string

	// risk references the risk being accepted
	risk: #EntryMapping

	// scope defines where the risk acceptance applies
	scope?: #Scope

	// justification explains why the risk is accepted
	justification?: string
}

// Adherence defines evaluation methods, assessment plans, enforcement methods, retention obligations, and non-compliance notifications.
#Adherence: {
	EVM="evaluation-methods"?: [#AcceptedMethod & {type: #EvaluationMethodType}, ...#AcceptedMethod & {type: #EvaluationMethodType}] @go(EvaluationMethods)
	"assessment-plans"?: [#AssessmentPlan, ...#AssessmentPlan] @go(AssessmentPlans)
	ENM="enforcement-methods"?: [#AcceptedMethod & {type: #EnforcementMethodType}, ...#AcceptedMethod & {type: #EnforcementMethodType}] @go(EnforcementMethods)

	// evaluation and enforcement method ids must be unique across both lists, because ActionResult.method names a method by its id alone
	if EVM != _|_ || ENM != _|_ {
		_uniqueAdherenceMethodIds: {
			if EVM != _|_ for i, m in EVM {(m.id): "evaluation-methods[\(i)]"}
			if ENM != _|_ for i, m in ENM {(m.id): "enforcement-methods[\(i)]"}
		}
	}

	// retention-anchors declares the events, other than collected-at, from which retention obligations measure their duration
	RA="retention-anchors"?: [#RetentionAnchor, ...#RetentionAnchor] @go(RetentionAnchors)

	// retention-obligations lists the preservation and disposal requirements this policy adopts from external records schedules
	RO="retention-obligations"?: [#RetentionObligation, ...#RetentionObligation] @go(RetentionObligations)

	"non-compliance"?: string @go(NonCompliance)

	// retention anchor ids must be unique, and none may redeclare collected-at
	if RA != _|_ {
		// collected-at is pre-seeded so that a declaration shadowing it collides like a duplicate id
		_uniqueRetentionAnchorIds: {(#CollectedAtAnchor): #CollectedAtAnchor, for i, a in RA {(a.id): "retention-anchors[\(i)]"}}
	}

	// retention obligation ids must be unique, each obligation's anchor must be collected-at or a declared retention anchor, and an obligation measured from collected-at must state a duration
	if RO != _|_ {
		_uniqueRetentionObligationIds: {for i, o in RO {(o.id): "retention-obligations[\(i)]"}}

		let _declaredAnchors = [if RA != _|_ for a in RA {a.id}]
		let _validAnchorIds = list.Concat([[#CollectedAtAnchor], _declaredAnchors])

		// Unify the valid anchor list with a list.Contains constraint to require each obligation to measure from collected-at or a declared anchor
		for i, o in RO {
			_anchorValidation: "\(i)": _validAnchorIds & list.Contains(o.anchor)

			// An obligation measured from collected-at must state its period; only a declared
			// anchor may stand without one, meaning the obligation runs to the anchor itself
			if o.anchor == #CollectedAtAnchor if o.duration == _|_ {
				_collectedAtWithoutDuration: "\(o.id)": error("retention obligation \(o.id) is measured from collected-at and must state a duration")
			}
		}
	}
}

// AssessmentPlan defines how a specific assessment requirement is evaluated.
#AssessmentPlan: {
	// id uniquely identifies this assessment plan.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank
	// requirement-id names the assessment requirement this plan evaluates.
	// It must contain at least one character that is not whitespace.
	"requirement-id": string & =~_#NotBlank @go(RequirementId)
	// frequency states how often the assessment is performed.
	// It must contain at least one character that is not whitespace.
	frequency: string & =~_#NotBlank
	"evaluation-methods": [#AcceptedMethod & {type: #EvaluationMethodType}, ...#AcceptedMethod & {type: #EvaluationMethodType}] @go(EvaluationMethods)
	"evidence-requirements"?: string @go(EvidenceRequirements)
	parameters?: [#Parameter, ...#Parameter]
}

// AcceptedMethod defines a method for evaluation or enforcement.
#AcceptedMethod: {
	// id allows logs to reference this method.
	// It must contain at least one character that is not whitespace.
	id:           string & =~_#NotBlank
	type:         #MethodType
	mode:         #ModeType
	required:     *false | bool @gemara(default=false)
	description?: string
	executor?:    #Actor
}

#ModeType:              "Manual" | "Automated"                           @go(-)
#MethodType:            "Behavioral" | "Intent" | "Remediation" | "Gate" @go(-)
#EvaluationMethodType:  "Intent" | "Behavioral"                          @go(-)
#EnforcementMethodType: "Gate" | "Remediation"                           @go(-)

// Parameter defines a configurable parameter for assessment or enforcement activities.
#Parameter: {
	// id uniquely identifies this parameter.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank
	// label names the parameter for readers.
	// It must contain at least one character that is not whitespace.
	label: string & =~_#NotBlank
	// description explains what the parameter configures.
	// It must contain at least one character that is not whitespace.
	description: string & =~_#NotBlank
	"accepted-values"?: [string, ...string] @go(AcceptedValues)
}

// GuidanceImport defines how to import guidance documents with optional exclusions and constraints.
#GuidanceImport: {
	// reference-id names the mapping reference of the imported guidance.
	// It must contain at least one character that is not whitespace.
	"reference-id": string & =~_#NotBlank @go(ReferenceId)
	exclusions?: [string, ...string]
	// Constraints allow policy authors to define ad hoc minimum requirements (e.g., "review at least annually").
	constraints?: [#Constraint, ...#Constraint]
}

// CatalogImport defines how to import control catalogs with optional exclusions and constraints.
#CatalogImport: {
	// reference-id names the mapping reference of the imported catalog.
	// It must contain at least one character that is not whitespace.
	"reference-id": string & =~_#NotBlank @go(ReferenceId)
	// exclusions lists the control and assessment requirement IDs from the imported catalog that this policy leaves out
	exclusions?: [string, ...string]
	constraints?: [#Constraint, ...#Constraint]
	// applicability selects the applicability groups to adopt from this imported catalog. Each ID must match
	// an entry in the catalog's metadata."applicability-groups". A requirement is in play when any of its
	// applicability IDs is selected.
	"applicability"?: [string, ...string] @go(Applicability)
}

// Constraint defines a prescriptive requirement that applies to a specific guidance or control.
#Constraint: {
	// Unique ID for this constraint to enable Layer 5/6 tracking.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank
	// Links to the specific Guidance or Control being constrained.
	// It must contain at least one character that is not whitespace.
	"target-id": string & =~_#NotBlank @go(TargetId)
	// The prescriptive requirement/constraint text.
	// It must contain at least one character that is not whitespace.
	text: string & =~_#NotBlank
}

// RetentionDuration is a records-retention period: an ISO 8601 duration limited to date
// components (e.g. P7Y, P18M, P1Y2M3W4D). Records schedules do not express retention below
// day precision, so a sub-day period such as PT1H is rejected. Because of that it is not a
// general-purpose duration, and frequency or freshness windows need a type of their own.
#RetentionDuration: =~"^P(?:\\d+Y(?:\\d+M)?(?:\\d+W)?(?:\\d+D)?|\\d+M(?:\\d+W)?(?:\\d+D)?|\\d+W(?:\\d+D)?|\\d+D)$" @go(RetentionDuration)

// CollectedAtAnchor is the retention anchor Gemara resolves from the evidence itself,
// so it is understood without a declaration and a policy may not redeclare it.
#CollectedAtAnchor: "collected-at" @go(-)

// RetentionAnchor declares an event from which a retention duration is measured.
// Policies declare the anchors they use rather than drawing on a fixed vocabulary,
// because records schedules anchor to events Gemara cannot enumerate.
#RetentionAnchor: {
	// id is referenced by a retention obligation's anchor field; it must not be collected-at.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// title names the anchoring event at a glance.
	// It must contain at least one character that is not whitespace.
	title: string & =~_#NotBlank

	// description explains when the event occurs and who determines it.
	// It must contain at least one character that is not whitespace.
	description: string & =~_#NotBlank

	// defined-by cites the schedule or record that defines the event
	"defined-by"?: #EntryMapping @go(DefinedBy,optional=nillable)
}

// RetentionKind states whether an obligation sets a floor or a ceiling.
#RetentionKind: "minimum" | "maximum" @go(-)

// RetentionObligation is a typed preservation or disposal requirement adopted
// from an external records schedule.
#RetentionObligation: {
	// id allows evidence citations to reference this obligation.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// kind states whether this obligation sets a floor or a ceiling
	kind: #RetentionKind

	// implements cites the entry in the external schedule that this obligation puts into
	// effect, in the sense the implements relationship has in a mapping document
	implements: #EntryMapping

	// anchor names the event from which duration is measured. collected-at is
	// resolved by Gemara from the evidence itself; any other value must match a
	// declared retention-anchors id, and duration is then advisory, with the
	// citation's effective instant being authoritative.
	anchor: #CollectedAtAnchor | string

	// duration is the period measured from the anchor. Omit it when the obligation runs to
	// the anchor itself, such as keeping records until a support period ends, rather than
	// writing a zero period. A zero period stays valid, since a ceiling of P0D from
	// collected-at means the evidence is disposed of when it is collected. An obligation
	// measured from collected-at always states a duration.
	duration?: #RetentionDuration

	// applies-to optionally narrows this obligation to specific assessment requirements
	"applies-to"?: [string, ...string] @go(AppliesTo)
}
