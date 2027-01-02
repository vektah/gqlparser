package rules_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/core"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

// BenchmarkRule measures one rule at a time against the introspection query.
//
// Validating with the whole rule set says what a request costs; it does not say which rule to
// look at when that cost moves. These are the rules whose cost is not proportional to the
// document: they carry state across it, memoize, or compare every field against every other.
// MaxIntrospectionDepth and OverlappingFieldsCanBeMerged have both been exponential in a
// released version, and a benchmark per rule is what turns the next such change from a
// mystery in the aggregate number into a named line.
//
// The introspection query is the input because it is both the largest document most servers
// see and the one these rules do the most work on.
func BenchmarkRule(b *testing.B) {
	schema := benchSchema(b)
	document := readDocument(b, "introspection")

	for _, rule := range []struct {
		name string
		rule core.Rule
	}{
		{"MaxIntrospectionDepth", rules.MaxIntrospectionDepth},
		{"OverlappingFieldsCanBeMerged", rules.OverlappingFieldsCanBeMergedRule},
		{"ValuesOfCorrectType", rules.ValuesOfCorrectTypeRule},
		{"FieldsOnCorrectType", rules.FieldsOnCorrectTypeRule},
		{"KnownArgumentNames", rules.KnownArgumentNamesRule},
		{"NoFragmentCycles", rules.NoFragmentCyclesRule},
	} {
		b.Run(rule.name, func(b *testing.B) {
			ruleSet := rules.NewRules(rule.rule)
			src := &ast.Source{Name: "bench.graphql", Input: document}
			b.ReportAllocs()

			for b.Loop() {
				// Reparsed per iteration: Walk annotates the document, so a reused one is
				// not the input a request presents.
				b.StopTimer()
				doc, err := parser.ParseQuery(src)
				if err != nil {
					b.Fatal(err)
				}
				b.StartTimer()

				validator.ValidateWithRules(schema, doc, ruleSet)
			}
		})
	}
}

// BenchmarkFragmentHeavyRules measures the rules that carry state across a document against
// one that reuses fragments, which is the shape that has historically made them superlinear.
func BenchmarkFragmentHeavyRules(b *testing.B) {
	schema := benchSchema(b)
	src := &ast.Source{Name: "bench.graphql", Input: readDocument(b, "fragments")}
	ruleSet := rules.NewRules(
		rules.OverlappingFieldsCanBeMergedRule,
		rules.NoFragmentCyclesRule,
		rules.NoUnusedFragmentsRule,
		rules.KnownFragmentNamesRule,
	)
	b.ReportAllocs()

	for b.Loop() {
		b.StopTimer()
		doc, err := parser.ParseQuery(src)
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()

		validator.ValidateWithRules(schema, doc, ruleSet)
	}
}

func benchSchema(tb testing.TB) *ast.Schema {
	tb.Helper()

	input, err := os.ReadFile(filepath.Join("..", "testdata", "swapi.graphql"))
	if err != nil {
		tb.Fatalf("reading the benchmark schema: %s", err)
	}
	return gqlparser.MustLoadSchema(&ast.Source{Name: "swapi.graphql", Input: string(input)})
}

func readDocument(tb testing.TB, name string) string {
	tb.Helper()

	input, err := os.ReadFile(filepath.Join("..", "..", "testdata", name+".graphql"))
	if err != nil {
		tb.Fatalf("reading the benchmark document: %s", err)
	}
	return string(input)
}

