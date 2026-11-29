// Package jsjson reads and writes JSON the way JavaScript does: JSON.parse with V8's error messages and the key order
// of a JavaScript object, and JSON.stringify's output, so the config's errors, the baseline and the JSON output read
// as they would from a JavaScript tool.
package jsjson

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Value is a parsed JSON value: nil (null), bool, float64, string, []Value or *Object.
type Value = any

// Object is a JSON object in the order a JavaScript object enumerates its keys: array-index keys first, ascending,
// then the others in the order they first appeared. A repeated key keeps its first place and its last value.
type Object struct {
	keys   []string
	values map[string]Value
}

// Keys are the object's keys in enumeration order.
func (o *Object) Keys() []string {
	index := make([]string, 0)
	named := make([]string, 0, len(o.keys))
	for _, key := range o.keys {
		if _, ok := arrayIndex(key); ok {
			index = append(index, key)
		} else {
			named = append(named, key)
		}
	}
	if len(index) == 0 {
		return named
	}
	sort.SliceStable(index, func(a, b int) bool {
		x, _ := arrayIndex(index[a])
		y, _ := arrayIndex(index[b])
		return x < y
	})
	return append(index, named...)
}

// Get returns the value of a key and whether the object has it.
func (o *Object) Get(key string) (Value, bool) {
	value, ok := o.values[key]
	return value, ok
}

// Len is the number of keys.
func (o *Object) Len() int { return len(o.keys) }

func (o *Object) set(key string, value Value) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// arrayIndex reports whether a key is a canonical array index (0 … 2³²−2), as JavaScript orders such keys first.
func arrayIndex(key string) (uint64, bool) {
	if key == "" || len(key) > 10 || (len(key) > 1 && key[0] == '0') {
		return 0, false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < '0' || key[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(key, 10, 64)
	if err != nil || n >= math.MaxUint32 {
		return 0, false
	}
	return n, true
}

// SyntaxError is a JSON.parse failure; its message is V8's.
type SyntaxError struct{ Message string }

func (e *SyntaxError) Error() string { return e.Message }

// Parse is JSON.parse on the UTF-8 text of a file. Invalid UTF-8 reads as U+FFFD, as Node decodes it; a lone
// surrogate escape becomes U+FFFD too, which JavaScript would keep.
func Parse(data []byte) (Value, error) {
	p := &parser{src: toUnits(data)}
	value, err := p.document()
	if err != nil {
		return nil, err
	}
	return value, nil
}

func toUnits(data []byte) []uint16 {
	units := make([]uint16, 0, len(data))
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		data = data[size:]
		if r >= 0x10000 {
			a, b := utf16.EncodeRune(r)
			units = append(units, uint16(a), uint16(b))
		} else {
			units = append(units, uint16(r))
		}
	}
	return units
}

func fromUnits(units []uint16) string { return string(utf16.Decode(units)) }

type parser struct {
	src []uint16
	pos int
}

const maxContext = 10

func (p *parser) fail(message string, pos int) error {
	line, column := 1, 1
	for i := 0; i < pos && i < len(p.src); i++ {
		if p.src[i] == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return &SyntaxError{fmt.Sprintf("%s at position %d (line %d column %d)", message, pos, line, column)}
}

func (p *parser) end() error { return &SyntaxError{"Unexpected end of JSON input"} }

// unexpected is V8's message for a character that cannot start or continue a value, with the source around it.
func (p *parser) unexpected(pos int) error {
	if pos >= len(p.src) {
		return p.end()
	}
	switch c := p.src[pos]; {
	case c == '"':
		return p.fail("Unexpected string in JSON", pos)
	case c == '-' || (c >= '0' && c <= '9'):
		return p.fail("Unexpected number in JSON", pos)
	}
	token := fromUnits(p.src[pos : pos+1])
	length := len(p.src)
	var context string
	switch {
	case length < 2*maxContext+1:
		context = `"` + fromUnits(p.src) + `"`
	case pos < maxContext:
		context = `"` + fromUnits(p.src[:pos+maxContext]) + `"...`
	case pos < length-maxContext:
		context = `..."` + fromUnits(p.src[pos-maxContext:pos+maxContext]) + `"...`
	default:
		context = `..."` + fromUnits(p.src[pos-maxContext:]) + `"`
	}
	return &SyntaxError{fmt.Sprintf("Unexpected token '%s', %s is not valid JSON", token, context)}
}

func (p *parser) skip() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *parser) peek() (uint16, bool) {
	if p.pos >= len(p.src) {
		return 0, false
	}
	return p.src[p.pos], true
}

func (p *parser) document() (Value, error) {
	p.skip()
	value, err := p.value()
	if err != nil {
		return nil, err
	}
	p.skip()
	if p.pos < len(p.src) {
		return nil, p.fail("Unexpected non-whitespace character after JSON", p.pos)
	}
	return value, nil
}

func (p *parser) value() (Value, error) {
	c, ok := p.peek()
	if !ok {
		return nil, p.end()
	}
	switch {
	case c == '"':
		return p.string()
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	case c == '{':
		return p.object()
	case c == '[':
		return p.array()
	case c == 't':
		return true, p.literal("true")
	case c == 'f':
		return false, p.literal("false")
	case c == 'n':
		return nil, p.literal("null")
	}
	return nil, p.unexpected(p.pos)
}

func (p *parser) literal(word string) error {
	for i := 0; i < len(word); i++ {
		c, ok := p.peek()
		if !ok {
			return p.end()
		}
		if c != uint16(word[i]) {
			return p.unexpected(p.pos)
		}
		p.pos++
	}
	return nil
}

func (p *parser) digits() int {
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}
	return p.pos - start
}

