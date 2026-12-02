package proptest

import (
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

// TestVariableValuesNestsListsToTheDeclaredDepth checks that a variable of a list type nested
// n deep comes back with every list a []any, every string exactly n lists down, every null
// where it was, and the strings and nulls in their original order.
//
// The spec coerces a value that is not a list to a list of one item, and applies that again
// for each level of a nested list type, so "a" for [[String]] is [["a"]] and ["a", ["b"]] is
// [["a"], ["b"]]. The input is drawn ragged, with strings and nulls at any depth up to n, to
// cover every level at which wrapping can start. A counterexample is a string at the wrong
// depth, which is how a dropped list dimension shows, or leaves reordered or lost.
func TestVariableValuesNestsListsToTheDeclaredDepth(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: `
		type Query { f(a: [String], b: [[String]], c: [[[String]]], d: [[[[String]]]]): Int }
	`})

	rapid.Check(t, func(t *rapid.T) {
		depth := rapid.IntRange(1, 4).Draw(t, "depth")
		arg := string(rune('a' + depth - 1))
		typ := strings.Repeat("[", depth) + "String" + strings.Repeat("]", depth)
		query := gqlparser.MustLoadQueryWithRules(schema,
			"query($v: "+typ+") { f("+arg+": $v) }", rules.NewDefaultRules())
		input := genRaggedStrings(0, depth).Draw(t, "input")

		got, err := validator.VariableValues(schema, query.Operations[0],
			map[string]any{"v": input})
		if err != nil {
			t.Fatalf("coercing %#v as %s: %v", input, typ, err)
		}
		checkStringDepth(t, got["v"], 0, depth)
		if want, have := leaves(input), leaves(got["v"]); !reflect.DeepEqual(want, have) {
			t.Fatalf("coercing %#v as %s: leaves %#v became %#v", input, typ, want, have)
		}
	})
}

// genRaggedStrings draws a value valid for a list of strings nested max-level deep: a string,
// a null below the top level, or a list of such values one level further down.
func genRaggedStrings(level, maxLevel int) *rapid.Generator[any] {
	return rapid.Custom(func(t *rapid.T) any {
		kind := "string"
		if level < maxLevel {
			kind = rapid.SampledFrom([]string{"string", "list", "list", "null"}).Draw(t, "kind")
		}
		switch {
		case kind == "list":
			return rapid.SliceOfN(genRaggedStrings(level+1, maxLevel), 0, 3).AsAny().Draw(t, "list")
		case kind == "null" && level > 0:
			return nil
		default:
			return rapid.StringMatching(`[a-z]{1,2}`).Draw(t, "string")
		}
	})
}

func checkStringDepth(t *rapid.T, got any, level, depth int) {
	t.Helper()

	switch got := got.(type) {
	case nil:
	case string:
		if level != depth {
			t.Fatalf("string %q is %d lists down, not %d", got, level, depth)
		}
	case []any:
		if level == depth {
			t.Fatalf("list %#v is below the declared depth %d", got, depth)
		}
		for _, item := range got {
			checkStringDepth(t, item, level+1, depth)
		}
	default:
		t.Fatalf("%#v is a %T, not a string, null or []any", got, got)
	}
}

// leaves lists the strings and nulls in a value in order, ignoring how they are nested.
func leaves(value any) []any {
	list, ok := value.([]any)
	if !ok {
		return []any{value}
	}
	var out []any
	for _, item := range list {
		out = append(out, leaves(item)...)
	}
	return out
}

// TestVariableValuesIsPureAndIdempotent checks that coercing an input object variable leaves
// the caller's value unchanged, and that coercing the result again returns it unchanged.
//
// The input is drawn as a JSON decoder without UseNumber produces it, with float IDs that are
// coerced to int64, scalars that are wrapped into lists, and nested objects. Coercion used to
// write the coerced values back into the caller's []any and map[string]any, so the first
// half of the property failed for exactly those values. The second half holds because a
// coerced value is already in the shape the type asks for. A counterexample is an input that
// differs after the call, or a result that coerces to something else.
func TestVariableValuesIsPureAndIdempotent(t *testing.T) {
	schema := gqlparser.MustLoadSchema(&ast.Source{Input: `
		input F { id: ID, ids: [[ID]], xs: [[String]], child: F, children: [F] }
		type Query { f(v: F): Int }
	`})
	query := gqlparser.MustLoadQueryWithRules(schema,
		"query($v: F) { f(v: $v) }", rules.NewDefaultRules())

	rapid.Check(t, func(t *rapid.T) {
		input := genF(2).Draw(t, "input")
		before := cloneJSON(input)

		got, err := validator.VariableValues(schema, query.Operations[0],
			map[string]any{"v": input})
		if err != nil {
			t.Fatalf("coercing %#v: %v", before, err)
		}
		if !reflect.DeepEqual(before, input) {
			t.Fatalf("coercing changed the input from\n%#v\nto\n%#v", before, input)
		}

		again, err := validator.VariableValues(schema, query.Operations[0], got)
		if err != nil {
			t.Fatalf("coercing the result %#v: %v", got, err)
		}
		if !reflect.DeepEqual(got, again) {
			t.Fatalf("coercing\n%#v\nagain returned\n%#v", got, again)
		}
	})
}

// genF draws a value of input type F, nesting objects at most depth levels.
func genF(depth int) *rapid.Generator[map[string]any] {
	return rapid.Custom(func(t *rapid.T) map[string]any {
		id := rapid.Custom(func(t *rapid.T) any {
			return float64(rapid.IntRange(-9, 9).Draw(t, "id"))
		})
		fields := map[string]*rapid.Generator[any]{
			"id":  id,
			"ids": rapid.OneOf(id, rapid.SliceOfN(id, 0, 2).AsAny()),
			// Built afresh on each draw, so no two inputs share a list.
			"xs": rapid.Custom(func(t *rapid.T) any {
				if rapid.Bool().Draw(t, "xs is a list") {
					return []any{"x", []any{"y"}}
				}
				return "x"
			}),
		}
		if depth > 0 {
			child := genF(depth - 1).AsAny()
			fields["child"] = child
			fields["children"] = rapid.OneOf(child, rapid.SliceOfN(child, 0, 2).AsAny())
		}

		object := map[string]any{}
		for _, name := range []string{"id", "ids", "xs", "child", "children"} {
			if gen, ok := fields[name]; ok && rapid.Bool().Draw(t, "has "+name) {
				object[name] = gen.Draw(t, name)
			}
		}
		return object
	})
}

// cloneJSON deep-copies a value made of the types encoding/json decodes into an any.
func cloneJSON(value any) any {
	switch value := value.(type) {
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = cloneJSON(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(value))
		for key, item := range value {
			out[key] = cloneJSON(item)
		}
		return out
	default:
		return value
	}
}
