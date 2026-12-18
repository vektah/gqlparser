package rules_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

const singleFieldSubscriptionsTestSchema = `
	type Query { a: Int }
	type Subscription { a: Int b: Int }
`

func TestSingleFieldSubscriptions(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: singleFieldSubscriptionsTestSchema})
	const tooMany = "Anonymous Subscription must select only one top level field."
	cases := map[string]struct {
		query        string
		wantMessages []string
	}{
		"one field": {
			query: `subscription { a }`,
		},
		"two fields": {
			query:        `subscription { a b }`,
			wantMessages: []string{tooMany},
		},
		"two fields through a fragment": {
			query: `
				subscription { a ...F }
				fragment F on Subscription { b }
			`,
			wantMessages: []string{tooMany},
		},
		// KnownFragmentNamesRule reports the fragment; the fields after it must still be
		// counted, so this rule reports them too.
		"two fields after an undefined fragment": {
			query:        `subscription { ...Unknown a b }`,
			wantMessages: []string{tooMany},
		},
		"introspection field": {
			query: `subscription { __typename }`,
			wantMessages: []string{
				"Anonymous Subscription must not select an introspection top level field.",
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			doc, err := parser.ParseQuery(&ast.Source{Input: tc.query})
			require.NoError(t, err)

			ruleSet := rules.NewRules(rules.SingleFieldSubscriptionsRule)
			var messages []string
			for _, err := range validator.ValidateWithRules(schema, doc, ruleSet) {
				messages = append(messages, err.Message)
			}
			require.Equal(t, tc.wantMessages, messages)
		})
	}
}