func (p *parser) number() (Value, error) {
	start := p.pos
	if p.src[p.pos] == '-' {
		p.pos++
		if c, ok := p.peek(); !ok || c < '0' || c > '9' {
			return nil, p.fail("No number after minus sign in JSON", p.pos)
		}
	}
	if p.src[p.pos] == '0' {
		p.pos++
		if c, ok := p.peek(); ok && c >= '0' && c <= '9' {
			return nil, p.fail("Unexpected number in JSON", p.pos)
		}
	} else {
		p.digits()
	}
	if c, ok := p.peek(); ok && c == '.' {
		p.pos++
		if p.digits() == 0 {
			return nil, p.fail("Unterminated fractional number in JSON", p.pos)
		}
	}
	if c, ok := p.peek(); ok && (c == 'e' || c == 'E') {
		p.pos++
		if c, ok := p.peek(); ok && (c == '+' || c == '-') {
			p.pos++
		}
		if p.digits() == 0 {
			return nil, p.fail("Exponent part is missing a number in JSON", p.pos)
		}
	}
	text := fromUnits(p.src[start:p.pos])
	value, err := strconv.ParseFloat(text, 64)
	if err != nil && !isRange(err) {
		return nil, p.fail("Unexpected number in JSON", start)
	}
	return value, nil
}

func isRange(err error) bool {
	numError, ok := err.(*strconv.NumError)
	return ok && numError.Err == strconv.ErrRange
}

func hexValue(c uint16) (uint16, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func (p *parser) string() (string, error) {
	p.pos++ // the opening quote
	var out []uint16
	for {
		c, ok := p.peek()
		if !ok {
			return "", p.fail("Unterminated string in JSON", p.pos)
		}
		switch {
		case c == '"':
			p.pos++
			return fromUnits(out), nil
		case c < 0x20:
			return "", p.fail("Bad control character in string literal in JSON", p.pos)
		case c == '\\':
			p.pos++
			e, ok := p.peek()
			if !ok {
				return "", p.end()
			}
			switch e {
			case '"', '\\', '/':
				out = append(out, e)
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'u':
				var code uint16
				for i := 1; i <= 4; i++ {
					if p.pos+i >= len(p.src) {
						return "", p.fail("Bad Unicode escape in JSON", p.pos+i)
					}
					digit, ok := hexValue(p.src[p.pos+i])
					if !ok {
						return "", p.fail("Bad Unicode escape in JSON", p.pos+i)
					}
					code = code<<4 | digit
				}
				out = append(out, code)
				p.pos += 4
			default:
				if p.src[p.pos] >= 0xD800 && p.src[p.pos] <= 0xDFFF {
					// V8 reports half of a surrogate pair after a backslash as an unexpected token.
					return "", p.unexpected(p.pos)
				}
				return "", p.fail("Bad escaped character in JSON", p.pos)
			}
			p.pos++
		default:
			out = append(out, c)
			p.pos++
		}
	}
}

func (p *parser) object() (Value, error) {
	p.pos++
	object := &Object{values: map[string]Value{}}
	p.skip()
	if c, ok := p.peek(); ok && c == '}' {
		p.pos++
		return object, nil
	} else if !ok || c != '"' {
		return nil, p.fail("Expected property name or '}' in JSON", p.pos)
	}
	for {
		key, err := p.string()
		if err != nil {
			return nil, err
		}
		p.skip()
		if c, ok := p.peek(); !ok || c != ':' {
			return nil, p.fail("Expected ':' after property name in JSON", p.pos)
		}
		p.pos++
		p.skip()
		value, err := p.value()
		if err != nil {
			return nil, err
		}
		object.set(key, value)
		p.skip()
		c, ok := p.peek()
		if ok && c == '}' {
			p.pos++
			return object, nil
		}
		if !ok || c != ',' {
			return nil, p.fail("Expected ',' or '}' after property value in JSON", p.pos)
		}
		p.pos++
		p.skip()
		if c, ok := p.peek(); !ok || c != '"' {
			return nil, p.fail("Expected double-quoted property name in JSON", p.pos)
		}
	}
}

func (p *parser) array() (Value, error) {
	p.pos++
	list := make([]Value, 0)
	p.skip()
	if c, ok := p.peek(); ok && c == ']' {
		p.pos++
		return list, nil
	}
	for {
		value, err := p.value()
		if err != nil {
			return nil, err
		}
		list = append(list, value)
		p.skip()
		c, ok := p.peek()
		if ok && c == ']' {
			p.pos++
			return list, nil
		}
		if !ok || c != ',' {
			return nil, p.fail("Expected ',' or ']' after array element in JSON", p.pos)
		}
		p.pos++
		p.skip()
	}
}

// TypeOf is JavaScript's typeof of a parsed value: "object" for null, arrays and objects.
func TypeOf(value Value) string {
	switch value.(type) {
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	}
	return "object"
}

// trimSpace is String.prototype.trim: Unicode white space, line terminators and the BOM.
func trimSpace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch r {
		case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
			return true
		}
		return r >= 0x2000 && r <= 0x200A
	})
}

// Trim is String.prototype.trim.
func Trim(s string) string { return trimSpace(s) }
