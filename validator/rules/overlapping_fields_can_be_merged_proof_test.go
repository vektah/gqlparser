package rules_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator/core"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

// proofTestSchema has two object types that can never apply to the same object (Dog and
// Cat), an interface and a union over them, and fields whose shapes differ between them.
const proofTestSchema = `
	interface Pet { name: String owner: Person }
	type Dog implements Pet {
		name: String
		owner: Person
		barks(loud: Boolean): Boolean
		size: Int
		tags: [String]
	}
	type Cat implements Pet {
		name: String
		owner: Person
		nickname: String
		size: String
		tags: String
	}
	union Animal = Dog | Cat
	type Person { name: String nickname: String id: ID pets: [Pet] }
	type Query { pet: Pet animal: Animal dog: Dog person: Person }
`

func TestFieldMergeProver(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: proofTestSchema})
	cases := map[string]struct {
		query string
		want  bool
	}{
		"distinct fields": {
			query: `{ dog { name barks } }`,
			want:  true,
		},
		"repeated field": {
			query: `{ dog { name name name } }`,
			want:  true,
		},
		"aliases make separate response names": {
			query: `{ dog { a: name b: name } }`,
			want:  true,
		},
		"alias for two different fields": {
			query: `{ dog { x: name x: barks } }`,
		},
		"differing arguments": {
			query: `{ dog { barks(loud: true) barks(loud: false) } }`,
		},
		"same arguments": {
			query: `{ dog { barks(loud: true) barks(loud: true) } }`,
			want:  true,
		},
		"different object types may select different fields": {
			query: `{ animal { ... on Dog { x: name } ... on Cat { x: nickname } } }`,
			want:  true,
		},
		"different object types must agree on shape": {
			query: `{ animal { ... on Dog { size } ... on Cat { size } } }`,
		},
		"list and non-list conflict": {
			query: `{ animal { ... on Dog { tags } ... on Cat { tags } } }`,
		},
		"interface and object type could apply together": {
			query: `{ pet { ... on Pet { x: name } ... on Dog { x: barks } } }`,
		},
		"conflict between merged subfields": {
			query: `{ dog { owner { name } } dog { owner { name: id } } }`,
		},
		"subfields under different object types only need one shape": {
			query: `{
				animal {
					... on Dog { owner { x: name } }
					... on Cat { owner { x: nickname } }
				}
			}`,
			want: true,
		},
		"conflict reached through a fragment": {
			query: `
				{ dog { name ...F } }
				fragment F on Dog { name: barks }
			`,
		},
		"fragment that merges cleanly": {
			query: `
				{ dog { name ...F ...F } }
				fragment F on Dog { name barks }
			`,
			want: true,
		},
		"fragment reached through aliased fields at every level": {
			query: `
				{ person { ...F2 } }
				fragment F0 on Person { name }
				fragment F1 on Person { a: pets { owner { ...F0 } } b: pets { owner { ...F0 } } }
				fragment F2 on Person { a: pets { owner { ...F1 } } b: pets { owner { ...F1 } } }
			`,
			want: true,
		},
		// Left to the pairwise rule, which NoFragmentCyclesRule runs alongside.
		"fragment cycle": {
			query: `
				{ person { ...F } }
				fragment F on Person { pets { owner { ...F } } }
			`,
		},
		// Merging the fragment the first time stops it being merged again, so this ends,
		// and with no fields there is nothing to conflict. NoFragmentCyclesRule reports it.
		"fragment spreading itself": {
			query: `
				{ person { ...A } }
				fragment A on Person { ...A }
			`,
			want: true,
		},
		// The fields after an undefined fragment must still be collected. Stopping at the
		// fragment would miss this conflict and prove a document the pairwise rule rejects.
		"conflict after an undefined fragment": {
			query: `{ dog { ...Unknown x: name x: barks } }`,
		},
		// Left to the pairwise rule, which FieldsOnCorrectTypeRule runs alongside.
		"unknown field": {
			query: `{ dog { unknown unknown } }`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			doc, err := parser.ParseQuery(&ast.Source{Input: tc.query})
			require.NoError(t, err)
			core.Walk(schema, doc, &core.Events{})

			got := rules.ProvesNoConflicts(schema, doc.Operations[0].SelectionSet)
			require.Equal(t, tc.want, got)
		})
	}
}
