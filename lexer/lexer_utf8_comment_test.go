package lexer_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/lexer"
)

// A comment holds Unicode scalar values only, so a byte that does not begin a
// valid UTF-8 sequence is an error at that byte, as it is inside a string.
// These cases live here rather than in lexer_test.yml because a YAML string
// cannot hold invalid UTF-8.
func TestReadToken_invalidUTF8InComment(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		message string
		loc     gqlerror.Location
	}{
		{
			name:    "CESU-8 surrogate",
			input:   "# \xed\xa0\x80\n{ f }",
			message: `Invalid character within Comment: "\xed".`,
			loc:     gqlerror.Location{Line: 1, Column: 3},
		},
		{
			name:    "lone continuation byte after text",
			input:   "# a\x80b\n{ f }",
			message: `Invalid character within Comment: "\x80".`,
			loc:     gqlerror.Location{Line: 1, Column: 4},
		},
		{
			name:    "truncated sequence at the end of the comment",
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
