package proptest

import (
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

// literalArgs are arguments of each shape the literal generator aims at.
var literalArgs = []struct{ name, typ string }{
	{"i", "Int"},
	{"fl", "Float"},
	{"id", "ID"},
	{"s", "String"},
	{"b", "Boolean"},
	{"e", "Foo"},
	{"j", "Json"},
	{"li", "[Int]"},
	{"lli", "[[Int!]]"},
	{"lid", "[ID!]"},
	{"p", "P"},
	{"lp", "[P]"},
}

const literalTypes = `
	enum Foo { BAR BAZ }
	scalar Json
	input P { x: Int, ids: [ID], fl: Float, e: Foo, p: P }
`

// TestAcceptedArgumentLiteralsConvert checks that an argument literal ValuesOfCorrectType
// accepts can be converted by Field.TryArgumentMap.
//
// ast.Value.Value converts integers to int64 and floats to float64, and Field.ArgumentMap
// panics when it cannot, so a literal validation lets through but the conversion rejects turns
// a request that passed validation into a panic during execution. GraphQL itself accepts an ID
// or Float literal of any size, which is why the rule has to know about the conversion's
// limits rather than only the spec's.
func TestAcceptedArgumentLiteralsConvert(t *testing.T) {
	var args []string
	for _, arg := range literalArgs {
		args = append(args, arg.name+": "+arg.typ)
	}
	// The arguments have no defaults, so TryArgumentMap converts only what a document supplies.
	schema := gqlparser.MustLoadSchema(&ast.Source{
		Name:  "property.graphqls",
		Input: literalTypes + "type Query { f(" + strings.Join(args, ", ") + "): Int }",
	})
	only := rules.NewRules(rules.ValuesOfCorrectTypeRule)

	rapid.Check(t, func(t *rapid.T) {
		arg := rapid.SampledFrom(literalArgs).Draw(t, "arg")
		src := "{ f(" + arg.name + ": " + genLiteral(3).Draw(t, "literal") + ") }"
		doc := parseOrSkip(t, src)

		if errs := validator.ValidateWithRules(schema, doc, only); len(errs) > 0 {
			return
		}
		field := doc.Operations[0].SelectionSet[0].(*ast.Field)
		if _, err := field.TryArgumentMap(nil); err != nil {
			t.Fatalf("%s passed ValuesOfCorrectType but does not convert: %s", src, err)
		}
	})
}

// TestAcceptedDefaultLiteralsConvert checks the same for schema defaults, which
// Field.ArgumentMap converts whenever a document leaves the argument out.
func TestAcceptedDefaultLiteralsConvert(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		arg := rapid.SampledFrom(literalArgs).Draw(t, "arg")
		def := genLiteral(3).Draw(t, "default")
		sdl := literalTypes + "type Query { f(" + arg.name + ": " + arg.typ + " = " + def + "): Int }"

		schema, err := gqlparser.LoadSchema(&ast.Source{Name: "property.graphqls", Input: sdl})
		if err != nil {
			return
		}
		doc := parseOrSkip(t, "{ f }")
		if errs := validator.ValidateWithRules(schema, doc, nil); len(errs) > 0 {
			t.Fatalf("{ f } does not validate against\n%s\n%s", sdl, errs)
		}
		field := doc.Operations[0].SelectionSet[0].(*ast.Field)
		if _, err := field.TryArgumentMap(nil); err != nil {
			t.Fatalf("default %s for %s loaded but does not convert: %s", def, arg.typ, err)
		}
	})
}

// genLiteral draws constant literals of every kind, nested up to depth, with numbers weighted
// toward the edges of int32, int64 and float64 where validation and conversion can disagree.
// Most literals do not fit the type they are given for; the properties only constrain the ones
// that pass validation.
func genLiteral(depth int) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		kinds := []string{"int", "float", "string", "enum", "boolean", "null"}
		if depth > 0 {
			kinds = append(kinds, "list", "object")
		}
		switch rapid.SampledFrom(kinds).Draw(t, "kind") {
		case "int":
			return genIntLiteral().Draw(t, "int")
		case "float":
			return genFloatLiteral().Draw(t, "float")
		case "string":
			return rapid.SampledFrom([]string{`"BAR"`, `"1"`, `""`}).Draw(t, "string")
		case "enum":
			return rapid.SampledFrom([]string{"BAR", "BAZ", "QUX"}).Draw(t, "enum")
		case "boolean":
			return rapid.SampledFrom([]string{"true", "false"}).Draw(t, "boolean")
		case "null":
			return "null"
		case "list":
			items := rapid.SliceOfN(genLiteral(depth-1), 0, 3).Draw(t, "items")
			return "[" + strings.Join(items, ", ") + "]"
		default:
			names := rapid.SliceOfNDistinct(
				rapid.SampledFrom([]string{"x", "ids", "fl", "e", "p"}), 0, 3, rapid.ID[string],
			).Draw(t, "fields")
			fields := make([]string, len(names))
			for i, name := range names {
				fields[i] = name + ": " + genLiteral(depth-1).Draw(t, "field")
			}
			return "{" + strings.Join(fields, ", ") + "}"
		}
	})
}

func genIntLiteral() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.SampledFrom([]string{
			"0", "-2147483648", "2147483647", "2147483648", "-2147483649",
			"9223372036854775807", "9223372036854775808", "-9223372036854775808",
			"-9223372036854775809", "99999999999999999999",
		}),
		rapid.Map(rapid.Int64(), func(n int64) string { return strconv.FormatInt(n, 10) }),
	)
}

func genFloatLiteral() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.SampledFrom([]string{
			"0.5", "-0.0", "1e308", "1.7976931348623157e308", "1.8e308", "1e309", "-1e400",
			"2.5e-320", "1e-400",
		}),
		rapid.Map(rapid.Float64Range(-1e300, 1e300), func(f float64) string {
			return strconv.FormatFloat(f, 'e', -1, 64)
		}),
	)
}
