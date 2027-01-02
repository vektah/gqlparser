package rules_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/core"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

// TestFieldMergeProverAgreesWithPairwise checks the property the prover exists for: proving
// a definition changes no error. Random documents over proofTestSchema collide on response
// names through aliases, differing arguments, types whose shapes differ, interfaces,
// unions and fragments. The rule must report exactly what comparing every pair reports.
func TestFieldMergeProverAgreesWithPairwise(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: proofTestSchema})
	limits := rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: -1, MaxConflicts: -1}
	// Proving every definition tests the prover. A threshold of 8 makes many documents
	// cross it partway through a definition, which tests checking the start of a
	// definition straight away and queuing the rest. A budget of one field per selection
	// runs out partway through about a third of the documents, which tests giving up
	// partway through a proof.
	proveAll := rules.NewRules(rules.NewProvingOverlappingFieldsCanBeMergedRule(
		limits, 0, rules.UnboundedWorkPerSelection))
	proveFrom8 := rules.NewRules(rules.NewProvingOverlappingFieldsCanBeMergedRule(
		limits, 8, rules.UnboundedWorkPerSelection))
	proveOnLittleBudget := rules.NewRules(rules.NewProvingOverlappingFieldsCanBeMergedRule(
		limits, 0, 1))
	pairwise := rules.NewRules(rules.NewPairwiseOverlappingFieldsCanBeMergedRule(limits))

	g := documentGenerator{schema: schema, rand: rand.New(rand.NewPCG(1, 2))}
	var proved, conflicting int
	for range 5_000 {
		query := g.document()
		want := validate(t, schema, query, pairwise)
		require.Equal(t, want, validate(t, schema, query, proveAll), "query:\n%s", query)
		require.Equal(t, want, validate(t, schema, query, proveFrom8), "query:\n%s", query)
		require.Equal(t, want, validate(t, schema, query, proveOnLittleBudget),
			"query:\n%s", query)

		doc, err := parser.ParseQuery(&ast.Source{Input: query})
		require.NoError(t, err)
		core.Walk(schema, doc, &core.Events{})
		provedDoc := rules.ProvesNoConflicts(schema, doc.Operations[0].SelectionSet)
		// The generated documents resolve every field and have no fragment cycles, so the
		// prover must prove every one without a conflict: then the limits, which only apply
		// to what it does not prove, never reject a valid document.
		if len(want) == 0 {
			require.True(t, provedDoc, "valid document not proved:\n%s", query)
		}
		if provedDoc {
			proved++
		} else {
			conflicting++
		}
	}
	// Agreement means nothing if the documents never exercise both outcomes.
	require.Greater(t, proved, 500, "too few documents proved")
	require.Greater(t, conflicting, 500, "too few documents with conflicts")
}

func validate(t *testing.T, schema *ast.Schema, query string, ruleSet *rules.Rules) []string {
	t.Helper()
	doc, err := parser.ParseQuery(&ast.Source{Input: query})
	require.NoError(t, err, "query:\n%s", query)
	var errs []string
	for _, err := range validator.ValidateWithRules(schema, doc, ruleSet) {
		errs = append(errs, describeError(err))
	}
	return errs
}

func describeError(err *gqlerror.Error) string {
	return fmt.Sprintf("%s %v", err.Message, err.Locations)
}

// documentGenerator writes random documents over proofTestSchema. They stay close enough
// to valid that the walker resolves most fields, so the prover gets to prove many of them.
type documentGenerator struct {
	schema    *ast.Schema
	rand      *rand.Rand
	fragments []generatedFragment
}

type generatedFragment struct {
	name, typeCondition string
}

// compatibleTypes lists, for each composite type, the type conditions a fragment within it
// can have.
var compatibleTypes = map[string][]string{
	"Dog":    {"Dog", "Pet", "Animal"},
	"Cat":    {"Cat", "Pet", "Animal"},
	"Pet":    {"Pet", "Dog", "Cat", "Animal"},
	"Animal": {"Animal", "Dog", "Cat", "Pet"},
	"Person": {"Person"},
}

func (g *documentGenerator) document() string {
	g.fragments = g.fragments[:0]
	var b strings.Builder
	var definitions strings.Builder
	for i := range g.rand.IntN(4) {
		typeCondition := []string{"Dog", "Cat", "Pet", "Animal", "Person"}[g.rand.IntN(5)]
		// Each fragment can only spread the ones before it, so there are no cycles.
		fmt.Fprintf(&definitions, "fragment F%d on %s %s\n",
			i, typeCondition, g.selectionSet(typeCondition, 1))
		g.fragments = append(g.fragments, generatedFragment{fmt.Sprintf("F%d", i), typeCondition})
	}
	b.WriteString(g.selectionSet("Query", 0))
	b.WriteString("\n")
	b.WriteString(definitions.String())
	return b.String()
}

func (g *documentGenerator) selectionSet(typeName string, depth int) string {
	def := g.schema.Types[typeName]
	var b strings.Builder
	b.WriteString("{ ")
	for range 1 + g.rand.IntN(4) {
		switch choice := g.rand.IntN(10); {
		case choice < 2 && compatibleTypes[typeName] != nil:
			condition := compatibleTypes[typeName][g.rand.IntN(len(compatibleTypes[typeName]))]
			fmt.Fprintf(&b, "... on %s %s ", condition, g.selectionSet(condition, depth+1))
		case choice < 4 && len(g.fragments) > 0:
			fragment := g.fragments[g.rand.IntN(len(g.fragments))]
			if slices.Contains(compatibleTypes[typeName], fragment.typeCondition) {
				fmt.Fprintf(&b, "...%s ", fragment.name)
			} else {
				b.WriteString("__typename ")
			}
		default:
			b.WriteString(g.field(def, depth))
		}
	}
	b.WriteString("}")
	return b.String()
}

func (g *documentGenerator) field(def *ast.Definition, depth int) string {
	var fields []*ast.FieldDefinition
	for _, field := range def.Fields {
		if !strings.HasPrefix(field.Name, "__") {
			fields = append(fields, field)
		}
	}
	if len(fields) == 0 {
		return "__typename "
	}
	field := fields[g.rand.IntN(len(fields))]

	var b strings.Builder
	// Aliases make different fields share a response name, and so collide.
	switch g.rand.IntN(10) {
	case 0, 1, 2:
		b.WriteString("x: ")
	case 3:
		fmt.Fprintf(&b, "%s: ", fields[g.rand.IntN(len(fields))].Name)
	}
	b.WriteString(field.Name)
	if len(field.Arguments) > 0 && g.rand.IntN(2) == 0 {
		fmt.Fprintf(&b, "(loud: %t)", g.rand.IntN(2) == 0)
	}
	b.WriteString(" ")

	fieldType := g.schema.Types[field.Type.Name()]
	if !fieldType.IsLeafType() {
		if depth >= 3 {
			b.WriteString("{ __typename } ")
		} else {
			b.WriteString(g.selectionSet(fieldType.Name, depth+1))
			b.WriteString(" ")
		}
	}
	return b.String()
}
