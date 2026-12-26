package validator_test

import (
	"testing"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
)

// RemoveRule is documented to remove the rule whose name matches. The rules it
// was not asked about must keep running, including ones added after the rule
// set was first used.
func TestRemoveRuleKeepsTheOtherRules(t *testing.T) {
	const doomed, keeper = "test rule that must be removed", "test rule that must survive"

	var doomedRan, keeperRan bool
	validator.AddRule(doomed, func(*validator.Events, validator.AddErrFunc) { doomedRan = true })
	validator.AddRule(keeper, func(*validator.Events, validator.AddErrFunc) { keeperRan = true })
	defer validator.RemoveRule(keeper)

	validator.RemoveRule(doomed)

	s := gqlparser.MustLoadSchema(&ast.Source{
		Name:  "schema.graphqls",
		Input: `type Query { hello: String }`,
	})
	q, err := parser.ParseQuery(&ast.Source{Name: "query.graphqls", Input: `{ hello }`})
	if err != nil {
		t.Fatalf("parse query: %v", err)
	}
	validator.Validate(s, q)

	if doomedRan {
		t.Error("the removed rule still ran, want it gone")
	}
	if !keeperRan {
		t.Error("RemoveRule dropped a rule it was not asked to remove: the keeper rule never ran")
	}
}
