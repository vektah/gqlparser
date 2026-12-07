package proptest

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/lexer"
)

// TestBracedUnicodeEscapeDecodes checks that a braced unicode escape lexes to the code point
// its digits spell when that is a Unicode scalar value and there are at most eight digits, as
// graphql-js allows, and is an error otherwise.
//
// The lexer accumulates the digits in a rune, which is 32 bits wide, so eight digits can set
// its sign bit and nine can shift a high digit out altogether: \u{100000041} would come out as
// "A" if the cap did not stop it. The oracle here never accumulates anything; it starts from
// the code point and prints the digits, so it cannot share that mistake. Code points are drawn
// from three ranges because rapid favours small values: the scalar values, which a uniform
// 32-bit value almost never hits, any value at all, and the values with the sign bit set,
// which rapid otherwise almost never reaches.
func TestBracedUnicodeEscapeDecodes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		x := rapid.OneOf(
			rapid.Uint32Range(0, utf8.MaxRune),
			rapid.Uint32(),
			rapid.Uint32Range(1<<31, math.MaxUint32),
		).Draw(t, "codepoint")
		width := rapid.IntRange(0, 12).Draw(t, "width")
		lower := rapid.Bool().Draw(t, "lower")

		digits := fmt.Sprintf("%0*X", width, x)
		if lower {
			digits = strings.ToLower(digits)
		}
		input := `"\u{` + digits + `}"`

		l := lexer.New(&ast.Source{Name: "property.graphql", Input: input})
		tok, err := l.ReadToken()

		r := rune(x)
		if len(digits) > 8 || !utf8.ValidRune(r) {
			if err == nil {
				t.Fatalf("%s lexed as %q; wanted an error", input, tok.Value)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s does not lex: %s", input, err)
		}
		if want := string(r); tok.Value != want {
			t.Fatalf("%s lexed as %q; wanted %q", input, tok.Value, want)
		}
	})
}

// TestNumberLookahead checks the GraphQL IntValue and FloatValue lookahead restriction:
// neither may be immediately followed by a Digit, ".", or NameStart ([A-Za-z_]).
func TestNumberLookahead(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		num := rapid.OneOf(
			rapid.Just("0"),
			rapid.Just("-0"),
			rapid.Just("42"),
			rapid.Just("-123"),
			rapid.Just("1.25"),
			rapid.Just("-0.5"),
			rapid.Just("1e3"),
			rapid.Just("1.2e-3"),
		).Draw(t, "num")
		// Optionally test EOF (no trailing byte) as well as any printable ASCII follow-up byte.
		if rapid.Bool().Draw(t, "eof") {
			l := lexer.New(&ast.Source{Name: "property.graphql", Input: num})
			tok, err := l.ReadToken()
			if err != nil {
				t.Fatalf("%q at EOF failed to lex: %v", num, err)
			}
			if tok.Value != num {
				t.Fatalf("%q at EOF lexed as %q; wanted %q", num, tok.Value, num)
			}
			return
		}
		// Printable ASCII byte immediately following the number.
		next := byte(rapid.Uint8Range(0x20, 0x7e).Draw(t, "next"))

		input := num + string(next)
		l := lexer.New(&ast.Source{Name: "property.graphql", Input: input})
		tok, err := l.ReadToken()

		isDigit := next >= '0' && next <= '9'
		isNameStart := next == '_' || (next >= 'A' && next <= 'Z') || (next >= 'a' && next <= 'z')

		// A digit after "0"/"-0" is rejected; after other ints/floats it extends the number.
		if isDigit {
			if num == "0" || num == "-0" {
				if err == nil {
					t.Fatalf("%q lexed as %q; wanted error for digit after 0", input, tok.Value)
				}
			} else if err != nil || tok.Value != input {
				t.Fatalf("%q got (%q, %v); wanted extended number %q", input, tok.Value, err, input)
			}
			return
		}

		// "." or NameStart immediately after a number is forbidden by the lookahead rule
		// (an incomplete ".<EOF>" or "e<EOF>" after an int also fails).
		if next == '.' || isNameStart {
			if err == nil {
				t.Fatalf("%q lexed as %q; wanted error for forbidden lookahead %q", input, tok.Value, next)
			}
			return
		}

		if err != nil {
			t.Fatalf("%q failed to lex first token: %v", input, err)
		}
		if tok.Value != num {
			t.Fatalf("%q lexed as %q; wanted %q", input, tok.Value, num)
		}
	})
}
