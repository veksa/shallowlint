package jsjson

import (
	"strings"
	"testing"
)

// The messages are those of Node's JSON.parse (V8).
func TestParseMessagesAreV8s(t *testing.T) {
	cases := [][2]string{
		{"", "Unexpected end of JSON input"},
		{"{", "Expected property name or '}' in JSON at position 1 (line 1 column 2)"},
		{"[1,]", `Unexpected token ']', "[1,]" is not valid JSON`},
		{`{"a" 1}`, "Expected ':' after property name in JSON at position 5 (line 1 column 6)"},
		{`{"a":1 "b"}`, "Expected ',' or '}' after property value in JSON at position 7 (line 1 column 8)"},
		{"-", "No number after minus sign in JSON at position 1 (line 1 column 2)"},
		{"01", "Unexpected number in JSON at position 1 (line 1 column 2)"},
		{"1.", "Unterminated fractional number in JSON at position 2 (line 1 column 3)"},
		{"1e", "Exponent part is missing a number in JSON at position 2 (line 1 column 3)"},
		{`"abc`, "Unterminated string in JSON at position 4 (line 1 column 5)"},
		{"\"\x01\"", "Bad control character in string literal in JSON at position 1 (line 1 column 2)"},
		{`"\x"`, "Bad escaped character in JSON at position 2 (line 1 column 3)"},
		{`"\u12G4"`, "Bad Unicode escape in JSON at position 5 (line 1 column 6)"},
		{"1 2", "Unexpected non-whitespace character after JSON at position 2 (line 1 column 3)"},
		{"[1 2]", "Expected ',' or ']' after array element in JSON at position 3 (line 1 column 4)"},
		{"tru", "Unexpected end of JSON input"},
		{"trUe", `Unexpected token 'U', "trUe" is not valid JSON`},
		{"[\"a\",\n x]", "Unexpected token 'x', \"[\"a\",\n x]\" is not valid JSON"},
		{`{"aaaaaaaaaaaaaaaaaaaaaaaa": nul}`, `Unexpected token '}', ..."aaaa": nul}" is not valid JSON`},
		{"[t-0]", "Unexpected number in JSON at position 2 (line 1 column 3)"},
		{`[1,"a""b"]`, "Expected ',' or ']' after array element in JSON at position 6 (line 1 column 7)"},
		{`{"a":t"b"}`, "Unexpected string in JSON at position 6 (line 1 column 7)"},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c[0]))
		if err == nil || err.Error() != c[1] {
			t.Errorf("%q: got %v, want %q", c[0], err, c[1])
		}
	}
}

func TestObjectKeysInJavaScriptOrder(t *testing.T) {
	value, err := Parse([]byte(`{"b": 1, "10": 2, "a": 3, "2": 4, "b": 5, "01": 6, "4294967295": 7, "4294967294": 8}`))
	if err != nil {
		t.Fatal(err)
	}
	object := value.(*Object)
	if got := strings.Join(object.Keys(), " "); got != "2 10 4294967294 b a 01 4294967295" {
		t.Errorf("keys %s", got)
	}
	if b, _ := object.Get("b"); b != 5.0 {
		t.Errorf("duplicate keeps the last value, got %v", b)
	}
	if TypeOf(value) != "object" || TypeOf([]Value{}) != "object" || TypeOf(nil) != "object" || TypeOf("") != "string" {
		t.Error("TypeOf")
	}
}

func TestFormatNumberIsJavaScripts(t *testing.T) {
	tenth, fifth := 0.1, 0.2
	numbers := []float64{1e21, 1e-7, 123.456, tenth + fifth, 5e-324, 1 << 53, 1.5e300}
	var got []string
	for _, n := range numbers {
		got = append(got, FormatNumber(n))
	}
	want := "1e+21 1e-7 123.456 0.30000000000000004 5e-324 9007199254740992 1.5e+300"
	if strings.Join(got, " ") != want {
		t.Errorf("got %v", got)
	}
}

func TestMarshalLeavesLineSeparatorsAndHTML(t *testing.T) {
	data, err := Marshal("a\u2028b\u2029<&> \\u2028")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "\"a\u2028b\u2029<&> \\\\u2028\"" {
		t.Errorf("got %s", data)
	}
	indented, _ := MarshalIndent(map[string][]int{"a": {1}}, "")
	if string(indented) != "{\n  \"a\": [\n    1\n  ]\n}" {
		t.Errorf("indented %q", indented)
	}
}

func TestTrimIsJavaScripts(t *testing.T) {
	if got := Trim("\ufeff\u00a0 x \u2028\u3000"); got != "x" {
		t.Errorf("got %q", got)
	}
}
