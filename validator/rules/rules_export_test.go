package rules

import (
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
	return newFieldMergeProver(schema).provesNoConflicts(root)
}

// NewPairwiseOverlappingFieldsCanBeMergedRule returns the rule with a prover that never
// proves anything, so every definition is compared in pairs, as before the prover existed.
// It is the oracle the prover is tested against.
func NewPairwiseOverlappingFieldsCanBeMergedRule(limits OverlappingFieldsCanBeMergedLimits) Rule {
	return newOverlappingFieldsCanBeMergedRule(limits, proofStrategy{
		newProver: func(*ast.Schema) rootProver {
			return func(ast.SelectionSet) bool { return false }
		},
	})
}

// NewProvingOverlappingFieldsCanBeMergedRule returns the rule proving definitions of at
// least minSelections selections, in place of minSelectionsToProve, so that tests can prove
// small documents, and can cross the threshold partway through a definition.
func NewProvingOverlappingFieldsCanBeMergedRule(
	limits OverlappingFieldsCanBeMergedLimits,
	minSelections int,
) Rule {
	return newOverlappingFieldsCanBeMergedRule(limits, proofStrategy{
		newProver: func(schema *ast.Schema) rootProver {
			return newFieldMergeProver(schema).provesNoConflicts
		},
		minSelections: minSelections,
	})
}
