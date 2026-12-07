package lexer

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vektah/gqlparser/v2/ast"
)

func TestBlockStringValue(t *testing.T) {
	t.Run("removes uniform indentation from a string", func(t *testing.T) {
		result := blockStringValue(`
    Hello,
      World!

    Yours,
      GraphQL.`)

		require.Equal(t, "Hello,\n  World!\n\nYours,\n  GraphQL.", result)
	})

	t.Run("removes empty leading and trailing lines", func(t *testing.T) {
		result := blockStringValue(`


    Hello,
      World!

    Yours,
      GraphQL.

`)

		require.Equal(t, "Hello,\n  World!\n\nYours,\n  GraphQL.", result)
	})

	t.Run("removes blank and trailing newlines", func(t *testing.T) {
		result := blockStringValue(`

       
    Hello,
      World!

    Yours,
      GraphQL.
         

`)

		require.Equal(t, "Hello,\n  World!\n\nYours,\n  GraphQL.", result)
	})

	t.Run("does not dedent the first line", func(t *testing.T) {
		// The first line starts right after the opening quotes, so its
		// indentation is part of the value and is not the common indentation.
		require.Equal(t, "  a", blockStringValue("  a"))
		require.Equal(t, " a\nb", blockStringValue(" a\n  b"))
	})

	t.Run("does not take empty lines into account", func(t *testing.T) {
		require.Equal(t, "a\n\nb", blockStringValue("a\n\n b"))
		require.Equal(t, "a\n\nb", blockStringValue("a\n \n  b"))
	})

	t.Run("does not alter trailing spaces", func(t *testing.T) {
		result := blockStringValue(`

                
    Hello,      
      World!    
                
    Yours,      
      GraphQL.  
                

`)

		require.Equal(
			t,
			"Hello,      \n  World!    \n            \nYours,      \n  GraphQL.  ",
			result,
		)
	})
}

func TestBlockStringClosesAtFirstTripleQuote(t *testing.T) {
	l := New(&ast.Source{Input: `"""x""""tail"`})

	block, err := l.ReadToken()
	require.NoError(t, err)
	require.Equal(t, BlockString, block.Kind)
	require.Equal(t, "x", block.Value)
	require.Equal(t, 0, block.Pos.Start)
	require.Equal(t, 7, block.Pos.End)

	stringToken, err := l.ReadToken()
	require.NoError(t, err)
	require.Equal(t, String, stringToken.Kind)
	require.Equal(t, "tail", stringToken.Value)
	require.Equal(t, 7, stringToken.Pos.Start)
	require.Equal(t, 13, stringToken.Pos.End)

	eof, err := l.ReadToken()
	require.NoError(t, err)
	require.Equal(t, EOF, eof.Kind)
}

func TestBlockStringEscapedTripleQuote(t *testing.T) {
	l := New(&ast.Source{Input: `"""before\"""after"""`})

	block, err := l.ReadToken()
	require.NoError(t, err)
	require.Equal(t, BlockString, block.Kind)
	require.Equal(t, `before"""after`, block.Value)

	eof, err := l.ReadToken()
	require.NoError(t, err)
	require.Equal(t, EOF, eof.Kind)
}
