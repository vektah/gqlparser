package formatter_test

import (
	"bytes"
	"flag"
	"os"
	"path"
	"path/filepath"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/formatter"
	"github.com/vektah/gqlparser/v2/parser"
)

var update = flag.Bool("u", false, "update golden files")

var optionSets = []struct {
	name string
	opts []formatter.FormatterOption
}{
	{"default", nil},
	{"spaceIndent", []formatter.FormatterOption{formatter.WithIndent(" ")}},
	{"comments", []formatter.FormatterOption{formatter.WithComments()}},
	{"no_description", []formatter.FormatterOption{formatter.WithoutDescription()}},
	{"compacted", []formatter.FormatterOption{formatter.WithCompacted()}},
	{"builtin", []formatter.FormatterOption{formatter.WithBuiltin()}},
	{
		"non_introspection_builtin",
		[]formatter.FormatterOption{formatter.WithNonIntrospectionBuiltin()},
	},
}

func TestFormatter_FormatSchema(t *testing.T) {
	const testSourceDir = "./testdata/source/schema"
	const testBaselineDir = "./testdata/baseline/FormatSchema"

	for _, optionSet := range optionSets {
		testBaselineDir := filepath.Join(testBaselineDir, optionSet.name)
		opts := optionSet.opts
		t.Run(optionSet.name, func(t *testing.T) {
			executeGoldenTesting(t, &goldenConfig{
				SourceDir: testSourceDir,
				BaselineFileName: func(_ *goldenConfig, f os.DirEntry) string {
					return path.Join(testBaselineDir, f.Name())
				},
				Run: func(t *testing.T, _ *goldenConfig, f os.DirEntry) []byte {
					// load stuff
					schema, gqlErr := gqlparser.LoadSchema(&ast.Source{
						Name:  f.Name(),
						Input: mustReadFile(path.Join(testSourceDir, f.Name())),
					})
					if gqlErr != nil {
						t.Fatal(gqlErr)
					}

					// exec format
					var buf bytes.Buffer
					formatter.NewFormatter(&buf, opts...).FormatSchema(schema)

					// validity check
					source := &ast.Source{
						Name:  f.Name(),
						Input: buf.String(),
					}

					var reloaded *ast.Schema
					switch optionSet.name {
					case "builtin", "non_introspection_builtin":
						_, gqlErr = parser.ParseSchema(source)
					default:
						reloaded, gqlErr = gqlparser.LoadSchema(source)
					}

					if gqlErr != nil {
						t.Log(buf.String())
						t.Fatal(gqlErr)
					}

					// stability check: formatting the output changes nothing. The
					// builtin output cannot be loaded again, as it redefines the prelude.
					if reloaded != nil {
						var again bytes.Buffer
						formatter.NewFormatter(&again, opts...).FormatSchema(reloaded)
						assert.Equal(
							t,
							buf.String(),
							again.String(),
							"formatting the output again changed it",
						)
					}

					return buf.Bytes()
				},
			})
		})
	}
}

func TestFormatter_FormatSchemaDocument(t *testing.T) {
	const testSourceDir = "./testdata/source/schema"
	const testBaselineDir = "./testdata/baseline/FormatSchemaDocument"

	for _, optionSet := range optionSets {
		testBaselineDir := filepath.Join(testBaselineDir, optionSet.name)
		opts := optionSet.opts
		t.Run(optionSet.name, func(t *testing.T) {
			executeGoldenTesting(t, &goldenConfig{
				SourceDir: testSourceDir,
				BaselineFileName: func(_ *goldenConfig, f os.DirEntry) string {
					return path.Join(testBaselineDir, f.Name())
				},
				Run: func(t *testing.T, _ *goldenConfig, f os.DirEntry) []byte {
					// load stuff
					doc, gqlErr := parser.ParseSchema(&ast.Source{
						Name:  f.Name(),
						Input: mustReadFile(path.Join(testSourceDir, f.Name())),
					})
					if gqlErr != nil {
						t.Fatal(gqlErr)
					}

					// exec format
					var buf bytes.Buffer
					formatter.NewFormatter(&buf, opts...).FormatSchemaDocument(doc)

					// validity check
					reparsed, gqlErr := parser.ParseSchema(&ast.Source{
						Name:  f.Name(),
						Input: buf.String(),
					})
					if gqlErr != nil {
						t.Log(buf.String())
						t.Fatal(gqlErr)
					}

					// stability check: formatting the output changes nothing
					var again bytes.Buffer
					formatter.NewFormatter(&again, opts...).FormatSchemaDocument(reparsed)
					assert.Equal(
						t,
						buf.String(),
						again.String(),
						"formatting the output again changed it",
					)

					return buf.Bytes()
				},
			})
		})
	}
}

