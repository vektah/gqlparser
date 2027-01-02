package lexer_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/lexer"
)

// A string or comment holds Unicode scalar values only, so a byte that does
// not begin a valid UTF-8 sequence is an error at that byte. These cases live
// here rather than in lexer_test.yml because a YAML string cannot hold invalid
// UTF-8.
func TestReadToken_invalidUTF8(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		message string
		loc     gqlerror.Location
	}{
		{
			name:    "CESU-8 surrogate",
			input:   "\"\xed\xa0\x80\"",
			message: `Invalid character within String: "\xed".`,
			loc:     gqlerror.Location{Line: 1, Column: 2},
		},
		{
			name:    "CESU-8 surrogate after an escape",
			input:   "\"\\n\xed\xa0\x80\"",
			message: `Invalid character within String: "\xed".`,
			loc:     gqlerror.Location{Line: 1, Column: 4},
		},
		{
			name:    "lone continuation byte",
			input:   "\"a\x80\"",
			message: `Invalid character within String: "\x80".`,
			loc:     gqlerror.Location{Line: 1, Column: 3},
		},
		{
			name:    "truncated sequence",
			input:   "\"\xe2\x82\"",
			message: `Invalid character within String: "\xe2".`,
			loc:     gqlerror.Location{Line: 1, Column: 2},
		},
		{
			name:    "block string CESU-8 surrogate",
			input:   "\"\"\"\xed\xa0\x80\"\"\"",
			message: `Invalid character within String: "\xed".`,
			loc:     gqlerror.Location{Line: 1, Column: 4},
		},
		{
			name:    "block string invalid byte on a later line",
			input:   "\"\"\"a\n\xff\"\"\"",
			message: `Invalid character within String: "\xff".`,
			loc:     gqlerror.Location{Line: 2, Column: 1},
		},
		{
			name:    "comment CESU-8 surrogate",
			input:   "#a\xed\xa0\x80\nfoo",
			message: `Invalid character within Comment: "\xed".`,
			loc:     gqlerror.Location{Line: 1, Column: 3},
		},
		{
			name:    "comment lone continuation byte",
			input:   "# a\x80b\n{ f }",
			message: `Invalid character within Comment: "\x80".`,
			loc:     gqlerror.Location{Line: 1, Column: 4},
		},
		{
			name:    "comment truncated sequence",
			input:   "# ok\xe2\x82\n{ f }",
			message: `Invalid character within Comment: "\xe2".`,
			loc:     gqlerror.Location{Line: 1, Column: 5},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(&ast.Source{Input: tt.input, Name: "utf8"})

			tok, err := l.ReadToken()
			if err == nil {
				t.Fatalf("tok = %v %q, want an error", tok.Kind, tok.Value)
			}
			if tok.Kind != lexer.Invalid {
				t.Fatalf("kind = %v, want Invalid", tok.Kind)
			}
			var gqlErr *gqlerror.Error
			if !errors.As(err, &gqlErr) {
				t.Fatalf("err = %T, want *gqlerror.Error", err)
			}
			if gqlErr.Message != tt.message {
				t.Fatalf("message = %q, want %q", gqlErr.Message, tt.message)
			}
			if want := []gqlerror.Location{tt.loc}; !slices.Equal(gqlErr.Locations, want) {
				t.Fatalf("locations = %v, want %v", gqlErr.Locations, want)
			}
		})
	}
}

// U+FFFD written as source text is a valid character, even though the decoder
// returns utf8.RuneError for it.
func TestReadToken_replacementCharacter(t *testing.T) {
	tests := []struct {
		name  string
		input string
		kind  lexer.Type
		value string
	}{
		{name: "string", input: "\"\xef\xbf\xbd\"", kind: lexer.String, value: "\uFFFD"},
		{
			name:  "string after an escape",
			input: "\"\\t\xef\xbf\xbd\"",
			kind:  lexer.String,
			value: "\t\uFFFD",
		},
		{
			name:  "block string",
			input: "\"\"\"\xef\xbf\xbd\"\"\"",
			kind:  lexer.BlockString,
			value: "\uFFFD",
		},
		{name: "comment", input: "#\xef\xbf\xbd", kind: lexer.Comment, value: "#\uFFFD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(&ast.Source{Input: tt.input, Name: "utf8"})

			tok, err := l.ReadToken()
			if err != nil {
				t.Fatalf("err = %v, want none", err)
			}
			if tok.Kind != tt.kind {
				t.Fatalf("kind = %v, want %v", tok.Kind, tt.kind)
			}
			if tok.Value != tt.value {
				t.Fatalf("value = %q, want %q", tok.Value, tt.value)
			}
		})
	}
}
