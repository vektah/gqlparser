package lexer_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/lexer"
)

// A truncated byte-order mark at the end of the input is not a BOM. The lexer
// reports the stray byte instead of reading past the end of the input. This
// lives here rather than in lexer_test.yml because a YAML string cannot hold
// invalid UTF-8.
func TestReadToken_truncatedBOMAtEndOfInput(t *testing.T) {
	l := lexer.New(&ast.Source{Input: "query\n\xef\xbb", Name: "eof"})

	if tok, err := l.ReadToken(); err != nil || tok.Kind != lexer.Name {
		t.Fatalf("first token: tok = %v, err = %v, want Name", tok.Kind, err)
	}

	tok, err := l.ReadToken()
	if err == nil {
		t.Fatalf("tok = %v, want an error for the truncated byte-order mark", tok.Kind)
	}
	if tok.Kind != lexer.Invalid {
		t.Fatalf("kind = %v, want Invalid", tok.Kind)
	}

	var gqlErr *gqlerror.Error
	if !errors.As(err, &gqlErr) {
		t.Fatalf("err = %T, want *gqlerror.Error", err)
	}
	// The lexer reads the lone 0xef byte as the code point U+00EF, so the
	// message names "ï" rather than the byte.
	if want := `Cannot parse the unexpected character "ï".`; gqlErr.Message != want {
		t.Fatalf("message = %q, want %q", gqlErr.Message, want)
	}
	if want := []gqlerror.Location{{Line: 2, Column: 1}}; !slices.Equal(gqlErr.Locations, want) {
		t.Fatalf("locations = %v, want %v", gqlErr.Locations, want)
	}
	if tok.Pos.Start != 6 || tok.Pos.Line != 2 || tok.Pos.Column != 1 {
		t.Fatalf("pos = %d at %d:%d, want 6 at 2:1", tok.Pos.Start, tok.Pos.Line, tok.Pos.Column)
	}
}
