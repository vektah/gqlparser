package lexer_test

import (
	"testing"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/lexer"
)

// An empty string at the very end of the input is a String token, not the
// start of a block string: there is no third quote to look for.
func TestReadToken_emptyStringAtEndOfInput(t *testing.T) {
	l := lexer.New(&ast.Source{Input: `""`, Name: "eof"})

	tok, err := l.ReadToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tok.Kind != lexer.String {
		t.Fatalf("kind = %v, want String", tok.Kind)
	}
	if tok.Value != "" {
		t.Fatalf("value = %q, want the empty string", tok.Value)
	}

	if tok, err = l.ReadToken(); err != nil || tok.Kind != lexer.EOF {
		t.Fatalf("after the string: tok = %v, err = %v, want EOF and no error", tok.Kind, err)
	}
}

// A carriage return as the last byte of the input ends the document: the
// lexer must not look for a following newline past the end.
func TestReadToken_carriageReturnAtEndOfInput(t *testing.T) {
	l := lexer.New(&ast.Source{Input: "query\r", Name: "eof"})

	tok, err := l.ReadToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tok.Kind != lexer.Name || tok.Value != "query" {
		t.Fatalf("tok = %v %q, want Name %q", tok.Kind, tok.Value, "query")
	}

	if tok, err = l.ReadToken(); err != nil || tok.Kind != lexer.EOF {
		t.Fatalf("after the name: tok = %v, err = %v, want EOF and no error", tok.Kind, err)
	}
}

// A truncated byte-order mark at the end of the input is not a BOM. The lexer
// reports the stray byte instead of reading past the end of the input.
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
}