// BenchmarkFieldMerging measures comparing fields that share a response name.
//
// OverlappingFieldsCanBeMerged only reaches its argument comparison when two selections
// collide on a name, so a document of distinct fields never executes it however large it is.
// That comparison walks composite argument values element by element, and it is quadratic in
// the number of colliding selections, which is why it is worth measuring on its own rather
// than inside a document where it never runs.
func BenchmarkFieldMerging(b *testing.B) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Name: "merge.graphqls", Input: `
		type Query { search(filter: Filter, codes: [String!]): Result }
		type Result { id: ID!, name: String }
		input Filter { name: String, nested: Filter }
	`})

	// Identical arguments, so every pair compares all the way down rather than failing at the
	// first difference — the expensive direction, and the one a valid document takes.
	const argument = `(filter: { name: "a", nested: { name: "b" } }, codes: ["x", "y"])`
	for _, selections := range []int{2, 8, 32} {
		var document strings.Builder
		document.WriteString("{\n")
		for range selections {
			document.WriteString("  same: search" + argument + " { id name }\n")
		}
		document.WriteString("}\n")

		src := &ast.Source{Name: "merge.graphql", Input: document.String()}
		ruleSet := rules.NewRules(rules.OverlappingFieldsCanBeMergedRule)

		b.Run("selections="+strconv.Itoa(selections), func(b *testing.B) {
			doc, err := parser.ParseQuery(src)
			if err != nil {
				b.Fatal(err)
			}
			if errs := validator.ValidateWithRules(schema, doc, ruleSet); len(errs) > 0 {
				b.Fatalf("the benchmark document should merge cleanly: %s", errs)
			}
			b.ReportAllocs()

			for b.Loop() {
				b.StopTimer()
				doc, err := parser.ParseQuery(src)
				if err != nil {
					b.Fatal(err)
				}
				b.StartTimer()

				validator.ValidateWithRules(schema, doc, ruleSet)
			}
		})
	}
}

// BenchmarkOverlappingFieldsCanBeMergedLargeDocuments measures the documents that make
// comparing fields in pairs quadratic. Valid ones are proved in about linear time, except
// fragments spreading one another under two aliases, which the prover gives up on when its
// budget runs out and which are then compared in pairs. Ones with a conflict are compared
// in pairs and stop at the default limits, so their time is bounded by the limits rather
// than by the square of their size.
func BenchmarkOverlappingFieldsCanBeMergedLargeDocuments(b *testing.B) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: overlapLimitsTestSchema})
	ruleSet := rules.NewRules(rules.OverlappingFieldsCanBeMergedRule)
	const conflict = "other: object { scalar(a: 1) scalar(a: 2) }"

	for _, document := range []struct {
		name  string
		query string
	}{
		{"valid/repeated fields", "{ object { " + strings.Repeat("scalar ", 8_000) + "} }"},
		{
			"valid/repeated composite fields",
			"{ object { " + strings.Repeat("list { scalar } ", 8_000) + "} }",
		},
		{"valid/distinct fragments", distinctFragments(4_000, "")},
		{"valid/300 fragments spread together", fragmentsSpreadTogether(300, 10)},
		{"valid/fragments spreading one another under two aliases", fragmentsUnderTwoAliases(60)},
		{
			"conflicting/repeated fields",
			"{ object { " + strings.Repeat("scalar ", 8_000) + "} " + conflict + " }",
		},
		{"conflicting/distinct fragments", distinctFragments(4_000, conflict)},
		{"conflicting/alternating arguments", alternatingArguments(4_000)},
	} {
		b.Run(document.name, func(b *testing.B) {
			src := &ast.Source{Name: "bench.graphql", Input: document.query}
			b.ReportAllocs()

			for b.Loop() {
				b.StopTimer()
				doc, err := parser.ParseQuery(src)
				if err != nil {
					b.Fatal(err)
				}
				b.StartTimer()

				validator.ValidateWithRules(schema, doc, ruleSet)
			}
		})
	}
}

// fragmentsSpreadTogether returns k fragments spread in one selection set, the way client
// frameworks compose a large query from components. Each selects the shared fields scalar
// and list { scalar } plus m fields of its own.
func fragmentsSpreadTogether(k, m int) string {
	var b strings.Builder
	b.WriteString("{ object { ")
	for i := range k {
		fmt.Fprintf(&b, "...R%d ", i)
	}
	b.WriteString("} }\n")
	for i := range k {
		fmt.Fprintf(&b, "fragment R%d on Item { scalar list { scalar } ", i)
		for j := range m {
			fmt.Fprintf(&b, "f%d_%d: scalar ", i, j)
		}
		b.WriteString("}\n")
	}
	return b.String()
}
