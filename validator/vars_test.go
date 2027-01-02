package validator_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

func TestValidateVars(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{
		Name:  "vars.graphql",
		Input: mustReadFile("./testdata/vars.graphql"),
	})

	t.Run("undefined variable", func(t *testing.T) {
		t.Run("without default", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query($id: Int!) { intArg(i: $id) }`)
			_, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.EqualError(t, gerr, "input: variable.id must be defined")
		})

		t.Run("nil in required value", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query($id: Int!) { intArg(i: $id) }`)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"id": nil,
				},
			)
			require.EqualError(t, gerr, "input: variable.id cannot be null")
		})

		t.Run("with default", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query($id: Int! = 1) { intArg(i: $id) }`)
			vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
			require.EqualValues(t, 1, vars["id"])
		})

		t.Run("with union", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query($id: Int! = 1) { intArg(i: $id) }`)
			vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
			require.EqualValues(t, 1, vars["id"])
		})
	})

	t.Run("input object", func(t *testing.T) {
		t.Run("non object", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": "hello",
				},
			)
			require.EqualError(t, gerr, "input: variable.var must be a InputType, not a string")
		})

		t.Run("defaults", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType! = {name: "foo"}) { structArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
			require.EqualValues(t, map[string]any{"name": "foo"}, vars["var"])
		})

		t.Run("valid value", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": "foobar",
					},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(t, map[string]any{"name": "foobar"}, vars["var"])
		})

		t.Run("typed map of pointers", func(t *testing.T) {
			// Writing the dereferenced string back into a map[string]*string
			// used to panic.
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			name := "foobar"
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]*string{"name": &name},
				},
			)
			require.NoError(t, gerr)
			require.Equal(t, map[string]any{"name": "foobar"}, vars["var"])
		})

		t.Run("null object field", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name":     "foobar",
						"nullName": nil,
					},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(
				t,
				map[string]any{"name": "foobar", "nullName": nil},
				vars["var"],
			)
		})

		t.Run("missing required values", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.name must be defined")
		})

		t.Run("null required field", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": nil,
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.name cannot be null")
		})

		t.Run("null embedded input object", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name":         "foo",
						"nullEmbedded": nil,
					},
				},
			)
			require.NoError(t, gerr)
		})

		t.Run("unknown field", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name":    "foobar",
						"foobard": true,
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.foobard unknown field")
		})

		t.Run("unknown __typefield", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name":       "foobar",
						"__typename": "InputType",
					},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(
				t,
				map[string]any{"__typename": "InputType", "name": "foobar"},
				vars["var"],
			)
		})

		t.Run("enum input object", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": "foobar",
						"enum": "A",
					},
				},
			)
			require.NoError(t, gerr)
		})

		t.Run("unknown enum value input object", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": "foobar",
						"enum": "B",
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.enum B is not a valid Enum")
		})

		t.Run("enum value with different case input object", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": "foobar",
						"enum": "a",
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.enum a is not a valid Enum")
		})

		t.Run("non-string enum value input object", func(t *testing.T) {
			cases := map[string]any{
				"int":         1,
				"int64":       int64(1),
				"float64":     1.0,
				"json.Number": json.Number("1"),
			}
			for name, enumVal := range cases {
				t.Run(name, func(t *testing.T) {
					//nolint:staticcheck
					q := gqlparser.MustLoadQuery(
						schema,
						`query foo($var: InputType!) { structArg(i: $var) }`,
					)
					_, gerr := validator.VariableValues(
						schema,
						q.Operations.ForName(""),
						map[string]any{
							"var": map[string]any{
								"name": "foobar",
								"enum": enumVal,
							},
						},
					)
					require.EqualError(t, gerr, "input: variable.var.enum enums must be strings")
				})
			}
		})
	})

	t.Run("array", func(t *testing.T) {
		t.Run("non-null object value should be coerced to an array", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [InputType!]) { arrayArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{"name": "hello"},
				},
			)
			require.NoError(t, gerr)
			require.Equal(t, []any{map[string]any{"name": "hello"}}, vars["var"])
		})

		t.Run("non-null int value should be coerced to an array", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: [Int!]) { intArrayArg(i: $var) }`)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": 5,
				},
			)
			require.NoError(t, gerr)
			expected := []any{5}
			require.EqualValues(t, expected, vars["var"])
		})

		t.Run("non-null int deep value should be coerced to an array", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [CustomType]) { typeArrayArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []map[string]any{{"and": 5}},
				},
			)
			require.NoError(t, gerr)
			expected := []any{map[string]any{"and": []any{5}}}
			require.EqualValues(t, expected, vars["var"])
		})

		t.Run("defaults", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [InputType!] = [{name: "foo"}]) { arrayArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
			require.EqualValues(t, []any{map[string]any{
				"name": "foo",
			}}, vars["var"])
		})

		t.Run("valid value", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [InputType!]) { arrayArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []any{map[string]any{
						"name": "foo",
					}},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(t, []any{map[string]any{
				"name": "foo",
			}}, vars["var"])
		})

		t.Run("null nested list value", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [[InputType!]]) { nestedArrayArg(i: $var) }`,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []any{
						[]any{
							map[string]any{
								"name": "foo",
							},
						},
						nil,
					},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(t, []any{
				[]any{
					map[string]any{
						"name": "foo",
					},
				},
				nil,
			}, vars["var"])
		})

		t.Run("null element value", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [InputType!]) { arrayArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []any{nil},
				},
			)
			require.EqualError(t, gerr, "input: variable.var[0] cannot be null")
		})

		t.Run("missing required values", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [InputType!]) { arrayArg(i: $var) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []any{map[string]any{}},
				},
			)
			require.EqualError(t, gerr, "input: variable.var[0].name must be defined")
		})
		t.Run("invalid variable paths", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var1: InputType!, $var2: InputType!) { a:structArg(i: $var1) b:structArg(i: $var2) }`,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var1": map[string]any{
						"name": "foobar",
					},
					"var2": map[string]any{
						"nullName": "foobar",
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var2.name must be defined")
		})
	})

	t.Run("Scalars", func(t *testing.T) {
		t.Run("String -> String", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: String!) { stringArg(i: $var) }`)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": "asdf",
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(t, "asdf", vars["var"])
		})

		t.Run("Int -> String", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: String!) { stringArg(i: $var) }`)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": 1,
				},
			)
			require.EqualError(t, gerr, "input: variable.var cannot use int as String")
		})

		t.Run("Nil -> String", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: String!) { stringArg(i: $var) }`)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": nil,
				},
			)
			require.EqualError(t, gerr, "input: variable.var cannot be null")
		})

		t.Run("Undefined -> String!", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: String!) { stringArg(i: $var) }`)
			_, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.EqualError(t, gerr, "input: variable.var must be defined")
		})

		t.Run("Undefined -> Int", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: Int) { optionalIntArg(i: $var) }`)
			_, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
		})

		t.Run("Json Number -> Int", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: Int) { optionalIntArg(i: $var) }`)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": 10,
				},
			)
			require.NoError(t, gerr)
			require.Equal(t, 10, vars["var"])
		})

		t.Run("Json Number -> Float", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: Float!) { floatArg(i: $var) }`)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": 10.2,
				},
			)
			require.NoError(t, gerr)
			require.Equal(t, 10.2, vars["var"])
		})

		t.Run("Nil -> Int", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: Int) { optionalIntArg(i: $var) }`)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": nil,
				},
			)
			require.NoError(t, gerr)
			require.Nil(t, vars["var"])
		})

		t.Run("Bool -> Int", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: Int!) { intArg(i: $var) }`)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": true,
				},
			)
			require.EqualError(t, gerr, "input: variable.var cannot use bool as Int")
		})

		t.Run("JSON number -> ID", func(t *testing.T) {
			// Variables decoded with encoding/json into an `any` hold every
			// number as a float64; integral ones are coerced to int64.
			cases := map[string]struct {
				query     string
				json      string
				useNumber bool
				want      any
				wantErr   string
			}{
				"integer": {
					query: `query($v: ID!) { idArg(i: $v) }`,
					json:  `{"v": 4}`,
					want:  int64(4),
				},
				"exponent": {
					query: `query($v: ID!) { idArg(i: $v) }`,
					json:  `{"v": 4e0}`,
					want:  int64(4),
				},
				"negative": {
					query: `query($v: ID!) { idArg(i: $v) }`,
					json:  `{"v": -4}`,
					want:  int64(-4),
				},
				"max safe integer": {
					query: `query($v: ID!) { idArg(i: $v) }`,
					json:  `{"v": 9007199254740991}`,
					want:  int64(9007199254740991),
				},
				"list": {
					query: `query($v: [ID!]) { idArrayArg(i: $v) }`,
					json:  `{"v": [1, 2]}`,
					want:  []any{int64(1), int64(2)},
				},
				"input object field": {
					query: `query($v: IDInput!) { idInputArg(i: $v) }`,
					json:  `{"v": {"id": 7}}`,
					want:  map[string]any{"id": int64(7)},
				},
				"UseNumber is left as json.Number": {
					query:     `query($v: ID!) { idArg(i: $v) }`,
					json:      `{"v": 4}`,
					useNumber: true,
					want:      json.Number("4"),
				},
				"fractional": {
					query:   `query($v: ID!) { idArg(i: $v) }`,
					json:    `{"v": 4.5}`,
					wantErr: "input: variable.v cannot use float64 as ID",
				},
				"beyond max safe integer": {
					query: `query($v: ID!) { idArg(i: $v) }`,
					// 2^53, which 2^53+1 also decodes to.
					json: `{"v": 9007199254740992}`,
					wantErr: "input: variable.v cannot use 9.007199254740992e+15 as ID: " +
						"integers beyond 2^53-1 may have been rounded; " +
						"decode variables with json.Decoder.UseNumber",
				},
			}
			for name, tc := range cases {
				t.Run(name, func(t *testing.T) {
					//nolint:staticcheck
					q := gqlparser.MustLoadQuery(schema, tc.query)
					dec := json.NewDecoder(strings.NewReader(tc.json))
					if tc.useNumber {
						dec.UseNumber()
					}
					var input map[string]any
					require.NoError(t, dec.Decode(&input))

					vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), input)
					if tc.wantErr != "" {
						require.EqualError(t, gerr, tc.wantErr)
						return
					}
					require.NoError(t, gerr)
					require.Equal(t, tc.want, vars["v"])
				})
			}
		})

		t.Run("JSON number -> Int", func(t *testing.T) {
			cases := map[string]struct {
				json    string
				want    any
				wantErr string
			}{
				"integer": {
					json: `{"v": 4}`,
					want: float64(4),
				},
				"fractional": {
					json:    `{"v": 4.5}`,
					wantErr: "input: variable.v cannot use float64 as Int",
				},
			}
			for name, tc := range cases {
				t.Run(name, func(t *testing.T) {
					//nolint:staticcheck
					q := gqlparser.MustLoadQuery(schema, `query($v: Int!) { intArg(i: $v) }`)
					var input map[string]any
					require.NoError(t, json.Unmarshal([]byte(tc.json), &input))

					vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), input)
					if tc.wantErr != "" {
						require.EqualError(t, gerr, tc.wantErr)
						return
					}
					require.NoError(t, gerr)
					require.Equal(t, tc.want, vars["v"])
				})
			}
		})

		t.Run("Typed float list -> ID", func(t *testing.T) {
			// The result is a new []any, so it holds the coerced int64 that the
			// caller's []float64 could not.
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query($v: [ID!]) { idArrayArg(i: $v) }`)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"v": []float64{4},
				},
			)
			require.NoError(t, gerr)
			require.Equal(t, []any{int64(4)}, vars["v"])
		})
	})

	t.Run("Int Array", func(t *testing.T) {
		t.Run("Array with null", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(schema, `query foo($var: [Int]) { intArrayArg(i: $var) }`)
			a := 1
			b := 2

			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []*int{&a, &b, nil},
				},
			)
			require.NoError(t, gerr)
		})
	})

	t.Run("String Array", func(t *testing.T) {
		t.Run("Array with null", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [String]) { stringArrayArg(i: $var) }`,
			)
			a := "1"
			b := "2"

			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []*string{&a, &b, nil},
				},
			)
			require.NoError(t, gerr)
		})
	})

	t.Run("Boolean Array", func(t *testing.T) {
		t.Run("Array with null", func(t *testing.T) {
			//nolint:staticcheck
			q := gqlparser.MustLoadQuery(
				schema,
				`query foo($var: [Boolean]) { boolArrayArg(i: $var) }`,
			)
			a := true
			b := false

			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []*bool{&a, &b, nil},
				},
			)
			require.NoError(t, gerr)
		})
	})
}