func TestFormatter_FormatQueryDocument(t *testing.T) {
	const testSourceDir = "./testdata/source/query"
	const testBaselineDir = "./testdata/baseline/FormatQueryDocument"

	for _, optionSet := range optionSets {
		testBaselineDir := filepath.Join(testBaselineDir, optionSet.name)
		opts := optionSet.opts
		t.Run(optionSet.name, func(t *testing.T) {
			executeGoldenTesting(t, &goldenConfig{
				SourceDir: testSourceDir,
				BaselineFileName: func(_ *goldenConfig, f os.DirEntry) string {
					return path.Join(testBaselineDir, f.Name())
				},
				Run: func(t *testing.T, _ *goldenConfig, f os.DirEntry) []byte {
					// load stuff
					doc, gqlErr := parser.ParseQuery(&ast.Source{
						Name:  f.Name(),
						Input: mustReadFile(path.Join(testSourceDir, f.Name())),
					})
					if gqlErr != nil {
						t.Fatal(gqlErr)
					}

					// exec format
					var buf bytes.Buffer
					formatter.NewFormatter(&buf, opts...).FormatQueryDocument(doc)

					// validity check
					reparsed, gqlErr := parser.ParseQuery(&ast.Source{
						Name:  f.Name(),
						Input: buf.String(),
					})
					if gqlErr != nil {
						t.Log(buf.String())
						t.Fatal(gqlErr)
					}

					// stability check: formatting the output changes nothing
					var again bytes.Buffer
					formatter.NewFormatter(&again, opts...).FormatQueryDocument(reparsed)
					assert.Equal(
						t,
						buf.String(),
						again.String(),
						"formatting the output again changed it",
					)

					return buf.Bytes()
				},
			})
		})
	}
}

type goldenConfig struct {
	SourceDir        string
	IsTarget         func(f os.FileInfo) bool
	BaselineFileName func(cfg *goldenConfig, f os.DirEntry) string
	Run              func(t *testing.T, cfg *goldenConfig, f os.DirEntry) []byte
}

