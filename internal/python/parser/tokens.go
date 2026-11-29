package parser

import (
	"fmt"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type kind uint8

const (
	tEOF kind = iota
	tName
	tNumber
	tString
	tOp
	tNewline
	tIndent
	tDedent
)

type span struct{ start, end int }

type token struct {
	kind kind
	// text is the name, the operator, or the string's prefix letters.
	text  string
	start int
	end   int
	// For a string: where the text between the quotes starts and ends, its fields, and its flags.
	inner  span
	fields []span
	escape bool
}

// Error is a syntax error at a byte offset.
type Error struct {
	Offset  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("offset %d: %s", e.Offset, e.Message) }

type tokenizer struct {
	src    string
	i      int
	tokens []token
	indent []int
	depth  int
	// inline: the source is the inside of brackets (an f-string field), where newlines mean nothing.
	inline bool
}

// tokenize splits src[start:end] into tokens. Offsets are into src.
func tokenize(src string, start, end int, inline bool) ([]token, error) {
	t := &tokenizer{src: src[:end], i: start, indent: []int{0}, inline: inline}
	if inline {
		t.depth = 1
	}
	if err := t.run(); err != nil {
		return nil, err
	}
	return t.tokens, nil
}

func (t *tokenizer) fail(offset int, format string, args ...any) error {
	return &Error{Offset: offset, Message: fmt.Sprintf(format, args...)}
}

func (t *tokenizer) emit(k kind, text string, start, end int) {
	t.tokens = append(t.tokens, token{kind: k, text: text, start: start, end: end})
}

// lastIsLogical: the last token ends a logical line's content, so a newline closes it.
func (t *tokenizer) lastIsLogical() bool {
	if len(t.tokens) == 0 {
		return false
	}
	switch t.tokens[len(t.tokens)-1].kind {
	case tNewline, tIndent, tDedent:
		return false
	}
	return true
}

func (t *tokenizer) run() error {
	src := t.src
	if t.i == 0 && len(src) >= 3 && src[:3] == "\xef\xbb\xbf" {
		t.i = 3
	}
	atLineStart := !t.inline
	for {
		if atLineStart {
			atLineStart = false
			if err := t.lineStart(); err != nil {
				return err
			}
			continue
		}
		if t.i >= len(src) {
			break
		}
		c := src[t.i]
		switch {
		case c == ' ' || c == '\t' || c == '\f':
			t.i++
		case c == '\r' || c == '\n':
			start := t.i
			t.newline()
			if t.depth == 0 {
				if t.lastIsLogical() {
					t.emit(tNewline, "", start, start)
				}
				atLineStart = true
			}
		case c == '#':
			for t.i < len(src) && src[t.i] != '\n' && src[t.i] != '\r' {
				t.i++
			}
		case c == '\\':
			j := t.i + 1
			if j < len(src) && (src[j] == '\n' || src[j] == '\r') {
				t.i = j
				t.newline()
				continue
			}
			if j >= len(src) {
				// A backslash at the end of the file joins nothing.
				t.i = j
				continue
			}
			return t.fail(t.i, "unexpected character after line continuation")
		case c >= '0' && c <= '9' || c == '.' && t.i+1 < len(src) && src[t.i+1] >= '0' && src[t.i+1] <= '9':
			t.number()
		case c == '"' || c == '\'':
			if err := t.str(t.i, t.i); err != nil {
				return err
			}
		case isNameStart(c) || c >= 0x80:
			start := t.i
			r, size := utf8.DecodeRuneInString(src[t.i:])
			if c >= 0x80 && !isNameRune(r, true) {
				return t.fail(t.i, "invalid character %q", r)
			}
			t.i += size
			for t.i < len(src) {
				r, size := utf8.DecodeRuneInString(src[t.i:])
				if !isNameRune(r, false) {
					break
				}
				t.i += size
			}
			if t.i < len(src) && (src[t.i] == '"' || src[t.i] == '\'') && isPrefix(src[start:t.i]) {
				if err := t.str(start, t.i); err != nil {
					return err
				}
				continue
			}
			t.emit(tName, identifier(src[start:t.i]), start, t.i)
		default:
			if err := t.operator(); err != nil {
				return err
			}
		}
	}
	if t.inline {
		return nil
	}
	if t.lastIsLogical() {
		t.emit(tNewline, "", len(src), len(src))
	}
	for len(t.indent) > 1 {
		t.indent = t.indent[:len(t.indent)-1]
		t.emit(tDedent, "", len(src), len(src))
	}
	t.emit(tEOF, "", len(src), len(src))
	return nil
}

func (t *tokenizer) newline() {
	if t.src[t.i] == '\r' && t.i+1 < len(t.src) && t.src[t.i+1] == '\n' {
		t.i++
	}
	t.i++
}

// lineStart reads a line's indentation and emits INDENT or DEDENT tokens; blank and comment lines change nothing.
func (t *tokenizer) lineStart() error {
	src := t.src
	for {
		col := 0
		j := t.i
		for j < len(src) {
			switch src[j] {
			case ' ':
				col++
			case '\t':
				col = (col/8 + 1) * 8
			case '\f':
				col = 0
			default:
				goto measured
			}
			j++
		}
	measured:
		if j >= len(src) {
			t.i = j
			return nil
		}
		switch src[j] {
		case '#':
			for j < len(src) && src[j] != '\n' && src[j] != '\r' {
				j++
			}
			t.i = j
			if j >= len(src) {
				return nil
			}
			t.newline()
			continue
		case '\n', '\r':
			t.i = j
			t.newline()
			continue
		case '\\':
			// A continuation line that starts the logical line: its indentation is the one that counts.
			if j+1 < len(src) && (src[j+1] == '\n' || src[j+1] == '\r') {
				t.i = j + 1
				t.newline()
				t.applyIndent(col, j)
				return nil
			}
		}
		t.i = j
		return t.applyIndent(col, j)
	}
}

func (t *tokenizer) applyIndent(col, at int) error {
	top := t.indent[len(t.indent)-1]
	if col > top {
		t.indent = append(t.indent, col)
		t.emit(tIndent, "", at, at)
		return nil
	}
	for col < t.indent[len(t.indent)-1] {
		t.indent = t.indent[:len(t.indent)-1]
		t.emit(tDedent, "", at, at)
	}
	if col != t.indent[len(t.indent)-1] {
		return t.fail(at, "unindent does not match any outer indentation level")
	}
	return nil
}

func isNameStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isNameRune(r rune, first bool) bool {
	if r == '_' || r < 0x80 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
		return true
	}
	if r < 0x80 {
		return !first && r >= '0' && r <= '9'
	}
	if unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Other_ID_Start, r) {
		return true
	}
	return !first && (unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Nd, r) ||
		unicode.Is(unicode.Pc, r) || unicode.Is(unicode.Other_ID_Continue, r))
}

