package parser_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/parser/testrunner"
)

func TestSchemaDocument(t *testing.T) {
	testrunner.Test(t, "schema_test.yml", func(t *testing.T, input string) testrunner.Spec {
		doc, err := parser.ParseSchema(&ast.Source{Input: input, Name: "spec"})
		if err != nil {
			return testrunner.Spec{
				Error: func() *testrunner.SpecError {
					target := &testrunner.SpecError{}
					_ = errors.As(err, &target.Error)
					return target
				}(),
				AST: ast.Dump(doc),
			}
		}
		return testrunner.Spec{
			AST: ast.Dump(doc),
		}
	})
}

func TestBlockStringDescriptionIndentation(t *testing.T) {
	// The indentation of the first line of a block string is part of the value:
	// it is the text right after the opening quotes. BlockStringValue() only
	// removes the common indentation of the lines after it.
	doc, err := parser.ParseSchema(&ast.Source{Input: `"""Root operation.
    Indented continuation.
"""
type Query {
  """The user
      by id"""
  user: String
}`})
	require.NoError(t, err)
	query := doc.Definitions.ForName("Query")
	require.NotNil(t, query)
	require.Equal(t, "Root operation.\nIndented continuation.", query.Description)
	require.Equal(t, "The user\nby id", query.Fields.ForName("user").Description)
}

func TestFieldPositionWithBlockStringDescription(t *testing.T) {
	schema, parseErr := parser.ParseSchema(&ast.Source{
		Input: `type Query {
					"""
					multi
					line
					"""
					myField: String
				}`,
	})
	assert.NoError(t, parseErr)
	field := schema.Definitions.ForName("Query").Fields.ForName("myField")
	assert.Equal(t, 6, field.Position.Line)
	assert.Equal(t, 6, field.Position.Column)
}

func TestArgumentPositionWithBlockStringDescription(t *testing.T) {
	schema, parseErr := parser.ParseSchema(&ast.Source{
		Input: `type Query {
					myField(
						"""
						multi
						line
						"""
						myArg: String
					): String
				}`,
	})
	assert.NoError(t, parseErr)
	arg := schema.Definitions.ForName("Query").Fields.ForName("myField").Arguments.ForName("myArg")
	assert.Equal(t, 7, arg.Position.Line)
	assert.Greater(t, arg.Position.Column, 0)
}

func TestInputValuePositionWithBlockStringDescription(t *testing.T) {
	schema, parseErr := parser.ParseSchema(&ast.Source{
		Input: `input MyInput {
					"""
					multi
					line
					"""
					myField: String
				}`,
	})
	assert.NoError(t, parseErr)
	field := schema.Definitions.ForName("MyInput").Fields.ForName("myField")
	assert.Equal(t, 6, field.Position.Line)
	assert.Greater(t, field.Position.Column, 0)
}

func TestEnumValuePositionWithBlockStringDescription(t *testing.T) {
	schema, parseErr := parser.ParseSchema(&ast.Source{
		Input: `enum MyEnum {
					"""
					multi
					line
					"""
					MY_VALUE
				}`,
	})
	assert.NoError(t, parseErr)
	val := schema.Definitions.ForName("MyEnum").EnumValues.ForName("MY_VALUE")
	assert.Equal(t, 6, val.Position.Line)
	assert.Greater(t, val.Position.Column, 0)
}

func TestTypePosition(t *testing.T) {
	t.Run("type line number with no bang", func(t *testing.T) {
		schema, parseErr := parser.ParseSchema(&ast.Source{
			Input: `type query {
						me: User
					}
			`,
		})
		assert.NoError(t, parseErr)
		assert.Equal(
			t,
			2,
			schema.Definitions.ForName("query").Fields.ForName("me").Type.Position.Line,
		)
	})
	t.Run("type line number with bang", func(t *testing.T) {
		schema, parseErr := parser.ParseSchema(&ast.Source{
			Input: `type query {
						me: User!
					}
			`,
		})
		assert.NoError(t, parseErr)
		assert.Equal(
			t,
			2,
			schema.Definitions.ForName("query").Fields.ForName("me").Type.Position.Line,
		)
	})
	t.Run("type line number with comments", func(t *testing.T) {
		schema, parseErr := parser.ParseSchema(&ast.Source{
			Input: `type query {
            # comment
						me: User
					}
			`,
		})
		assert.NoError(t, parseErr)
		assert.Equal(
			t,
			3,
			schema.Definitions.ForName("query").Fields.ForName("me").Type.Position.Line,
		)
	})
	t.Run("type column numbers", func(t *testing.T) {
		// Each level of the type, outermost first, as type@line:column.
		cases := map[string]struct {
			typ  string
			want string
		}{
			"named":          {typ: "Int", want: "Int@1:17"},
			"non-null named": {typ: "Int!", want: "Int!@1:17"},
			"list":           {typ: "[Int]", want: "[Int]@1:17 Int@1:18"},
			"non-null list":  {typ: "[Int]!", want: "[Int]!@1:17 Int@1:18"},
			"nested list": {
				typ:  "[[Int!]]!",
				want: "[[Int!]]!@1:17 [Int!]@1:18 Int!@1:19",
			},
		}
		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				schema, parseErr := parser.ParseSchema(&ast.Source{
					Input: "type Query { f: " + tc.typ + " }",
				})
				require.NoError(t, parseErr)

				var levels []string
				typ := schema.Definitions.ForName("Query").Fields.ForName("f").Type
				for ; typ != nil; typ = typ.Elem {
					levels = append(
						levels,
						fmt.Sprintf("%s@%d:%d", typ, typ.Position.Line, typ.Position.Column),
					)
				}
				assert.Equal(t, tc.want, strings.Join(levels, " "))
			})
		}
	})
}