func executeGoldenTesting(t *testing.T, cfg *goldenConfig) {
	t.Helper()

	if cfg.IsTarget == nil {
		cfg.IsTarget = func(f os.FileInfo) bool {
			return !f.IsDir()
		}
	}
	if cfg.BaselineFileName == nil {
		t.Fatal("BaselineFileName function is required")
	}
	if cfg.Run == nil {
		t.Fatal("Run function is required")
	}

	fs, err := os.ReadDir(cfg.SourceDir)
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range fs {
		if f.IsDir() {
			continue
		}

		t.Run(f.Name(), func(t *testing.T) {
			result := cfg.Run(t, cfg, f)

			expectedFilePath := cfg.BaselineFileName(cfg, f)

			if *update {
				err := os.Remove(expectedFilePath)
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}

			expected, err := os.ReadFile(expectedFilePath)
			if os.IsNotExist(err) {
				err = os.MkdirAll(path.Dir(expectedFilePath), 0o755)
				if err != nil {
					t.Fatal(err)
				}
				err = os.WriteFile(expectedFilePath, result, 0o444)
				if err != nil {
					t.Fatal(err)
				}
				return
			} else if err != nil {
				t.Fatal(err)
			}

			if bytes.Equal(expected, result) {
				return
			}

			if utf8.Valid(expected) {
				assert.Equalf(
					t,
					string(expected),
					string(result),
					"if you want to accept new result. use -u option",
				)
			}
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

// A description is read back as it was written, whatever it holds, from every
// place a description can go: the value of a block string drops blank first
// and last lines and shared indentation, so a description a block string
// cannot hold is written as a quoted string. Invalid UTF-8 has no spelling in
// GraphQL and comes back as U+FFFD.
func TestFormatter_DescriptionSurvivesReparse(t *testing.T) {
	replacement := string(utf8.RuneError)
	// want is the description read back; empty means the description itself.
	cases := map[string]struct {
		description string
		want        string
	}{
		"plain":                 {description: "plain"},
		"two lines":             {description: "two\nlines"},
		"blank middle line":     {description: "a blank line\n\nin the middle"},
		"spaces middle line":    {description: "a\n   \nb"},
		"indented second line":  {description: "indented\n  after the first line"},
		"indented":              {description: "  indented"},
		"indented with a tab":   {description: "\tindented with a tab"},
		"every line indented":   {description: "  every line\n  indented"},
		"indented around blank": {description: "  indented\n\n  around a blank line"},
		"trailing line break":   {description: "ends with a line break\n"},
		"leading line break":    {description: "\nstarts with a line break"},
		"trailing blank line":   {description: "ends with a blank line\n  "},
		"only a space":          {description: " "},
		"carriage return":       {description: "carriage\rreturn"},
		"windows line break":    {description: "windows\r\nline break"},
		"bell":                  {description: "bell\a"},
		"delete":                {description: "delete\x7f"},
		"triple quotes":         {description: `quotes """ inside`},
		"triple quotes alone":   {description: "a\n\"\"\""},
		"backslashes":           {description: `backslash \ and \n`},
		"trailing backslash":    {description: `ends with \`},
		"trailing quote":        {description: `ends with "`},
		"trailing spaces":       {description: "trailing spaces  "},
		"invalid UTF-8":         {description: "bad \xff", want: "bad " + replacement},
		"invalid UTF-8 indent":  {description: "  \xff", want: "  " + replacement},
	}

	for _, optionSet := range optionSets {
		if optionSet.name == "no_description" {
			continue
		}
		for name, tc := range cases {
			t.Run(optionSet.name+"/"+name, func(t *testing.T) {
				d := tc.description
				want := tc.want
				if want == "" {
					want = d
				}

				schemaDoc := &ast.SchemaDocument{
					Schema: ast.SchemaDefinitionList{{
						Description: d,
						OperationTypes: ast.OperationTypeDefinitionList{{
							Operation: ast.Query,
							Type:      "Query",
						}},
					}},
					Directives: ast.DirectiveDefinitionList{{
						Description: d,
						Name:        "tag",
						Arguments: ast.ArgumentDefinitionList{{
							Name:        "arg",
							Description: d,
							Type:        ast.NamedType("String", nil),
						}},
						Locations: []ast.DirectiveLocation{ast.LocationFieldDefinition},
					}},
					Definitions: ast.DefinitionList{
						{
							Kind:        ast.Object,
							Name:        "Query",
							Description: d,
							Fields: ast.FieldList{{
								Name:        "field",
								Description: d,
								Type:        ast.NamedType("String", nil),
								Arguments: ast.ArgumentDefinitionList{{
									Name:        "arg",
									Description: d,
									Type:        ast.NamedType("String", nil),
								}},
							}},
						},
						{
							Kind:        ast.Enum,
							Name:        "Color",
							Description: d,
							EnumValues: ast.EnumValueList{{
								Name:        "RED",
								Description: d,
							}},
						},
					},
				}
				queryDoc := &ast.QueryDocument{
					Operations: ast.OperationList{{
						Operation:   ast.Query,
						Name:        "Q",
						Description: d,
						VariableDefinitions: ast.VariableDefinitionList{{
							Variable:    "v",
							Description: d,
							Type:        ast.NamedType("String", nil),
						}},
						SelectionSet: ast.SelectionSet{&ast.Field{Name: "field"}},
					}},
					Fragments: ast.FragmentDefinitionList{{
						Name:          "F",
						Description:   d,
						TypeCondition: "Query",
						SelectionSet:  ast.SelectionSet{&ast.Field{Name: "field"}},
					}},
				}

				opts := optionSet.opts
				var schemaBuf, queryBuf bytes.Buffer
				formatter.NewFormatter(&schemaBuf, opts...).FormatSchemaDocument(schemaDoc)
				formatter.NewFormatter(&queryBuf, opts...).FormatQueryDocument(queryDoc)

				schema, gqlErr := parser.ParseSchema(&ast.Source{Input: schemaBuf.String()})
				if gqlErr != nil {
					t.Fatalf("%v\n%s", gqlErr, schemaBuf.String())
				}
				query, gqlErr := parser.ParseQuery(&ast.Source{Input: queryBuf.String()})
				if gqlErr != nil {
					t.Fatalf("%v\n%s", gqlErr, queryBuf.String())
				}

				// FormatSchema writes the schema description on a path of its
				// own, so the description has to survive that path too.
				loaded, gqlErr := gqlparser.LoadSchema(&ast.Source{Input: schemaBuf.String()})
				if gqlErr != nil {
					t.Fatalf("%v\n%s", gqlErr, schemaBuf.String())
				}
				var loadedBuf bytes.Buffer
				formatter.NewFormatter(&loadedBuf, opts...).FormatSchema(loaded)
				reloaded, gqlErr := parser.ParseSchema(&ast.Source{Input: loadedBuf.String()})
				if gqlErr != nil {
					t.Fatalf("%v\n%s", gqlErr, loadedBuf.String())
				}

				directive := schema.Directives.ForName("tag")
				object := schema.Definitions.ForName("Query")
				field := object.Fields.ForName("field")
				enum := schema.Definitions.ForName("Color")
				operation := query.Operations.ForName("Q")
				got := map[string]string{
					"schema":             schema.Schema[0].Description,
					"loaded schema":      reloaded.Schema[0].Description,
					"directive":          directive.Description,
					"directive argument": directive.Arguments.ForName("arg").Description,
					"object":             object.Description,
					"field":              field.Description,
					"field argument":     field.Arguments.ForName("arg").Description,
					"enum":               enum.Description,
					"enum value":         enum.EnumValues.ForName("RED").Description,
					"operation":          operation.Description,
					"variable":           operation.VariableDefinitions.ForName("v").Description,
					"fragment":           query.Fragments.ForName("F").Description,
				}
				for place, description := range got {
					assert.Equal(t, want, description, place)
				}
			})
		}
	}
}
