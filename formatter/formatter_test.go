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

// A description is read back as it was written, whatever it holds: the value
// of a block string drops blank first and last lines and shared indentation.
func TestFormatter_DescriptionSurvivesReparse(t *testing.T) {
	descriptions := []string{
		"plain",
		"two\nlines",
		"a blank line\n\nin the middle",
		"indented\n  after the first line",
		"  indented",
		"\tindented with a tab",
		"  every line\n  indented",
		"  indented\n\n  around a blank line",
		"ends with a line break\n",
		"\nstarts with a line break",
		"ends with a blank line\n  ",
		" ",
		"carriage\rreturn",
		"windows\r\nline break",
		"bell\a",
		`quotes """ inside`,
		`backslash \ and \n`,
		"trailing spaces  ",
	}

	for _, optionSet := range optionSets {
		if optionSet.name == "no_description" {
			continue
		}
		t.Run(optionSet.name, func(t *testing.T) {
			for _, description := range descriptions {
				doc := &ast.SchemaDocument{Definitions: ast.DefinitionList{{
					Kind:        ast.Object,
					Name:        "Query",
					Description: description,
					Fields: ast.FieldList{{
						Name:        "field",
						Description: description,
						Type:        ast.NamedType("String", nil),
						Arguments: ast.ArgumentDefinitionList{{
							Name:        "arg",
							Description: description,
							Type:        ast.NamedType("String", nil),
						}},
					}},
				}}}

				var buf bytes.Buffer
				formatter.NewFormatter(&buf, optionSet.opts...).FormatSchemaDocument(doc)

				reparsed, gqlErr := parser.ParseSchema(&ast.Source{Input: buf.String()})
				if gqlErr != nil {
					t.Fatalf("%q: %v\n%s", description, gqlErr, buf.String())
				}
				def := reparsed.Definitions.ForName("Query")
				field := def.Fields.ForName("field")
				assert.Equal(t, description, def.Description, "type")
				assert.Equal(t, description, field.Description, "field")
				assert.Equal(t, description, field.Arguments.ForName("arg").Description, "argument")
			}
		})
	}
}
