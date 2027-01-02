// SPDX-License-Identifier: Apache-2.0

// Schema lifecycle: experimental | stable | deprecated
@gemara(status="experimental")
package gemara

@go(gemara)

// Lexicon is a controlled vocabulary or glossary artifact referenced by Metadata.lexicon
#Lexicon: {
	// title describes the purpose of this lexicon at a glance.
	// It must contain at least one character that is not whitespace.
	title: string & =~_#NotBlank

	// metadata provides detailed data about this document
	metadata: #Metadata @go(Metadata)
	metadata: type: "Lexicon"

	// terms is one or more defined entries for linking and rendering
	terms: [#LexiconTerm, ...#LexiconTerm] @go(Terms)

	// term ids must be unique
	_uniqueTermIds: {for i, t in terms {(t.id): "terms[\(i)]"}}
}

// LexiconTerm is a single definition within a lexicon
#LexiconTerm: {
	// id allows this entry to be referenced for anchors and tooling.
	// It must contain at least one character that is not whitespace.
	id: string & =~_#NotBlank

	// title is the canonical name of the defined concept.
	// It must contain at least one character that is not whitespace.
	title: string & =~_#NotBlank

	// definition explains the meaning of the term.
	// It must contain at least one character that is not whitespace.
	definition: string & =~_#NotBlank

	// synonyms lists alternative labels that should resolve to this term for linking
	synonyms?: [string, ...string] @go(Synonyms)

	// references cites external authorities supporting the definition
	references?: [#LexiconReference, ...#LexiconReference] @go(References)
}

// LexiconReference cites a source supporting a lexicon definition
#LexiconReference: {
	// citation identifies the source material in prose.
	// It must contain at least one character that is not whitespace.
	citation: string & =~_#NotBlank

	// url points to supporting material when available. Any URI scheme is
	// accepted, as for every other URL field in the schema.
	url?: #URL @go(Url,type=string)
}
