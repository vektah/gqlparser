package rules_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

const overlapLimitsTestSchema = `
	type Item { scalar(a: Int): String list: [Item] }
	type Query { object: Item }
`

const differingArguments = `Fields "scalar" conflict because they have differing arguments. ` +
	`Use different aliases on the fields to fetch both if this was intentional.`

// alternatingArguments returns n copies of scalar whose argument alternates between 0 and
// 1, so every pair of copies with different arguments conflicts: n²/4 conflicts.
func alternatingArguments(n int) string {
	var b strings.Builder
	b.WriteString("{ object { ")
	for i := range n {
		fmt.Fprintf(&b, "scalar(a: %d) ", i%2)
	}
	b.WriteString("} }")
	return b.String()
}

// distinctFragments returns n fragments spread together, each only spreading Leaf. No
// pair of fields is compared and no response name is looked up, but every pair of
// fragments is considered.
func distinctFragments(n int) string {
	var b strings.Builder
	b.WriteString("{ object { ")
	for i := range n {
		fmt.Fprintf(&b, "...F%d ", i)
	}
	b.WriteString("} }\nfragment Leaf on Item { scalar }\n")
	for i := range n {
		fmt.Fprintf(&b, "fragment F%d on Item { ...Leaf }\n", i)
	}
	return b.String()
}

func TestOverlappingFieldsCanBeMergedLimits(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: overlapLimitsTestSchema})
	cases := map[string]struct {
		query        string
		limits       rules.OverlappingFieldsCanBeMergedLimits
		wantMessages []string
	}{
		// Three copies of scalar make three pairs, so three comparisons.
		"exactly the comparison limit": {
			query:  `{ object { scalar scalar scalar } }`,
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: 3},
		},
		"one comparison over the limit": {
			query:  `{ object { scalar scalar scalar } }`,
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: 2},
			wantMessages: []string{
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 2.",
			},
		},
		// The list pair, the lookup of scalar while comparing their subfields, and the
		// scalar pair make three comparisons. Stopping on the third, deep inside comparing
		// the subfields, must still leave the document invalid.
		"stops inside a comparison of subfields": {
			query:  `{ object { list { scalar } list { scalar } } }`,
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: 2},
			wantMessages: []string{
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 2.",
			},
		},
		// 2,000 copies make about 2,000,000 pairs, over the default of 1,000,000.
		"default comparison limit stops repeated fields": {
			query: "{ object { " + strings.Repeat("scalar ", 2_000) + "} }",
			wantMessages: []string{
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 1000000.",
			},
		},
		// Only counting the pairs of fragments considered stops this.
		"default comparison limit stops distinct fragments": {
			query: distinctFragments(2_000),
			wantMessages: []string{
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 1000000.",
			},
		},
		"exactly the conflict limit": {
			query:        `{ object { scalar(a: 1) scalar(a: 2) } }`,
			limits:       rules.OverlappingFieldsCanBeMergedLimits{MaxConflicts: 1},
			wantMessages: []string{differingArguments},
		},
		// 30 copies have 225 conflicts. The first 10 are reported, then the stop.
		"conflict limit stops alternating arguments": {
			query:  alternatingArguments(30),
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxConflicts: 10},
			wantMessages: append(
				slices.Repeat([]string{differingArguments}, 10),
				"Validation of overlapping fields stopped: the document exceeds the conflict limit of 10.",
			),
		},
		// The two lists conflict through two pairs of subfields. Each counts as a conflict,
		// so the error for the lists keeps only the first.
		"conflicts between subfields count": {
			query: `{
				object {
					list { scalar(a: 1) other: scalar(a: 1) }
					list { scalar(a: 2) other: scalar(a: 2) }
				}
			}`,
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxConflicts: 1},
			wantMessages: []string{
				`Fields "list" conflict because subfields "scalar" conflict because they ` +
					`have differing arguments. Use different aliases on the fields to fetch ` +
					`both if this was intentional.`,
				"Validation of overlapping fields stopped: the document exceeds the conflict limit of 1.",
			},
		},
		"negative limits check the whole document": {
			query: alternatingArguments(30),
			limits: rules.OverlappingFieldsCanBeMergedLimits{
				MaxComparisons: -1,
				MaxConflicts:   -1,
			},
			wantMessages: slices.Repeat([]string{differingArguments}, 225),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			doc, err := parser.ParseQuery(&ast.Source{Input: tc.query})
			require.NoError(t, err)

			ruleSet := rules.NewRules(rules.NewOverlappingFieldsCanBeMergedRule(tc.limits))
			errs := validator.ValidateWithRules(schema, doc, ruleSet)

			var messages []string
			for _, err := range errs {
				messages = append(messages, err.Message)
			}
			require.Equal(t, tc.wantMessages, messages)
		})
	}
}

// TestDefaultRulesLimitOverlappingFields checks that the default rule set is protected
// without any configuration.
func TestDefaultRulesLimitOverlappingFields(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: overlapLimitsTestSchema})
	doc, err := parser.ParseQuery(&ast.Source{Input: distinctFragments(2_000)})
	require.NoError(t, err)

	errs := validator.ValidateWithRules(schema, doc, rules.NewDefaultRules())

	require.Len(t, errs, 1)
	require.Equal(t, "OverlappingFieldsCanBeMerged", errs[0].Rule)
	require.Equal(
		t,
		"Validation of overlapping fields stopped: the document exceeds the comparison limit of 1000000.",
		errs[0].Message,
	)
}
