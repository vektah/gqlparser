package validator_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/formatter"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/parser/testrunner"
	"github.com/vektah/gqlparser/v2/validator"
)

func TestLoadSchema(t *testing.T) {
	t.Run("prelude", func(t *testing.T) {
		s, err := validator.LoadSchema(validator.Prelude)
		require.NoError(t, err)

		boolDef := s.Types["Boolean"]
		require.Equal(t, "Boolean", boolDef.Name)
		require.Equal(t, ast.Scalar, boolDef.Kind)
		require.Equal(
			t,
			"The `Boolean` scalar type represents `true` or `false`.",
			boolDef.Description,
		)

		deferDef := s.Directives["defer"]
		require.Equal(t, "defer", deferDef.Name, "@defer exists.")
		require.Equal(t, "if", deferDef.Arguments[0].Name, "@defer has \"if\" argument.")
		require.Equal(t, "label", deferDef.Arguments[1].Name, "@defer has \"label\" argument.")
	})
	t.Run("swapi", func(t *testing.T) {
		file, err := os.ReadFile("testdata/swapi.graphql")
		require.NoError(t, err)
		s, err := validator.LoadSchema(
			validator.Prelude,
			&ast.Source{Input: string(file), Name: "TestLoadSchema"},
		)
		require.NoError(t, err)

		require.Equal(t, "Query", s.Query.Name)
		require.Equal(t, "hero", s.Query.Fields[0].Name)

		require.Equal(t, "Human", s.Types["Human"].Name)

		require.Equal(t, "Subscription", s.Subscription.Name)
		require.Equal(t, "reviewAdded", s.Subscription.Fields[0].Name)

		possibleCharacters := s.GetPossibleTypes(s.Types["Character"])
		require.Len(t, possibleCharacters, 2)
		require.Equal(t, "Human", possibleCharacters[0].Name)
		require.Equal(t, "Droid", possibleCharacters[1].Name)

		implements := s.GetImplements(s.Types["Droid"])
		require.Len(t, implements, 2)
		require.Equal(t, "Character", implements[0].Name)    // interface
		require.Equal(t, "SearchResult", implements[1].Name) // union
	})

	t.Run("default root operation type names", func(t *testing.T) {
		file, err := os.ReadFile("testdata/default_root_operation_type_names.graphql")
		require.NoError(t, err)
		s, err := validator.LoadSchema(
			validator.Prelude,
			&ast.Source{Input: string(file), Name: "TestLoadSchema"},
		)
		require.NoError(t, err)

		require.Nil(t, s.Mutation)
		require.Nil(t, s.Subscription)

		require.Equal(t, "Mutation", s.Types["Mutation"].Name)
		require.Equal(t, "Subscription", s.Types["Subscription"].Name)
	})

	t.Run("type extensions", func(t *testing.T) {
		file, err := os.ReadFile("testdata/extensions.graphql")
		require.NoError(t, err)
		s, err := validator.LoadSchema(
			validator.Prelude,
			&ast.Source{Input: string(file), Name: "TestLoadSchema"},
		)
		require.NoError(t, err)

		require.Equal(t, "Subscription", s.Subscription.Name)
		require.Equal(t, "dogEvents", s.Subscription.Fields[0].Name)

		require.Len(t, s.SchemaDirectives, 1)
		require.Equal(t, "exampleOnSchemaDirective", s.SchemaDirectives[0].Name)
		require.Len(t, s.SchemaDirectives[0].Arguments, 1)
		require.Equal(t, "name", s.SchemaDirectives[0].Arguments[0].Name)
		require.Equal(t, "foo", s.SchemaDirectives[0].Arguments[0].Value.Raw)

		require.Equal(t, "owner", s.Types["Dog"].Fields[1].Name)

		directives := s.Types["Person"].Directives
		require.Len(t, directives, 2)
		wantArgs := []string{"sushi", "tempura"}
		for i, directive := range directives {
			require.Equal(t, "favorite", directive.Name)
			require.True(t, directive.Definition.IsRepeatable)
			for _, arg := range directive.Arguments {
				require.Equal(t, wantArgs[i], arg.Value.Raw)
			}
		}
	})

	t.Run("interfaces", func(t *testing.T) {
		file, err := os.ReadFile("testdata/interfaces.graphql")
		require.NoError(t, err)
		s, err := validator.LoadSchema(
			validator.Prelude,
			&ast.Source{Input: string(file), Name: "interfaces"},
		)
		require.NoError(t, err)

		implements := s.GetImplements(s.Types["Canine"])
		require.Len(t, implements, 1)
		require.Equal(t, "Mammal", implements[0].Name)

		possibleTypes := s.GetPossibleTypes(s.Types["Mammal"])
		require.Len(t, possibleTypes, 1)
		require.Equal(t, "Canine", possibleTypes[0].Name)
	})

	testrunner.Test(t, "./schema_test.yml", func(t *testing.T, input string) testrunner.Spec {
		_, err := validator.LoadSchema(validator.Prelude, &ast.Source{Input: input})
		if err != nil {
			return testrunner.Spec{
				Error: func() *testrunner.SpecError {
					target := &testrunner.SpecError{}
					_ = errors.As(err, &target.Error)
					return target
				}(),
			}
		}
		return testrunner.Spec{}
	})
}

