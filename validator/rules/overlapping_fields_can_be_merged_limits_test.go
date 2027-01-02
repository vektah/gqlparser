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

// distinctFragments returns n fragments spread together, each only spreading Leaf, with
// siblings selected after them. Compared in pairs, no pair of fields is compared and no
// response name is looked up, but every pair of fragments is considered.
func distinctFragments(n int, siblings string) string {
	var b strings.Builder
	b.WriteString("{ object { ")
	for i := range n {
		fmt.Fprintf(&b, "...F%d ", i)
	}
	fmt.Fprintf(&b, "} %s }\nfragment Leaf on Item { scalar }\n", siblings)
	for i := range n {
		fmt.Fprintf(&b, "fragment F%d on Item { ...Leaf }\n", i)
	}
	return b.String()
}

// fragmentsUnderTwoAliases returns n fragments P, each spreading the next under two
// aliases with Q0 beside it under the first, and n fragments Q, each spreading the next
// under two aliases. The document is valid and a few kilobytes, but the prover merges 2^n
// different sets of selection sets for it unless its budget stops it.
func fragmentsUnderTwoAliases(n int) string {
	var b strings.Builder
	b.WriteString("{ object { ...P0 } }\n")
	for i := range n {
		fmt.Fprintf(&b, "fragment P%d on Item { a: list { ...P%d ...Q0 } b: list { ...P%d } }\n",
			i, i+1, i+1)
	}
	fmt.Fprintf(&b, "fragment P%d on Item { scalar }\n", n)
	for i := range n {
		fmt.Fprintf(&b, "fragment Q%d on Item { a: list { ...Q%d } b: list { ...Q%d } }\n",
			i, i+1, i+1)
	}
	fmt.Fprintf(&b, "fragment Q%d on Item { scalar }\n", n)
	return b.String()
}

func TestOverlappingFieldsCanBeMergedLimits(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: overlapLimitsTestSchema})
	cases := map[string]struct {
		query        string
		limits       rules.OverlappingFieldsCanBeMergedLimits
		wantMessages []string
	}{
		// Large enough to be proved, so the limits on comparing in pairs never apply.
		"proved document ignores the comparison limit": {
			query:  "{ object { " + strings.Repeat("scalar ", 100) + "} }",
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: 1},
		},
		// Too small to be worth proving, so it is compared in pairs, and that counts.
		"small document is compared in pairs": {
			query:  `{ object { scalar scalar scalar } }`,
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: 2},
			wantMessages: []string{
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 2.",
			},
		},
		// The conflict means the prover cannot prove this, so it is compared in pairs:
		// three copies of scalar make three pairs, so three comparisons.
		"exactly the comparison limit": {
			query:        `{ object { scalar scalar scalar(a: 1) } }`,
			limits:       rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: 3},
			wantMessages: []string{differingArguments, differingArguments},
		},
		"one comparison over the limit": {
			query:  `{ object { scalar scalar scalar(a: 1) } }`,
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: 2},
			wantMessages: []string{
				differingArguments,
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 2.",
			},
		},
		// The list pair, the lookup of scalar while comparing their subfields, and the
		// scalar pair make three comparisons. Stopping on the third, deep inside comparing
		// the subfields, must still leave the document invalid.
		"stops inside a comparison of subfields": {
			query:  `{ object { list { scalar } list { scalar(a: 1) } } }`,
			limits: rules.OverlappingFieldsCanBeMergedLimits{MaxComparisons: 2},
			wantMessages: []string{
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 2.",
			},
		},
		// 2,000 copies would make about 2,000,000 pairs, but the prover proves them.
		"repeated fields are proved": {
			query: "{ object { " + strings.Repeat("scalar ", 2_000) + "} }",
		},
		// A conflict elsewhere sends the document to the pairwise comparison, which then
		// stops at the default limit of 1,000,000 inside the repeated fields.
		"default comparison limit stops repeated fields": {
			query: "{ object { " + strings.Repeat("scalar ", 2_000) + "} " +
				"other: object { scalar(a: 1) scalar(a: 2) } }",
			wantMessages: []string{
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 1000000.",
			},
		},
		"distinct fragments are proved": {
			query: distinctFragments(2_000, ""),
		},
		// Only counting the pairs of fragments considered stops this.
		"default comparison limit stops distinct fragments": {
			query: distinctFragments(2_000, "other: object { scalar(a: 1) scalar(a: 2) }"),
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

// TestDefaultRulesOverlappingFields checks that the default rule set proves large valid
// documents and limits the work on large invalid ones, without any configuration.
func TestDefaultRulesOverlappingFields(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: overlapLimitsTestSchema})
	cases := map[string]struct {
		query        string
		wantMessages []string
	}{
		"valid": {
			query: distinctFragments(2_000, ""),
		},
		// Without a budget for the prover, this does not finish.
		"fragments spreading one another under two aliases": {
			query: fragmentsUnderTwoAliases(60),
		},
		// The prover's budget grows with the document, so a large valid one is still
		// proved rather than compared in pairs, which would stop at the comparison limit.
		"30,000 repeated composite fields": {
			query: "{ object { " + strings.Repeat("list { scalar } ", 30_000) + "} }",
		},
		"conflicting": {
			query: distinctFragments(2_000, "other: object { scalar(a: 1) scalar(a: 2) }"),
			wantMessages: []string{
				"Validation of overlapping fields stopped: the document exceeds the comparison limit of 1000000.",
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			doc, err := parser.ParseQuery(&ast.Source{Input: tc.query})
			require.NoError(t, err)

			var messages []string
			for _, err := range validator.ValidateWithRules(schema, doc, rules.NewDefaultRules()) {
				messages = append(messages, err.Message)
			}
			require.Equal(t, tc.wantMessages, messages)
		})
	}
}
