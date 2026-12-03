package literal_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/core"
	"github.com/vektah/gqlparser/v2/validator/internal/literal"
)

const contractSchema = `
	enum Foo { BAR }
	scalar Json
	input P { x: Int, e: Foo }
	type Query {
		f(int: Int!, ints: [[Int]], id: ID, float: Float, foo: Foo, p: P, ps: [P], jsons: [Json!]): Int
	}
`

// checkArguments runs Check on each argument of the field f in query, against the type the
// schema declares for it, and returns the errors as "message @line:column".
func checkArguments(t *testing.T, query string, suggest bool) []string {
	t.Helper()
	schema, err := validator.LoadSchema(
		validator.Prelude,
		&ast.Source{Input: contractSchema},
	)
	require.NoError(t, err)
	doc, err := parser.ParseQuery(&ast.Source{Input: query})
	require.NoError(t, err)
	field := doc.Operations[0].SelectionSet[0].(*ast.Field)
	defs := schema.Query.Fields.ForName("f").Arguments

	var got []string
	for _, arg := range field.Arguments {
		literal.Check(schema, defs.ForName(arg.Name).Type, arg.Value, suggest,
			func(options ...core.ErrorOption) {
				err := &gqlerror.Error{}
				for _, o := range options {
					o(err)
				}
				loc := err.Locations[0]
				got = append(got, fmt.Sprintf("%s @%d:%d", err.Message, loc.Line, loc.Column))
			})
	}
	return got
}

func TestCheck(t *testing.T) {
	cases := map[string]struct {
		query   string
		suggest bool
		want    []string
	}{
		"a valid nested value reports nothing": {
			query: `{ f(ints: [[1], null, [2, null]], ps: [{x: 1, e: BAR}, null]) }`,
		},
		// Each bad literal is reported where it is, and the lists around it are not
		// reported because of it.
		"each offending literal is reported once, at itself": {
			query: `{ f(ints: [[1, "a"], ["b"]]) }`,
			want: []string{
				`Int cannot represent non-integer value: "a" @1:17`,
				`Int cannot represent non-integer value: "b" @1:24`,
			},
		},
		"an input object is not reported because of a bad field": {
			query: `{ f(p: {x: "a"}) }`,
			want:  []string{`Int cannot represent non-integer value: "a" @1:13`},
		},
		// A custom scalar accepts any literal, but a null inside a list of non-null custom
		// scalars is still out of place.
		"values inside a custom scalar list are still checked": {
			query: `{ f(jsons: [{a: [1, "x"]}, null]) }`,
			want:  []string{`Expected value of type "Json!", found null. @1:28`},
		},
		// A custom scalar accepts any literal, but ast.Value.Value still converts the numbers
		// inside it, so those must fit; each is reported once, at itself.
		"numbers inside a custom scalar literal must convert": {
			query: `{ f(jsons: [{a: [99999999999999999999]}, 1e400, {b: 1e308}]) }`,
			want: []string{
				`Expected value of type "Json!", found 99999999999999999999. @1:18`,
				`Expected value of type "Json!", found 1e400. @1:42`,
			},
		},
		// Variables are checked against their definitions by other rules.
		"variables are accepted": {
			query: `query($v: Int) { f(int: $v, ints: [[$v]], p: {x: $v}) }`,
		},
		// ast.Value.Value converts integers to int64 and floats to float64, and ArgumentMap
		// panics on a literal that does not convert.
		"numbers that do not convert to Go numbers are rejected": {
			query: `{ f(id: 99999999999999999999, float: 1e400) }`,
			want: []string{
				`ID cannot represent a non-string and non-integer value: 99999999999999999999 @1:9`,
				`Float cannot represent non numeric value: 1e400 @1:38`,
			},
		},
		"numbers at the Go bounds are accepted": {
			query: `{ f(id: 9223372036854775807, float: 1e308) }`,
		},
		"suggest adds suggestions": {
			query:   `{ f(foo: "BAR") }`,
			suggest: true,
			want: []string{
				`Enum "Foo" cannot represent non-enum value: "BAR".` +
					` Did you mean the enum value "BAR"? @1:11`,
			},
		},
		"without suggest there are no suggestions": {
			query: `{ f(foo: "BAR") }`,
			want:  []string{`Enum "Foo" cannot represent non-enum value: "BAR". @1:11`},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, checkArguments(t, tc.query, tc.suggest))
		})
	}
}

// Check is shared with schema validation, which must not change the schema it validates, so it
// must leave the value as it found it: unannotated, as the parser made it.
func TestCheckOnlyReadsTheValue(t *testing.T) {
	query := `{ f(ints: [[1, "a"]], p: {x: "b", e: BAR}, jsons: [null]) }`
	doc, err := parser.ParseQuery(&ast.Source{Input: query})
	require.NoError(t, err)
	field := doc.Operations[0].SelectionSet[0].(*ast.Field)

	schema, err := validator.LoadSchema(validator.Prelude, &ast.Source{Input: contractSchema})
	require.NoError(t, err)
	defs := schema.Query.Fields.ForName("f").Arguments
	for _, arg := range field.Arguments {
		before := arg.Value.String()
		literal.Check(schema, defs.ForName(arg.Name).Type, arg.Value, true,
			func(...core.ErrorOption) {})

		require.Equal(t, before, arg.Value.String())
		requireUnannotated(t, arg.Value)
	}
}

// requireUnannotated fails unless value and every value inside it carry none of the fields
// validation fills in.
func requireUnannotated(t *testing.T, value *ast.Value) {
	t.Helper()
	require.Nil(t, value.Definition, value.String())
	require.Nil(t, value.ExpectedType, value.String())
	require.Nil(t, value.VariableDefinition, value.String())
	require.False(t, value.ExpectedTypeHasDefault, value.String())
	for _, child := range value.Children {
		requireUnannotated(t, child.Value)
	}
}
