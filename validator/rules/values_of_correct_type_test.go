package rules_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

// Every argument wraps its named type in a list or non-null type, which the messages must not
// repeat: graphql-js names Foo or Int whatever the position.
const wrappedArgsSchema = `
	enum Foo { BAR }
	type Query {
		f(
			list: [Foo], nonNull: Foo!, nested: [[Foo!]],
			ints: [Int], strings: [String!], booleans: [Boolean], floats: [Float], ids: [ID]
		): Int
	}
`

func TestValuesOfCorrectTypeNamesTheNamedType(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: wrappedArgsSchema})

	cases := map[string]struct {
		query       string
		wantMessage string
	}{
		"string in a list enum position": {
			query: `{ f(list: "BAR") }`,
			wantMessage: `Enum "Foo" cannot represent non-enum value: "BAR".` +
				` Did you mean the enum value "BAR"?`,
		},
		"string in a non-null enum position": {
			query: `{ f(nonNull: "BAR") }`,
			wantMessage: `Enum "Foo" cannot represent non-enum value: "BAR".` +
				` Did you mean the enum value "BAR"?`,
		},
		"string in a nested list enum position": {
			query: `{ f(nested: [["BAR"]]) }`,
			wantMessage: `Enum "Foo" cannot represent non-enum value: "BAR".` +
				` Did you mean the enum value "BAR"?`,
		},
		"integer in a list enum position": {
			query:       `{ f(list: 1) }`,
			wantMessage: `Enum "Foo" cannot represent non-enum value: 1.`,
		},
		"unknown value in a list enum position": {
			query: `{ f(list: BAZ) }`,
			wantMessage: `Value "BAZ" does not exist in "Foo" enum.` +
				` Did you mean the enum value "BAR"?`,
		},
		"unknown value in a non-null enum position": {
			query: `{ f(nonNull: BAZ) }`,
			wantMessage: `Value "BAZ" does not exist in "Foo" enum.` +
				` Did you mean the enum value "BAR"?`,
		},
		"string in a list Int position": {
			query:       `{ f(ints: "x") }`,
			wantMessage: `Int cannot represent non-integer value: "x"`,
		},
		"integer in a list of non-null String position": {
			query:       `{ f(strings: 1) }`,
			wantMessage: `String cannot represent a non string value: 1`,
		},
		"integer in a list Boolean position": {
			query:       `{ f(booleans: 1) }`,
			wantMessage: `Boolean cannot represent a non boolean value: 1`,
		},
		"string in a list Float position": {
			query:       `{ f(floats: "x") }`,
			wantMessage: `Float cannot represent non numeric value: "x"`,
		},
		"float in a list ID position": {
			query:       `{ f(ids: 1.5) }`,
			wantMessage: `ID cannot represent a non-string and non-integer value: 1.5`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			doc, err := parser.ParseQuery(&ast.Source{Input: tc.query})
			require.NoError(t, err)

			errs := validator.ValidateWithRules(
				schema,
				doc,
				rules.NewRules(rules.ValuesOfCorrectTypeRule),
			)

			require.Len(t, errs, 1)
			require.Equal(t, tc.wantMessage, errs[0].Message)
		})
	}
}