// isPrefix: letters that may open a string literal.
func isPrefix(s string) bool {
	if len(s) > 2 {
		return false
	}
	seen := map[byte]bool{}
	for i := 0; i < len(s); i++ {
		c := s[i] | 0x20
		switch c {
		case 'r', 'b', 'u', 'f', 't':
		default:
			return false
		}
		if seen[c] {
			return false
		}
		seen[c] = true
	}
	if len(s) == 2 && (seen['u'] || seen['b'] && (seen['f'] || seen['t']) || seen['f'] && seen['t']) {
		return false
	}
	return true
}

func (t *tokenizer) number() {
	src := t.src
	start := t.i
	isDigit := func(c byte) bool {
		return c >= '0' && c <= '9' || c == '_' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
	}
	if src[t.i] == '0' && t.i+1 < len(src) && (src[t.i+1]|0x20 == 'x' || src[t.i+1]|0x20 == 'o' || src[t.i+1]|0x20 == 'b') {
		t.i += 2
		for t.i < len(src) && isDigit(src[t.i]) {
			t.i++
		}
	} else {
		decimal := func() {
			for t.i < len(src) && (src[t.i] >= '0' && src[t.i] <= '9' || src[t.i] == '_') {
				t.i++
			}
		}
		decimal()
		if t.i < len(src) && src[t.i] == '.' {
			t.i++
			decimal()
		}
		if t.i < len(src) && src[t.i]|0x20 == 'e' {
			j := t.i + 1
			if j < len(src) && (src[j] == '+' || src[j] == '-') {
				j++
			}
			if j < len(src) && src[j] >= '0' && src[j] <= '9' {
				t.i = j
				decimal()
			}
		}
		if t.i < len(src) && src[t.i]|0x20 == 'j' {
			t.i++
		}
	}
	t.emit(tNumber, src[start:t.i], start, t.i)
}

