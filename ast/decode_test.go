package ast_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
)

func TestQueryDocumentJSONRoundTrip(t *testing.T) {
	doc, parseErr := parser.ParseQuery(&Source{Input: `
		"Finds a hero."
		# before the operation
		query Hero($id: ID = 1) @cached {
			# before the field
			hero: character(id: $id) {
				name
				...Friends
				# before the inline fragment
				... on Droid @include(if: true) {
					primaryFunction
				}
				... {
					id
				}
			}
		}

		"The friends of a character."
		# before the fragment
		fragment Friends on Character {
			friends {
				name
				...Friends @skip(if: false)
			}
		}
	`})
	require.NoError(t, parseErr)

	encoded, err := json.Marshal(doc)
	require.NoError(t, err)

	var decoded QueryDocument
	require.NoError(t, json.Unmarshal(encoded, &decoded))

	t.Run("selections keep their kind", func(t *testing.T) {
		hero, ok := decoded.Operations[0].SelectionSet[0].(*Field)
		require.True(t, ok)
		require.Len(t, hero.SelectionSet, 4)

		name, ok := hero.SelectionSet[0].(*Field)
		require.True(t, ok, "got %T", hero.SelectionSet[0])
		assert.Equal(t, "name", name.Name)

		spread, ok := hero.SelectionSet[1].(*FragmentSpread)
		require.True(t, ok, "got %T", hero.SelectionSet[1])
		assert.Equal(t, "Friends", spread.Name)

		droid, ok := hero.SelectionSet[2].(*InlineFragment)
		require.True(t, ok, "got %T", hero.SelectionSet[2])
		assert.Equal(t, "Droid", droid.TypeCondition)
		assert.Equal(t, "include", droid.Directives[0].Name)
		assert.Equal(t, "primaryFunction", droid.SelectionSet[0].(*Field).Name)

		untyped, ok := hero.SelectionSet[3].(*InlineFragment)
		require.True(t, ok, "got %T", hero.SelectionSet[3])
		assert.Empty(t, untyped.TypeCondition)

		friends := decoded.Fragments[0].SelectionSet[0].(*Field)
		nested, ok := friends.SelectionSet[1].(*FragmentSpread)
		require.True(t, ok, "got %T", friends.SelectionSet[1])
		assert.Equal(t, "skip", nested.Directives[0].Name)
	})

	t.Run("descriptions and comments are kept", func(t *testing.T) {
		op := decoded.Operations[0]
		assert.Equal(t, "Finds a hero.", op.Description)
		assert.Equal(t, "The friends of a character.", decoded.Fragments[0].Description)

		hero := op.SelectionSet[0].(*Field)
		require.NotNil(t, op.Comment)
		assert.Equal(t, "# before the operation", op.Comment.List[0].Value)
		require.NotNil(t, hero.Comment)
		assert.Equal(t, "# before the field", hero.Comment.List[0].Value)
		droid := hero.SelectionSet[2].(*InlineFragment)
		require.NotNil(t, droid.Comment)
		assert.Equal(t, "# before the inline fragment", droid.Comment.List[0].Value)
		require.NotNil(t, decoded.Fragments[0].Comment)
		assert.Equal(t, "# before the fragment", decoded.Fragments[0].Comment.List[0].Value)
	})

	t.Run("the decoded document is the one encoded", func(t *testing.T) {
		assert.Equal(t, Dump(doc), Dump(&decoded))

		again, err := json.Marshal(&decoded)
		require.NoError(t, err)
		assert.JSONEq(t, string(encoded), string(again))
	})
}

func TestUnmarshalSelectionSet(t *testing.T) {
	t.Run("null is no selection set", func(t *testing.T) {
		set, err := UnmarshalSelectionSet([]byte(`null`))
		require.NoError(t, err)
		assert.Nil(t, set)
	})

	t.Run("an empty array is an empty selection set", func(t *testing.T) {
		set, err := UnmarshalSelectionSet([]byte(`[]`))
		require.NoError(t, err)
		assert.NotNil(t, set)
		assert.Empty(t, set)
	})

	t.Run("the keys of an object decide its kind", func(t *testing.T) {
		set, err := UnmarshalSelectionSet([]byte(`[
			{"Alias": "a", "Name": "b"},
			{"Name": "c", "SelectionSet": [{"Name": "D"}]},
			{"Name": "E"},
			{"TypeCondition": "", "SelectionSet": null}
		]`))
		require.NoError(t, err)
		require.Len(t, set, 4)
		assert.IsType(t, &Field{}, set[0])
		assert.IsType(t, &Field{}, set[1])
		assert.IsType(t, &FragmentSpread{}, set[1].(*Field).SelectionSet[0])
		assert.IsType(t, &FragmentSpread{}, set[2])
		assert.IsType(t, &InlineFragment{}, set[3])
	})

	t.Run("a selection that is not an object is an error", func(t *testing.T) {
		_, err := UnmarshalSelectionSet([]byte(`[{"Alias": "a", "Name": "a"}, "b"]`))
		require.Error(t, err)

		_, err = UnmarshalSelectionSet([]byte(`[{"Alias": 1}]`))
		require.Error(t, err)
	})
}