func TestValidateVarsWithRules(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{
		Name:  "vars.graphql",
		Input: mustReadFile("./testdata/vars.graphql"),
	})

	t.Run("undefined variable", func(t *testing.T) {
		t.Run("without default", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query($id: Int!) { intArg(i: $id) }`,
				nil,
			)
			_, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.EqualError(t, gerr, "input: variable.id must be defined")
		})

		t.Run("nil in required value", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query($id: Int!) { intArg(i: $id) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"id": nil,
				},
			)
			require.EqualError(t, gerr, "input: variable.id cannot be null")
		})

		t.Run("with default", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query($id: Int! = 1) { intArg(i: $id) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
			require.EqualValues(t, 1, vars["id"])
		})

		t.Run("with union", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query($id: Int! = 1) { intArg(i: $id) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
			require.EqualValues(t, 1, vars["id"])
		})
	})

	t.Run("input object", func(t *testing.T) {
		t.Run("non object", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": "hello",
				},
			)
			require.EqualError(t, gerr, "input: variable.var must be a InputType, not a string")
		})

		t.Run("defaults", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType! = {name: "foo"}) { structArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
			require.EqualValues(t, map[string]any{"name": "foo"}, vars["var"])
		})

		t.Run("valid value", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": "foobar",
					},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(t, map[string]any{"name": "foobar"}, vars["var"])
		})

		t.Run("null object field", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name":     "foobar",
						"nullName": nil,
					},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(
				t,
				map[string]any{"name": "foobar", "nullName": nil},
				vars["var"],
			)
		})

		t.Run("missing required values", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.name must be defined")
		})

		t.Run("null required field", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": nil,
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.name cannot be null")
		})

		t.Run("null embedded input object", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name":         "foo",
						"nullEmbedded": nil,
					},
				},
			)
			require.NoError(t, gerr)
		})

		t.Run("unknown field", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name":    "foobar",
						"foobard": true,
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.foobard unknown field")
		})

		t.Run("unknown __typefield", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name":       "foobar",
						"__typename": "InputType",
					},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(
				t,
				map[string]any{"__typename": "InputType", "name": "foobar"},
				vars["var"],
			)
		})

		t.Run("enum input object", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": "foobar",
						"enum": "A",
					},
				},
			)
			require.NoError(t, gerr)
		})

		t.Run("unknown enum value input object", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": "foobar",
						"enum": "B",
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.enum B is not a valid Enum")
		})

		t.Run("enum value with different case input object", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: InputType!) { structArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{
						"name": "foobar",
						"enum": "a",
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var.enum a is not a valid Enum")
		})

		t.Run("non-string enum value input object", func(t *testing.T) {
			cases := map[string]any{
				"int":         1,
				"int64":       int64(1),
				"float64":     1.0,
				"json.Number": json.Number("1"),
			}
			for name, enumVal := range cases {
				t.Run(name, func(t *testing.T) {
					q := gqlparser.MustLoadQueryWithRules(
						schema,
						`query foo($var: InputType!) { structArg(i: $var) }`,
						nil,
					)
					_, gerr := validator.VariableValues(
						schema,
						q.Operations.ForName(""),
						map[string]any{
							"var": map[string]any{
								"name": "foobar",
								"enum": enumVal,
							},
						},
					)
					require.EqualError(t, gerr, "input: variable.var.enum enums must be strings")
				})
			}
		})
	})

	t.Run("array", func(t *testing.T) {
		t.Run("non-null object value should be coerced to an array", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [InputType!]) { arrayArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": map[string]any{"name": "hello"},
				},
			)
			require.NoError(t, gerr)
			require.Equal(t, []any{map[string]any{"name": "hello"}}, vars["var"])
		})

		t.Run("non-null int value should be coerced to an array", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [Int!]) { intArrayArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": 5,
				},
			)
			require.NoError(t, gerr)
			expected := []any{5}
			require.EqualValues(t, expected, vars["var"])
		})

		t.Run("non-null int deep value should be coerced to an array", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [CustomType]) { typeArrayArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []map[string]any{{"and": 5}},
				},
			)
			require.NoError(t, gerr)
			expected := []any{map[string]any{"and": []any{5}}}
			require.EqualValues(t, expected, vars["var"])
		})

		t.Run("defaults", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [InputType!] = [{name: "foo"}]) { arrayArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
			require.EqualValues(t, []any{map[string]any{
				"name": "foo",
			}}, vars["var"])
		})

		t.Run("valid value", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [InputType!]) { arrayArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []any{map[string]any{
						"name": "foo",
					}},
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(t, []any{map[string]any{
				"name": "foo",
			}}, vars["var"])
		})

		t.Run("null element value", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [InputType!]) { arrayArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []any{nil},
				},
			)
			require.EqualError(t, gerr, "input: variable.var[0] cannot be null")
		})

		t.Run("missing required values", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [InputType!]) { arrayArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []any{map[string]any{}},
				},
			)
			require.EqualError(t, gerr, "input: variable.var[0].name must be defined")
		})
		t.Run("invalid variable paths", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var1: InputType!, $var2: InputType!) { a:structArg(i: $var1) b:structArg(i: $var2) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var1": map[string]any{
						"name": "foobar",
					},
					"var2": map[string]any{
						"nullName": "foobar",
					},
				},
			)
			require.EqualError(t, gerr, "input: variable.var2.name must be defined")
		})
	})

	t.Run("Scalars", func(t *testing.T) {
		t.Run("String -> String", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: String!) { stringArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": "asdf",
				},
			)
			require.NoError(t, gerr)
			require.EqualValues(t, "asdf", vars["var"])
		})

		t.Run("Int -> String", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: String!) { stringArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": 1,
				},
			)
			require.EqualError(t, gerr, "input: variable.var cannot use int as String")
		})

		t.Run("Nil -> String", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: String!) { stringArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": nil,
				},
			)
			require.EqualError(t, gerr, "input: variable.var cannot be null")
		})

		t.Run("Undefined -> String!", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: String!) { stringArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.EqualError(t, gerr, "input: variable.var must be defined")
		})

		t.Run("Undefined -> Int", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: Int) { optionalIntArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(schema, q.Operations.ForName(""), nil)
			require.NoError(t, gerr)
		})

		t.Run("Json Number -> Int", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: Int) { optionalIntArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": 10,
				},
			)
			require.NoError(t, gerr)
			require.Equal(t, 10, vars["var"])
		})

		t.Run("Json Number -> Float", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: Float!) { floatArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": 10.2,
				},
			)
			require.NoError(t, gerr)
			require.Equal(t, 10.2, vars["var"])
		})

		t.Run("Nil -> Int", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: Int) { optionalIntArg(i: $var) }`,
				nil,
			)
			vars, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": nil,
				},
			)
			require.NoError(t, gerr)
			require.Nil(t, vars["var"])
		})

		t.Run("Bool -> Int", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: Int!) { intArg(i: $var) }`,
				nil,
			)
			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": true,
				},
			)
			require.EqualError(t, gerr, "input: variable.var cannot use bool as Int")
		})
	})

	t.Run("Int Array", func(t *testing.T) {
		t.Run("Array with null", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [Int]) { intArrayArg(i: $var) }`,
				nil,
			)
			a := 1
			b := 2

			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []*int{&a, &b, nil},
				},
			)
			require.NoError(t, gerr)
		})
	})

	t.Run("String Array", func(t *testing.T) {
		t.Run("Array with null", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [String]) { stringArrayArg(i: $var) }`,
				nil,
			)
			a := "1"
			b := "2"

			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []*string{&a, &b, nil},
				},
			)
			require.NoError(t, gerr)
		})
	})

	t.Run("Boolean Array", func(t *testing.T) {
		t.Run("Array with null", func(t *testing.T) {
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				`query foo($var: [Boolean]) { boolArrayArg(i: $var) }`,
				nil,
			)
			a := true
			b := false

			_, gerr := validator.VariableValues(
				schema,
				q.Operations.ForName(""),
				map[string]any{
					"var": []*bool{&a, &b, nil},
				},
			)
			require.NoError(t, gerr)
		})
	})
}

func TestValidateVarsOneOf(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Name: "vars.graphql", Input: `
input Choice @oneOf { name: String, id: ID, tags: [String], nested: Choice }
input Wrapper { choice: Choice, choices: [Choice] }
type Query {
  choice(value: Choice): Int
  choices(value: [Choice]): Int
  wrapper(value: Wrapper): Int
}
`})
	const exactlyOneKey = "must specify exactly one key for OneOf Input Object Choice"

	cases := map[string]struct {
		definition string // of $v, "$v: Choice" when empty
		field      string // that takes $v, "choice" when empty
		variables  map[string]any
		want       map[string]any
		wantErr    string
	}{
		"one key": {
			variables: map[string]any{"v": map[string]any{"name": "a"}},
			want:      map[string]any{"v": map[string]any{"name": "a"}},
		},
		"one key beside __typename": {
			variables: map[string]any{"v": map[string]any{"__typename": "Choice", "id": "1"}},
			want:      map[string]any{"v": map[string]any{"__typename": "Choice", "id": "1"}},
		},
		"no key": {
			variables: map[string]any{"v": map[string]any{}},
			wantErr:   "input: variable.v " + exactlyOneKey,
		},
		"only __typename": {
			variables: map[string]any{"v": map[string]any{"__typename": "Choice"}},
			wantErr:   "input: variable.v " + exactlyOneKey,
		},
		"two keys": {
			variables: map[string]any{"v": map[string]any{"name": "a", "id": "1"}},
			wantErr:   "input: variable.v " + exactlyOneKey,
		},
		"two keys, one null": {
			variables: map[string]any{"v": map[string]any{"name": "a", "id": nil}},
			wantErr:   "input: variable.v " + exactlyOneKey,
		},
		// The keys are counted before their values are coerced.
		"two keys with values of the wrong type": {
			variables: map[string]any{"v": map[string]any{"name": 456, "id": true}},
			wantErr:   "input: variable.v " + exactlyOneKey,
		},
		"null value": {
			variables: map[string]any{"v": map[string]any{"name": nil}},
			wantErr:   "input: variable.v.name cannot be null",
		},
		"nil pointer value": {
			variables: map[string]any{"v": map[string]*string{"name": nil}},
			wantErr:   "input: variable.v.name cannot be null",
		},
		"value of the wrong type": {
			variables: map[string]any{"v": map[string]any{"name": 456}},
			wantErr:   "input: variable.v.name cannot use int as String",
		},
		"unknown key": {
			variables: map[string]any{"v": map[string]any{"name": "a", "other": "b"}},
			wantErr:   "input: variable.v.other unknown field",
		},
		"list value with a null item": {
			variables: map[string]any{"v": map[string]any{"tags": []any{nil}}},
			want:      map[string]any{"v": map[string]any{"tags": []any{nil}}},
		},
		"nested one key": {
			variables: map[string]any{"v": map[string]any{"nested": map[string]any{"id": "1"}}},
			want:      map[string]any{"v": map[string]any{"nested": map[string]any{"id": "1"}}},
		},
		"nested null value": {
			variables: map[string]any{"v": map[string]any{"nested": map[string]any{"id": nil}}},
			wantErr:   "input: variable.v.nested.id cannot be null",
		},
		"null variable": {
			variables: map[string]any{"v": nil},
			want:      map[string]any{"v": nil},
		},
		"absent variable": {
			want: map[string]any{},
		},
		"default": {
			definition: `$v: Choice = {name: "a"}`,
			want:       map[string]any{"v": map[string]any{"name": "a"}},
		},
		"list": {
			definition: "$v: [Choice]",
			field:      "choices",
			variables:  map[string]any{"v": []any{map[string]any{"name": "a"}, nil}},
			want:       map[string]any{"v": []any{map[string]any{"name": "a"}, nil}},
		},
		"list item without a key": {
			definition: "$v: [Choice]",
			field:      "choices",
			variables:  map[string]any{"v": []any{map[string]any{"name": "a"}, map[string]any{}}},
			wantErr:    "input: variable.v[1] " + exactlyOneKey,
		},
		"object coerced to a list": {
			definition: "$v: [Choice]",
			field:      "choices",
			variables:  map[string]any{"v": map[string]any{"name": "a", "id": "1"}},
			wantErr:    "input: variable.v[0] " + exactlyOneKey,
		},
		"field of another input object": {
			definition: "$v: Wrapper",
			field:      "wrapper",
			variables:  map[string]any{"v": map[string]any{"choice": map[string]any{}}},
			wantErr:    "input: variable.v.choice " + exactlyOneKey,
		},
		// The rule is for the OneOf input object only, not for the object that holds it.
		"null fields of another input object": {
			definition: "$v: Wrapper",
			field:      "wrapper",
			variables:  map[string]any{"v": map[string]any{"choice": nil, "choices": nil}},
			want:       map[string]any{"v": map[string]any{"choice": nil, "choices": nil}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			definition, field := "$v: Choice", "choice"
			if tc.definition != "" {
				definition = tc.definition
			}
			if tc.field != "" {
				field = tc.field
			}
			q := gqlparser.MustLoadQueryWithRules(
				schema,
				"query("+definition+") { "+field+"(value: $v) }",
				rules.NewDefaultRules(),
			)
			vars, err := validator.VariableValues(schema, q.Operations.ForName(""), tc.variables)
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, vars)
		})
	}
}

func mustReadFile(name string) string {
	src, err := os.ReadFile(name)
	if err != nil {
		panic(err)
	}

	return string(src)
}
