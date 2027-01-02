package rules

import (
	"math"

	"github.com/vektah/gqlparser/v2/ast"
	//nolint:staticcheck // Validator rules each use dot imports for convenience.
	. "github.com/vektah/gqlparser/v2/validator/core"
)

// GetRuleNameKeys is a test helper to access the private field ruleNameKeys.
// This returns a copy of the ruleNameKeys slice, not the original slice.
func (r *Rules) GetRuleNameKeys() []string {
	keys := make([]string, len(r.ruleNameKeys))
	copy(keys, r.ruleNameKeys)

	return keys
}

// ProvesNoConflicts exposes fieldMergeProver to tests. The schema has to come from the
// validator package, which imports this one, so these tests cannot live here.
func ProvesNoConflicts(schema *ast.Schema, root ast.SelectionSet) bool {
	return newFieldMergeProver(schema, math.MaxInt).provesNoConflicts(root)
}

// ProvesNoConflictsWithBudget proves each of roots in order with one prover of the given
// budget, as the rule proves one definition after another, and returns each result.
func ProvesNoConflictsWithBudget(
	schema *ast.Schema,
	budget int,
	roots ...ast.SelectionSet,
) []bool {
	prover := newFieldMergeProver(schema, budget)
	results := make([]bool, 0, len(roots))
	for _, root := range roots {
		results = append(results, prover.provesNoConflicts(root))
	}
	return results
}

// NewPairwiseOverlappingFieldsCanBeMergedRule returns the rule with a prover that never
// proves anything, so every definition is compared in pairs, as before the prover existed.
// It is the oracle the prover is tested against.
func NewPairwiseOverlappingFieldsCanBeMergedRule(limits OverlappingFieldsCanBeMergedLimits) Rule {
	return newOverlappingFieldsCanBeMergedRule(limits, proofStrategy{
		newProver: func(*ast.Schema, int) rootProver {
			return func(ast.SelectionSet) bool { return false }
		},
	})
}

// UnboundedWorkPerSelection is more work per selection than any test document needs, and
// small enough that multiplying it by a document's selections cannot overflow.
const UnboundedWorkPerSelection = 1 << 20

// NewProvingOverlappingFieldsCanBeMergedRule returns the rule proving definitions of at
// least minSelections selections, in place of minSelectionsToProve, so that tests can prove
// small documents, and can cross the threshold partway through a definition, and letting
// the prover merge workPerSelection fields per selection, in place of
// proofWorkPerSelection, so that tests can make it run out partway through a proof.
func NewProvingOverlappingFieldsCanBeMergedRule(
	limits OverlappingFieldsCanBeMergedLimits,
	minSelections int,
	workPerSelection int,
) Rule {
	return newOverlappingFieldsCanBeMergedRule(limits, proofStrategy{
		newProver: func(schema *ast.Schema, budget int) rootProver {
			return newFieldMergeProver(schema, budget).provesNoConflicts
		},
		minSelections:    minSelections,
		workPerSelection: workPerSelection,
	})
}
