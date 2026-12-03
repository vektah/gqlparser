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

// A bad literal inside lists, input objects or a variable's default is reported once, where it
// is, as graphql-js does. Converting values to check them reported it again at every value
// around it.
func TestValuesOfCorrectTypeReportsEachLiteralOnce(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: `
		input P { x: Int, y: [Int] }
		type Query { f(i: Int, ints: [[Int]], p: P, id: ID, float: Float): Int }
	`})

	cases := map[string]struct {
		query        string
		wantMessages []string
	}{
		"in nested lists": {
			query: `{ f(ints: [[99999999999999999999]]) }`,
			wantMessages: []string{
				`Int cannot represent non 32-bit signed integer value: 99999999999999999999`,
			},
		},
		"in a list in an input object": {
			query: `{ f(p: {y: [1, 99999999999999999999]}) }`,
			wantMessages: []string{
				`Int cannot represent non 32-bit signed integer value: 99999999999999999999`,
			},
		},
		"in an input object": {
			query:        `{ f(p: {x: "a"}) }`,
			wantMessages: []string{`Int cannot represent non-integer value: "a"`},
		},
		"in a variable's default": {
			query: `query($v: Int = 99999999999999999999) { f(i: $v) }`,
			wantMessages: []string{
				`Int cannot represent non 32-bit signed integer value: 99999999999999999999`,
			},
		},
		// ast.Value.Value converts integers to int64 and floats to float64, and ArgumentMap
		// panics on a literal that does not convert, so these stay rejected although
		// graphql-js accepts them.
		"an ID beyond 64 bits": {
			query: `{ f(id: 99999999999999999999) }`,
			wantMessages: []string{
				`ID cannot represent a non-string and non-integer value: 99999999999999999999`,
			},
		},
		"a Float beyond float64": {
			query:        `{ f(float: 1e400) }`,
			wantMessages: []string{`Float cannot represent non numeric value: 1e400`},
		},
		"numbers at the bounds": {
			query: `{ f(i: 2147483647, id: 9223372036854775807, float: 1e308) }`,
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

			var gotMessages []string
			for _, err := range errs {
				gotMessages = append(gotMessages, err.Message)
			}
			require.Equal(t, tc.wantMessages, gotMessages)
			if len(errs) == 0 {
				field := doc.Operations[0].SelectionSet[0].(*ast.Field)
				_, err := field.TryArgumentMap(nil)
				require.NoError(t, err, "a value that passes validation must convert")
			}
		})
	}
}