// schema_test.yml compares messages and locations only. An invalid default is reported by the
// rule that checks operations, so this checks that its error still names the schema file.
func TestLoadSchemaInvalidDefaultValueNamesTheSource(t *testing.T) {
	_, err := validator.LoadSchema(
		validator.Prelude,
		&ast.Source{
			Name:  "schema.graphql",
			Input: "enum Foo { BAR }\ninput Bar { value: Foo = BAZ }",
		},
	)

	require.EqualError(
		t,
		err,
		`schema.graphql:2:26: Bar.value has invalid default value: Value "BAZ" does not exist`+
			` in "Foo" enum. Did you mean the enum value "BAR"?`,
	)
}

// Checking a default value must not change it: the schema is shared by everything that later
// reads it, and an annotation left on a default would describe a walk that never happened.
func TestLoadSchemaDoesNotAnnotateDefaultValues(t *testing.T) {
	s, err := validator.LoadSchema(validator.Prelude, &ast.Source{Input: `
		enum Foo { BAR }
		input P { foos: [Foo!] = [BAR], p: P = {foos: []} }
		directive @d(p: P = {foos: [BAR]}) on FIELD_DEFINITION
		type Query { f(p: P = {foos: [BAR], p: {}}, i: [[Int]] = [[1]]): Int @d }
	`})
	require.NoError(t, err)

	defaults := []*ast.Value{s.Directives["d"].Arguments.ForName("p").DefaultValue}
	for _, field := range s.Types["P"].Fields {
		defaults = append(defaults, field.DefaultValue)
	}
	for _, arg := range s.Query.Fields.ForName("f").Arguments {
		defaults = append(defaults, arg.DefaultValue)
	}
	for _, value := range defaults {
		requireUnannotated(t, value)
	}
}

// requireUnannotated fails unless value and every value inside it carry none of the fields
// that validating an operation fills in.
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

func TestSchemaDescription(t *testing.T) {
	s, err := validator.LoadSchema(
		validator.Prelude,
		&ast.Source{Name: "graph/schema.graphqls", Input: `
	"""
	A simple GraphQL schema which is well described.
	"""
	schema {
		query: Query
	}

	type Query {
		entity: String
	}
	`, BuiltIn: false},
	)
	require.NoError(t, err)
	want := "A simple GraphQL schema which is well described."
	require.Equal(t, want, s.Description)
}

func TestSchemaDescriptionWithQuotesAtEnd(t *testing.T) {
	t.Run("quote followed by space before closing delimiter", func(t *testing.T) {
		schema, err := validator.LoadSchema(validator.Prelude, &ast.Source{Name: "test", Input: `
		"""This is a "test" """
		type Query {
		  field: String
		}
		`, BuiltIn: false})
		require.NoError(t, err)
		require.Equal(t, `This is a "test" `, schema.Types["Query"].Description)
	})

	t.Run("quote followed by newline before closing delimiter", func(t *testing.T) {
		schema, err := validator.LoadSchema(validator.Prelude, &ast.Source{Name: "test", Input: `
		"""This is a "test"
		"""
		type Query {
		  field: String
		}
		`, BuiltIn: false})
		require.NoError(t, err)
		require.Equal(t, `This is a "test"`, schema.Types["Query"].Description)
	})

	t.Run("quote directly before closing delimiter is rejected", func(t *testing.T) {
		// The block string closes at the first """, so the fourth quote starts
		// an unterminated string, as in the spec and graphql-js.
		_, err := validator.LoadSchema(
			validator.Prelude,
			&ast.Source{Name: "test", Input: `"""This is a "test""""
type Query {
  field: String
}
`, BuiltIn: false},
		)
		require.Error(t, err)
		require.Contains(t, err.Error(), "test:1:23")
	})
}