var operators3 = map[string]bool{"**=": true, "//=": true, ">>=": true, "<<=": true, "...": true, "!=": false}
var operators2 = map[string]bool{
	"**": true, "//": true, ">>": true, "<<": true, "<=": true, ">=": true, "==": true, "!=": true, "->": true,
	":=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true, "&=": true, "|=": true, "^=": true,
	"@=": true,
}

func (t *tokenizer) operator() error {
	src := t.src
	start := t.i
	if t.i+3 <= len(src) && operators3[src[t.i:t.i+3]] {
		t.i += 3
		t.emit(tOp, src[start:t.i], start, t.i)
		return nil
	}
	if t.i+2 <= len(src) && operators2[src[t.i:t.i+2]] {
		t.i += 2
		t.emit(tOp, src[start:t.i], start, t.i)
		return nil
	}
	c := src[t.i]
	switch c {
	case '(', '[', '{':
		t.depth++
	case ')', ']', '}':
		if t.depth > 0 {
			t.depth--
		}
	case '+', '-', '*', '/', '%', '&', '|', '^', '~', '<', '>', '=', '.', ',', ':', ';', '@', '!':
	default:
		r, _ := utf8.DecodeRuneInString(src[t.i:])
		return t.fail(t.i, "invalid character %q", r)
	}
	t.i++
	t.emit(tOp, src[start:t.i], start, t.i)
	return nil
}

// str reads a string literal whose prefix starts at start and whose quote is at quote.
func (t *tokenizer) str(start, quote int) error {
	prefix := t.src[start:quote]
	raw, formatted := false, false
	for i := 0; i < len(prefix); i++ {
		switch prefix[i] | 0x20 {
		case 'r':
			raw = true
		case 'f', 't':
			formatted = true
		}
	}
	tok := token{kind: tString, text: prefix, start: start}
	end, err := t.scanString(quote, raw, formatted, &tok)
	if err != nil {
		return err
	}
	tok.end = end
	t.i = end
	t.tokens = append(t.tokens, tok)
	return nil
}

// scanString scans a string from its opening quote and returns the offset after its closing quote. With tok, it
// records the inner span, the escapes and the fields there.
func (t *tokenizer) scanString(quote int, raw, formatted bool, tok *token) (int, error) {
	src := t.src
	q := src[quote]
	triple := quote+2 < len(src) && src[quote+1] == q && src[quote+2] == q
	i := quote + 1
	if triple {
		i = quote + 3
	}
	innerStart := i
	for {
		if i >= len(src) {
			return 0, t.fail(quote, "unterminated string literal")
		}
		c := src[i]
		switch {
		case c == q && (!triple || i+2 < len(src) && src[i+1] == q && src[i+2] == q):
			if tok != nil {
				tok.inner = span{innerStart, i}
			}
			if triple {
				return i + 3, nil
			}
			return i + 1, nil
		case c == '\\':
			if tok != nil {
				tok.escape = true
			}
			if !raw && formatted && i+2 < len(src) && src[i+1] == 'N' && src[i+2] == '{' {
				// A named escape, \N{...}, holds braces that open no field.
				j := i + 3
				for j < len(src) && src[j] != '}' && src[j] != q && src[j] != '\n' {
					j++
				}
				i = j + 1
				continue
			}
			if formatted && i+1 < len(src) && (src[i+1] == '{' || src[i+1] == '}') {
				// A backslash does not escape a brace: `\{x}` is a backslash and a field.
				i++
				continue
			}
			i += 2
			if i-1 < len(src) && src[i-1] == '\r' && i < len(src) && src[i] == '\n' {
				i++
			}
		case (c == '\n' || c == '\r') && !triple:
			return 0, t.fail(quote, "unterminated string literal")
		case formatted && c == '{':
			if i+1 < len(src) && src[i+1] == '{' {
				i += 2
				continue
			}
			end, err := t.scanField(i+1, tok)
			if err != nil {
				return 0, err
			}
			i = end
		default:
			i++
		}
	}
}

