package jsjson

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Marshal is JSON.stringify(value): compact. Nil slices must not reach it — JavaScript has no nil array, so they
// would come out as null.
func Marshal(value any) ([]byte, error) { return encode(value, "", "") }

// MarshalIndent is JSON.stringify(value, null, 2); every line after the first starts with prefix.
func MarshalIndent(value any, prefix string) ([]byte, error) { return encode(value, prefix, "  ") }

// MarshalLike is JSON.stringify(value, null, indent) with the indent of another JSON text.
func MarshalLike(other []byte, value any) ([]byte, error) { return encode(value, "", IndentOf(other)) }

// IndentOf is what a JSON text is indented with, two spaces when nothing in it is.
func IndentOf(text []byte) string {
	if found := indented.FindSubmatch(text); found != nil {
		return string(found[1])
	}
	return "  "
}

var indented = regexp.MustCompile(`(?m)^([ \t]+)\S`)

func encode(value any, prefix, indent string) ([]byte, error) {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if indent != "" {
		encoder.SetIndent(prefix, indent)
	}
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return unescapeSeparators(bytes.TrimSuffix(b.Bytes(), []byte("\n"))), nil
}

// unescapeSeparators writes U+2028 and U+2029 as they are, as JSON.stringify does; encoding/json escapes them.
// Only real escapes are touched: `\\u2028` is a backslash and the text `u2028`.
func unescapeSeparators(out []byte) []byte {
	if !bytes.Contains(out, []byte(`\u202`)) {
		return out
	}
	result := make([]byte, 0, len(out))
	for i := 0; i < len(out); i++ {
		if out[i] != '\\' || i+1 >= len(out) {
			result = append(result, out[i])
			continue
		}
		if out[i+1] == 'u' && i+5 < len(out) && string(out[i+2:i+5]) == "202" && (out[i+5] == '8' || out[i+5] == '9') {
			if out[i+5] == '8' {
				result = append(result, "\u2028"...)
			} else {
				result = append(result, "\u2029"...)
			}
			i += 5
			continue
		}
		result = append(result, out[i], out[i+1])
		i++
	}
	return result
}

// FormatNumber is how JavaScript writes a number as text: `String(value)`.
func FormatNumber(value float64) string {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	case value == 0:
		return "0"
	}
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	// Shortest round-trip digits and the exponent, then the layout of Number::toString (ECMA-262 §6.1.6.1.20).
	scientific := strconv.FormatFloat(value, 'e', -1, 64)
	mantissa, exponent, _ := strings.Cut(scientific, "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	e, _ := strconv.Atoi(exponent)
	k := len(digits)
	n := e + 1
	switch {
	case k <= n && n <= 21:
		return sign + digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return sign + digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	exp := strconv.Itoa(n - 1)
	if n-1 >= 0 {
		exp = "+" + exp
	}
	if k == 1 {
		return sign + digits + "e" + exp
	}
	return sign + digits[:1] + "." + digits[1:] + "e" + exp
}

// NewObject is an empty object.
func NewObject() *Object { return &Object{values: map[string]Value{}} }

// Set sets a key: a new key goes last, an existing one keeps its place.
func (o *Object) Set(key string, value Value) { o.set(key, value) }

// MarshalJSON writes the object in JavaScript's key order, with numbers as JavaScript writes them.
func (o *Object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	if err := writeValue(&b, o); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeValue(b *bytes.Buffer, value Value) error {
	switch v := value.(type) {
	case *Object:
		b.WriteByte('{')
		for i, key := range v.Keys() {
			if i > 0 {
				b.WriteByte(',')
			}
			name, err := Marshal(key)
			if err != nil {
				return err
			}
			b.Write(name)
			b.WriteByte(':')
			if err := writeValue(b, v.values[key]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	case []Value:
		b.WriteByte('[')
		for i, element := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeValue(b, element); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case float64:
		b.WriteString(FormatNumber(v))
	default:
		out, err := Marshal(v)
		if err != nil {
			return err
		}
		b.Write(out)
	}
	return nil
}