func TestUnionDuplicateMemberFallbackPosition(t *testing.T) {
	// When a union definition has no per-member TypePositions (e.g. it was built
	// programmatically rather than parsed), duplicate detection falls back to the
	// definition's own position instead of risking a misaligned member position.
	// Simulate that by parsing a valid schema and clearing the positions.
	sd, err := parser.ParseSchemas(
		validator.Prelude,
		&ast.Source{Name: "t", Input: "union Foo = Bar | Bar\ntype Bar { id: ID }\n"},
	)
	require.NoError(t, err)
	for _, def := range sd.Definitions {
		if def.Name == "Foo" {
			def.TypePositions = nil
		}
	}

	_, err = validator.ValidateSchemaDocument(sd)
	require.Error(t, err)

	var gerr *gqlerror.Error
	require.ErrorAs(t, err, &gerr)
	require.Contains(t, gerr.Message, "Union type Foo can only include type Bar once.")
	// Falls back to the union definition's own position (line 1, column 7), not a
	// member position.
	require.Len(t, gerr.Locations, 1)
	require.Equal(t, 1, gerr.Locations[0].Line)
	require.Equal(t, 7, gerr.Locations[0].Column)
}

func TestRepeatedInputFieldWithoutValue(t *testing.T) {
	// A built (unparsed) value may have a nil field Value; repeats must still be
	// found by name.
	sd, err := parser.ParseSchemas(
		validator.Prelude,
		&ast.Source{
			Name:  "t",
			Input: "input P { a: Int }\ntype Query { f(p: P = {a: 1, a: 2}): Int }\n",
		},
	)
	require.NoError(t, err)
	for _, def := range sd.Definitions {
		if def.Name == "Query" {
			def.Fields[0].Arguments[0].DefaultValue.Children[0].Value = nil
		}
	}

	_, err = validator.ValidateSchemaDocument(sd)
	require.Error(t, err)

	var gerr *gqlerror.Error
	require.ErrorAs(t, err, &gerr)
	require.Equal(t, `There can be only one input field named "a".`, gerr.Message)
	require.Len(t, gerr.Locations, 1)
	require.Equal(t, 2, gerr.Locations[0].Line)
	require.Equal(t, 30, gerr.Locations[0].Column)
}

func TestRedeclareBuiltinDirectives(t *testing.T) {
	// Every directive the prelude declares may be declared again by a schema, so
	// adding one to the prelude must not make existing schemas that declare it
	// fail to load.
	for _, dir := range validator.PreludeDocument().Directives {
		t.Run(dir.Name, func(t *testing.T) {
			var sdl strings.Builder
			formatter.NewFormatter(&sdl, formatter.WithBuiltin()).
				FormatSchemaDocument(&ast.SchemaDocument{
					Directives: ast.DirectiveDefinitionList{dir},
				})
			redeclared := &ast.Source{Name: "redeclared.graphql", Input: sdl.String()}

			s, err := validator.LoadSchema(validator.Prelude, redeclared)
			require.NoError(t, err)
			require.Equal(t, redeclared, s.Directives[dir.Name].Position.Src,
				"the later declaration replaces the prelude's")
		})
	}

	t.Run("non-builtin directives cannot be redeclared", func(t *testing.T) {
		_, err := validator.LoadSchema(&ast.Source{
			Name:  "redeclared.graphql",
			Input: "directive @foo on FIELD\ndirective @foo on FIELD\n",
		})
		require.EqualError(t, err, "redeclared.graphql:2:12: Cannot redeclare directive foo.")
	})
}