// scanField scans an f-string replacement field from after its `{` and returns the offset after its `}`. The
// expression's span, and those of the fields nested in its format spec, go to tok.
func (t *tokenizer) scanField(i int, tok *token) (int, error) {
	src := t.src
	start := i
	exprEnd := -1
	depth := 0
	record := func(end int) {
		if exprEnd < 0 {
			exprEnd = end
			if tok != nil {
				tok.fields = append(tok.fields, span{start, end})
			}
		}
	}
	for i < len(src) {
		c := src[i]
		switch {
		case c == '(' || c == '[' || c == '{':
			depth++
			i++
		case c == ')' || c == ']':
			depth--
			i++
		case c == '}':
			if depth == 0 {
				record(i)
				return i + 1, nil
			}
			depth--
			i++
		case c == '"' || c == '\'':
			if exprEnd >= 0 {
				i++
				continue
			}
			end, err := t.scanString(i, false, false, nil)
			if err != nil {
				return 0, err
			}
			i = end
		case exprEnd < 0 && (isNameStart(c) || c >= 0x80):
			j := i
			for j < len(src) && (isNameStart(src[j]) || src[j] >= '0' && src[j] <= '9' || src[j] >= 0x80) {
				j++
			}
			if j < len(src) && (src[j] == '"' || src[j] == '\'') && isPrefix(src[i:j]) {
				raw, formatted := false, false
				for k := i; k < j; k++ {
					switch src[k] | 0x20 {
					case 'r':
						raw = true
					case 'f', 't':
						formatted = true
					}
				}
				end, err := t.scanString(j, raw, formatted, nil)
				if err != nil {
					return 0, err
				}
				i = end
				continue
			}
			i = j
		case c == '#' && exprEnd < 0:
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case depth == 0 && c == '!' && (i+1 >= len(src) || src[i+1] != '='):
			record(i)
			i++
		case depth == 0 && c == '=' && exprEnd < 0 && (i+1 >= len(src) || src[i+1] != '=') && i > start &&
			!isOperatorByte(src[i-1]):
			// The `=` of a self-documenting field, `{x=}`.
			k := i + 1
			for k < len(src) && (src[k] == ' ' || src[k] == '\t' || src[k] == '\\' || src[k] == '\n' || src[k] == '\r' ||
				src[k] == '#') {
				if src[k] == '#' {
					for k < len(src) && src[k] != '\n' {
						k++
					}
					continue
				}
				k++
			}
			if k < len(src) && (src[k] == '}' || src[k] == '!' || src[k] == ':') {
				record(i)
			}
			i++
		case depth == 0 && c == ':':
			record(i)
			// The format spec: text with fields of its own, up to this field's `}`.
			i++
			for i < len(src) {
				switch src[i] {
				case '{':
					end, err := t.scanField(i+1, tok)
					if err != nil {
						return 0, err
					}
					i = end
					continue
				case '}':
					return i + 1, nil
				case '\n':
					// Allowed only in a triple-quoted string; the outer scan finds the error otherwise.
				}
				i++
			}
		default:
			i++
		}
	}
	return 0, t.fail(start, "f-string: expecting '}'")
}

func isOperatorByte(c byte) bool {
	switch c {
	case '=', '!', '<', '>':
		return true
	}
	return false
}

// identifier returns a name as Python sees it: non-ASCII names are NFKC-normalized, so `ｗｉｄｔｈ` is `width`.
func identifier(name string) string {
	for i := 0; i < len(name); i++ {
		if name[i] >= 0x80 {
			return norm.NFKC.String(name)
		}
	}
	return name
}
