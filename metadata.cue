// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="stable")

package gemara

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

@go(gemara)

// Datetime represents an ISO 8601 formatted datetime string
#Datetime: time.Format("2006-01-02T15:04:05Z07:00") @gemara(format="date-time") @go(Datetime,format="date-time")

// _#instant reads a #Datetime as the instant it names, so that two can be compared. It works on the
// text rather than on a parsed time, which keeps it exact for every year #Datetime accepts and
// for any number of fractional-second digits: a parsed time stops at nanoseconds, and cannot
// be formatted again once an offset carries it past year 9999 or before year 0000.
//
// seconds counts whole seconds from 1970-01-01T00:00:00Z, with the offset applied. fraction
// holds the digits of the fractional second without trailing zeros, so of two instants with
// the same seconds the one whose fraction sorts first as text is earlier. valid is false for
// text the pattern does not read and for text that is not a #Datetime, such as month 13 or
// February 31, which the pattern reads but which names no instant. A comparison must then skip
// the value rather than read seconds or fraction, so an invalid time reports only its
// #Datetime error.
_#instant: {
	in:    string
	valid: regexp.Match(_#instantPattern, in) && (in & #Datetime) != _|_
	let p = regexp.FindNamedSubmatch(_#instantPattern, in)
	let year = strconv.Atoi(p.year)
	let month = strconv.Atoi(p.month)
	let offset = [
		if p.sign == "+" {strconv.Atoi(p.offsetHour)*3600 + strconv.Atoi(p.offsetMinute)*60},
		if p.sign == "-" {-(strconv.Atoi(p.offsetHour)*3600 + strconv.Atoi(p.offsetMinute)*60)},
		0,
	][0]

	// Days from 1970-01-01 to the date, counted in the proleptic Gregorian calendar, in
	// whole 400-year eras of 146097 days with years starting in March so the leap day
	// falls last (the days_from_civil algorithm). div rounds down, so year 0000 works.
	let y = year - [if month <= 2 {1}, 0][0]
	let era = div(y, 400)
	let yearOfEra = y - era*400
	let dayOfYear = div(153*(month+[if month > 2 {-3}, 9][0])+2, 5) + strconv.Atoi(p.day) - 1
	let dayOfEra = yearOfEra*365 + div(yearOfEra, 4) - div(yearOfEra, 100) + dayOfYear
	let days = era*146097 + dayOfEra - 719468

	seconds:  days*86400 + strconv.Atoi(p.hour)*3600 + strconv.Atoi(p.minute)*60 + strconv.Atoi(p.second) - offset
	fraction: strings.TrimRight(p.fraction, "0")
}

// _#instantPattern reads every form #Datetime accepts: an upper-case T and Z, an hour of one
// or two digits (Go's parser reads the hour, unlike the other fields, at either width), a
// fractional second of any length after a full stop or a comma, and an offset written as ±hh:mm.
_#instantPattern: #"^(?P<year>\d{4})-(?P<month>\d{2})-(?P<day>\d{2})T(?P<hour>\d{1,2}):(?P<minute>\d{2}):(?P<second>\d{2})(?:[.,](?P<fraction>\d+))?(?:Z|(?P<sign>[+-])(?P<offsetHour>\d{2}):(?P<offsetMinute>\d{2}))$"#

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

	// applicability-groups is a list of groups used to classify within this artifact to specify scope
	AG="applicability-groups"?: [#Group, ...#Group] @go(ApplicabilityGroups) @yaml("applicability-groups,omitempty")

	// draft indicates whether this artifact is a pre-release version; open to modification
	draft?: bool

	// lexicon is a URI pointing to a controlled vocabulary or glossary relevant to this artifact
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
