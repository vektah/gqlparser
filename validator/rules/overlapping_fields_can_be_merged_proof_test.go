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

// TestFieldMergeProverBudget checks how the prover spends its budget across the
// definitions of a document. The rule cannot show which definitions were proved: one left
// unproved is compared in pairs, which reports the same errors.
func TestFieldMergeProverBudget(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: proofTestSchema})
	// Proving A merges ten fields: person, the two pets and their two names, once for their
	// shapes and once for their names and arguments. Proving B merges six.
	const query = `
		query A { person { pets { name } pets { name } } }
		query B { dog { name name } }
	`
	cases := map[string]struct {
		budget int
		roots  []string
		want   []bool
	}{
		"enough budget proves every definition": {
			budget: 16,
			roots:  []string{"A", "B"},
			want:   []bool{true, true},
		},
		"too little budget does not prove": {
			budget: 9,
			roots:  []string{"A"},
			want:   []bool{false},
		},
		"the definitions share the budget": {
			budget: 15,
			roots:  []string{"A", "B"},
			want:   []bool{true, false},
		},
		"a proof is remembered and costs nothing": {
			budget: 10,
			roots:  []string{"A", "A"},
			want:   []bool{true, true},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			doc, err := parser.ParseQuery(&ast.Source{Input: query})
			require.NoError(t, err)
			core.Walk(schema, doc, &core.Events{})

			var roots []ast.SelectionSet
			for _, root := range tc.roots {
				roots = append(roots, doc.Operations.ForName(root).SelectionSet)
			}
			got := rules.ProvesNoConflictsWithBudget(schema, tc.budget, roots...)
			require.Equal(t, tc.want, got)
		})
	}
}
