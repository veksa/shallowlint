package clones

import (
	"cmp"
	"slices"

	"github.com/veksa/shallowlint/internal/model"
)

// LongFloor is the fewest lines of its own a function must have to be listed; the rule's limit can only be higher.
const LongFloor = 60

// decisionWords start a branch or a loop, by language; "" is for all of them.
var decisionWords = map[string]map[string]bool{
	"":       {"if": true, "for": true, "while": true, "catch": true},
	"python": {"elif": true, "except": true, "and": true, "or": true},
	"csharp": {"foreach": true},
	"swift":  {"guard": true, "repeat": true},
	"rust":   {"loop": true},
}

// switchWords start a block of which one arm runs.
var switchWords = map[string]map[string]bool{
	"ts":     {"switch": true},
	"go":     {"switch": true, "select": true},
	"csharp": {"switch": true},
	"swift":  {"switch": true},
	"rust":   {"match": true},
	"kotlin": {"when": true},
}

// length is how much of a function there is to read: its lines, and the branches and loops in them.
type length struct{ lines, decisions int }

// measure reads how long the functions of one file are.
type measure struct {
	tokens   []token
	language string
	// inner are the functions of the file by the index their body starts at.
	inner map[int]span
}

// longFunctions are the functions of a file with at least LongFloor lines of their own. The functions inside a function
// are left out of it: a factory that returns ten short ones is a module, not a long function. The arms of a switch are
// read one at a time, so only the longest counts: a function that hands each kind of a node on is as long as that.
func longFunctions(file string, tokens []token, spans []span, language string) []model.LongFunction {
	m := measure{tokens: tokens, language: language, inner: map[int]span{}}
	for _, s := range spans {
		m.inner[s.open] = s
	}
	var long []model.LongFunction
	for _, s := range spans {
		if s.endLine-s.line+1 < LongFloor {
			continue
		}
		less := m.own(s.open, s.open+len(s.tokens), s.open)
		if lines := s.endLine - s.line + 1 - less.lines; lines >= LongFloor {
			long = append(long, model.LongFunction{File: file, Name: s.name, Within: s.within, Line: s.line, Lines: lines,
				Decisions: less.decisions})
		}
	}
	slices.SortStableFunc(long, func(a, b model.LongFunction) int { return cmp.Compare(a.Line, b.Line) })
	return long
}

// own reads the tokens from one index to another: the lines in them that are not to be counted, and the decisions that
// are. self is where the function's own body starts.
func (m measure) own(from, to, self int) length {
	var found length
	for i := from; i < to; i++ {
		if inner, ok := m.inner[i]; ok && i != self {
			found.lines += max(0, inner.endLine-inner.line-1)
			// An empty body starts at its closing brace.
			i += max(0, len(inner.tokens)-1)
			continue
		}
		if open, end := m.switchAt(i, to); end > 0 {
			longest := m.longestArm(open+1, end, self)
			found.lines += max(0, m.tokens[end].line-m.tokens[open].line-1-longest.lines)
			found.decisions += m.own(i+1, open, self).decisions + longest.decisions
			i = end
			continue
		}
		if m.decides(i) {
			found.decisions++
		}
	}
	return found
}

// switchAt finds the braces of the block a switch at an index starts; end is 0 when none does.
func (m measure) switchAt(at, to int) (open, end int) {
	if t := m.tokens[at]; t.kind != name || !switchWords[m.language][t.value] || at > 0 && m.tokens[at-1].value == "." {
		return 0, 0
	}
	depth := 0
	for i := at + 1; i < to; i++ {
		switch m.tokens[i].value {
		case "(", "[":
			depth++
		case ")", "]", "}", ";":
			// Go's `switch x := next(); x {` has a semicolon of its own.
			if m.tokens[i].value == ";" && m.language == "go" {
				continue
			}
			if depth--; depth < 0 {
				return 0, 0
			}
		case "{":
			if depth > 0 {
				continue
			}
			for level, j := 0, i; j < to; j++ {
				switch m.tokens[j].value {
				case "{":
					level++
				case "}":
					if level--; level == 0 {
						return i, j
					}
				}
			}
			return 0, 0
		}
	}
	return 0, 0
}

// longestArm is the length of the longest arm of a switch whose block holds the tokens from one index to another. An arm
// starts at a `case` or a `default`; where a language writes an arrow instead, at the first line after the last arrow's
// one that is no part of its brackets.
func (m measure) longestArm(from, to, self int) length {
	var longest length
	start, depth, arrow := from, 0, false
	arm := func(end int) {
		if end <= start {
			return
		}
		less := m.own(start, end, self)
		read := length{m.tokens[end-1].line - m.tokens[start].line + 1 - less.lines, less.decisions}
		if read.lines > longest.lines || read.lines == longest.lines && read.decisions > longest.decisions {
			longest = read
		}
		start = end
	}
	for i := from; i < to; i++ {
		t := m.tokens[i]
		if depth == 0 && (t.kind == name && (t.value == "case" || t.value == "default") || t.first && arrow) {
			arm(i)
			arrow = false
		}
		switch t.value {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case "=>", "->":
			arrow = arrow || depth == 0 && m.language != "ts" && m.language != "go"
		}
	}
	arm(to)
	return longest
}

// decides tells whether a token starts a branch or a loop.
func (m measure) decides(at int) bool {
	t, rest := m.tokens[at], m.tokens[at+1:]
	switch {
	case t.kind == name:
		if !decisionWords[""][t.value] && !decisionWords[m.language][t.value] || at > 0 && m.tokens[at-1].value == "." {
			return false
		}
		// With no bracket after it, an `if` of TypeScript is a word of a page's text.
		return m.language != "ts" || len(rest) > 0 && slices.Contains([]string{"(", "{", "await"}, rest[0].value)
	case t.value == "&&", t.value == "||":
		return true
	}
	return t.value == "?" && ternary(rest, m.language)
}

// ternary tells the question mark of `a ? b : c`, given what comes after it, from those of a type or a property that may
// be missing (`string?`, `name?: string`) and from Rust's (`read()?`): its colon follows within the expression. An
// equals sign ends that where a type may have the mark; in TypeScript it belongs to an attribute of an element.
func ternary(rest []token, language string) bool {
	depth := 0
	for i, t := range rest {
		switch t.value {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			if depth--; depth < 0 {
				return false
			}
		case ",", ";", "=":
			if depth == 0 && (t.value != "=" || language != "ts") {
				return false
			}
		case ":":
			if depth == 0 {
				return i > 0
			}
		}
	}
	return false
}
