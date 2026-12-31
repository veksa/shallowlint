package parser

import (
	"fmt"
	"regexp"
	"strings"
)

var keywords = map[string]bool{
	"False": true, "None": true, "True": true, "and": true, "as": true, "assert": true, "async": true,
	"await": true, "break": true, "class": true, "continue": true, "def": true, "del": true, "elif": true,
	"else": true, "except": true, "finally": true, "for": true, "from": true, "global": true, "if": true,
	"import": true, "in": true, "is": true, "lambda": true, "nonlocal": true, "not": true, "or": true,
	"pass": true, "raise": true, "return": true, "try": true, "while": true, "with": true, "yield": true,
}

type parser struct {
	src    string
	tokens []token
	p      int
}

// Parse reads a Python file. One that does not parse comes back with the error and with the top-level statements that
// parse on their own.
func Parse(src string) (*Module, error) {
	body, err := statements(src, 0, len(src))
	if err == nil {
		return &Module{Body: body}, nil
	}
	module := &Module{}
	starts := append(topLevel(src), len(src))
	for i, start := range starts[:len(starts)-1] {
		if part, failed := statements(src, start, starts[i+1]); failed == nil {
			module.Body = append(module.Body, part...)
		}
	}
	return module, err
}

// carriesOn is a line that goes on with the statement above it.
var carriesOn = regexp.MustCompile(`^(?:[\s#)\]}]|(?:else|elif|except|finally)\b)`)

// topLevel is where the top-level statements of a file start, going by its lines alone: a decorator is one with what it
// decorates, and code quoted in a docstring is none.
func topLevel(src string) []int {
	var starts []int
	at, decorated, quoted := 0, false, false
	for line := range strings.Lines(src) {
		if !quoted && !carriesOn.MatchString(line) {
			if !decorated {
				starts = append(starts, at)
			}
			decorated = line[0] == '@'
		}
		if (strings.Count(line, `"""`)+strings.Count(line, "'''"))%2 == 1 {
			quoted = !quoted
		}
		at += len(line)
	}
	return starts
}

// statements reads src[start:end], whole lines of a file.
func statements(src string, start, end int) (body []Stmt, err error) {
	tokens, err := tokenize(src, start, end, false)
	if err != nil {
		return nil, err
	}
	p := &parser{src: src, tokens: tokens}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			body, err = nil, e
		}
	}()
	for p.peek().kind != tEOF {
		if p.peek().kind == tNewline {
			p.p++
			continue
		}
		body = append(body, p.statement()...)
	}
	return body, nil
}

// ParseExpression reads src[start:end] as one expression, as the text of a string annotation is read.
func ParseExpression(src string, start, end int) (expr Expr, err error) {
	tokens, err := tokenize(src, start, end, true)
	if err != nil {
		return nil, err
	}
	tokens = append(tokens, token{kind: tEOF, start: end, end: end})
	p := &parser{src: src, tokens: tokens}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			expr, err = nil, e
		}
	}()
	expr = p.expression()
	if p.peek().kind != tEOF {
		p.fail("unexpected %q", p.peek().text)
	}
	return expr, nil
}

func (p *parser) fail(format string, args ...any) {
	tok := p.peek()
	panic(&Error{Offset: tok.start, Message: fmt.Sprintf(format, args...)})
}

func (p *parser) peek() *token { return &p.tokens[p.p] }

func (p *parser) peekAt(n int) *token {
	if p.p+n >= len(p.tokens) {
		return &p.tokens[len(p.tokens)-1]
	}
	return &p.tokens[p.p+n]
}

func (p *parser) next() *token {
	tok := &p.tokens[p.p]
	if tok.kind != tEOF {
		p.p++
	}
	return tok
}

func (p *parser) isOp(op string) bool {
	tok := p.peek()
	return tok.kind == tOp && tok.text == op
}

func (p *parser) isWord(word string) bool {
	tok := p.peek()
	return tok.kind == tName && tok.text == word
}

func (p *parser) acceptOp(op string) bool {
	if p.isOp(op) {
		p.p++
		return true
	}
	return false
}

func (p *parser) acceptWord(word string) bool {
	if p.isWord(word) {
		p.p++
		return true
	}
	return false
}

func (p *parser) expectOp(op string) *token {
	if !p.isOp(op) {
		p.fail("expected %q", op)
	}
	return p.next()
}

func (p *parser) expectWord(word string) {
	if !p.acceptWord(word) {
		p.fail("expected %q", word)
	}
}

func (p *parser) name() (string, int) {
	tok := p.peek()
	if tok.kind != tName || keywords[tok.text] {
		p.fail("expected a name")
	}
	p.p++
	return tok.text, tok.start
}

// attempt runs f and keeps its result; on a syntax error it rewinds and reports false.
func (p *parser) attempt(f func()) (ok bool) {
	saved := p.p
	defer func() {
		if r := recover(); r != nil {
			if _, isError := r.(*Error); !isError {
				panic(r)
			}
			p.p = saved
			ok = false
		}
	}()
	f()
	return true
}

// ---------------------------------------------------------------- statements

func (p *parser) statement() []Stmt {
	tok := p.peek()
	if tok.kind == tOp && tok.text == "@" {
		return []Stmt{p.decorated()}
	}
	if tok.kind == tName {
		switch tok.text {
		case "def":
			return []Stmt{p.funcDef(nil, false)}
		case "class":
			return []Stmt{p.classDef(nil)}
		case "if":
			return []Stmt{p.ifStmt()}
		case "while":
			return []Stmt{p.whileStmt()}
		case "for":
			return []Stmt{p.forStmt(false)}
		case "try":
			return []Stmt{p.tryStmt()}
		case "with":
			return []Stmt{p.withStmt(false)}
		case "async":
			start := tok.start
			p.p++
			switch {
			case p.isWord("def"):
				def := p.funcDef(nil, true)
				def.Offset = start
				return []Stmt{def}
			case p.isWord("for"):
				return []Stmt{p.forStmt(true)}
			case p.isWord("with"):
				return []Stmt{p.withStmt(true)}
			}
			p.fail("expected def, for or with after async")
		case "match":
			var stmt Stmt
			if p.attempt(func() { stmt = p.matchStmt() }) {
				return []Stmt{stmt}
			}
		}
	}
	return p.simpleStatements()
}

func (p *parser) block() []Stmt {
	p.expectOp(":")
	if p.peek().kind != tNewline {
		return p.simpleStatements()
	}
	p.next()
	if p.peek().kind != tIndent {
		p.fail("expected an indented block")
	}
	p.next()
	var body []Stmt
	for p.peek().kind != tDedent && p.peek().kind != tEOF {
		if p.peek().kind == tNewline {
			p.p++
			continue
		}
		body = append(body, p.statement()...)
	}
	if p.peek().kind == tDedent {
		p.next()
	}
	return body
}

func (p *parser) simpleStatements() []Stmt {
	var stmts []Stmt
	for {
		stmts = append(stmts, p.simpleStatement())
		if !p.acceptOp(";") {
			break
		}
		if p.peek().kind == tNewline || p.peek().kind == tEOF {
			break
		}
	}
	switch p.peek().kind {
	case tNewline:
		p.next()
	case tEOF:
	default:
		p.fail("unexpected %q", p.peek().text)
	}
	return stmts
}

func (p *parser) simpleStatement() Stmt {
	tok := p.peek()
	start := tok.start
	if tok.kind == tName {
		switch tok.text {
		case "pass", "break", "continue":
			p.next()
			return &Pass{at{start}, tok.text}
		case "return":
			p.next()
			var value Expr
			if !p.atStatementEnd() {
				value = p.starExpressions()
			}
			return &Return{at{start}, value}
		case "raise":
			p.next()
			stmt := &Raise{at: at{start}}
			if !p.atStatementEnd() {
				stmt.Exc = p.expression()
				if p.acceptWord("from") {
					stmt.Cause = p.expression()
				}
			}
			return stmt
		case "global", "nonlocal":
			p.next()
			var names []string
			for {
				name, _ := p.name()
				names = append(names, name)
				if !p.acceptOp(",") {
					break
				}
			}
			if tok.text == "global" {
				return &Global{at{start}, names}
			}
			return &Nonlocal{at{start}, names}
		case "del":
			p.next()
			var targets []Expr
			for {
				targets = append(targets, p.bitOr())
				if !p.acceptOp(",") || p.atStatementEnd() {
					break
				}
			}
			return &Delete{at{start}, targets}
		case "assert":
			p.next()
			stmt := &Assert{at: at{start}, Test: p.expression()}
			if p.acceptOp(",") {
				stmt.Msg = p.expression()
			}
			return stmt
		case "import":
			return p.importStmt()
		case "from":
			return p.importFrom()
		case "lazy":
			if next := p.peekAt(1); next.kind == tName && (next.text == "import" || next.text == "from") {
				p.next()
				var stmt Stmt
				if next.text == "import" {
					imp := p.importStmt().(*Import)
					imp.Offset, imp.Lazy = start, true
					stmt = imp
				} else {
					imp := p.importFrom().(*ImportFrom)
					imp.Offset, imp.Lazy = start, true
					stmt = imp
				}
				return stmt
			}
		case "type":
			next := p.peekAt(1)
			if next.kind == tName && !keywords[next.text] {
				after := p.peekAt(2)
				if after.kind == tOp && (after.text == "=" || after.text == "[") {
					return p.typeAlias()
				}
			}
		}
	}
	first := p.starExpressionsOrYield()
	switch {
	case p.isOp(":"):
		p.next()
		stmt := &AnnAssign{at: at{start}, Target: first, Annotation: p.expression()}
		if p.acceptOp("=") {
			stmt.Value = p.starExpressionsOrYield()
		}
		return stmt
	case p.peek().kind == tOp && isAugmented(p.peek().text):
		op := p.next().text
		return &AugAssign{at{start}, first, op, p.starExpressionsOrYield()}
	case p.isOp("="):
		targets := []Expr{first}
		var value Expr
		for p.acceptOp("=") {
			value = p.starExpressionsOrYield()
			targets = append(targets, value)
		}
		targets = targets[:len(targets)-1]
		return &Assign{at{start}, targets, value}
	}
	return &ExprStmt{at{start}, first}
}

func isAugmented(op string) bool {
	switch op {
	case "+=", "-=", "*=", "/=", "//=", "%=", "**=", ">>=", "<<=", "&=", "|=", "^=", "@=":
		return true
	}
	return false
}

func (p *parser) atStatementEnd() bool {
	tok := p.peek()
	return tok.kind == tNewline || tok.kind == tEOF || tok.kind == tOp && tok.text == ";"
}

func (p *parser) dottedName() (string, int) {
	name, pos := p.name()
	for p.isOp(".") {
		p.next()
		part, _ := p.name()
		name += "." + part
	}
	return name, pos
}

func (p *parser) importStmt() Stmt {
	start := p.next().start
	stmt := &Import{at: at{start}}
	for {
		var alias Alias
		alias.Name, alias.NamePos = p.dottedName()
		if p.acceptWord("as") {
			alias.AsName, alias.AsPos = p.name()
		}
		stmt.Names = append(stmt.Names, alias)
		if !p.acceptOp(",") {
			break
		}
	}
	return stmt
}

func (p *parser) importFrom() Stmt {
	start := p.next().start
	stmt := &ImportFrom{at: at{start}}
	for {
		if p.acceptOp(".") {
			stmt.Level++
		} else if p.acceptOp("...") {
			stmt.Level += 3
		} else {
			break
		}
	}
	if !p.isWord("import") {
		stmt.Module, stmt.ModulePos = p.dottedName()
	} else {
		stmt.ModulePos = p.peek().start
	}
	p.expectWord("import")
	if p.isOp("*") {
		tok := p.next()
		stmt.Names = []Alias{{Name: "*", NamePos: tok.start}}
		return stmt
	}
	paren := p.acceptOp("(")
	for {
		var alias Alias
		alias.Name, alias.NamePos = p.name()
		if p.acceptWord("as") {
			alias.AsName, alias.AsPos = p.name()
		}
		stmt.Names = append(stmt.Names, alias)
		if !p.acceptOp(",") {
			break
		}
		if paren && p.isOp(")") {
			break
		}
	}
	if paren {
		p.expectOp(")")
	}
	return stmt
}

func (p *parser) typeAlias() Stmt {
	start := p.next().start
	id, pos := p.name()
	stmt := &TypeAlias{at: at{start}, Name: &Name{at{pos}, id}}
	if p.isOp("[") {
		stmt.TypeParams = p.typeParams()
	}
	p.expectOp("=")
	stmt.Value = p.expression()
	return stmt
}

func (p *parser) typeParams() []*TypeParam {
	p.expectOp("[")
	var params []*TypeParam
	for !p.isOp("]") {
		param := &TypeParam{}
		star := p.acceptOp("*") || p.acceptOp("**")
		param.Name, param.NamePos = p.name()
		if !star && p.acceptOp(":") {
			param.Bound = p.expression()
		}
		if p.acceptOp("=") {
			if p.isOp("*") {
				p.next()
			}
			param.Default = p.expression()
		}
		params = append(params, param)
		if !p.acceptOp(",") {
			break
		}
	}
	p.expectOp("]")
	return params
}

func (p *parser) decorated() Stmt {
	var decorators []Expr
	for p.acceptOp("@") {
		decorators = append(decorators, p.namedExpression())
		if p.peek().kind != tNewline {
			p.fail("expected a newline after a decorator")
		}
		p.next()
	}
	switch {
	case p.isWord("def"):
		return p.funcDef(decorators, false)
	case p.isWord("async") && p.peekAt(1).kind == tName && p.peekAt(1).text == "def":
		start := p.next().start
		def := p.funcDef(decorators, true)
		def.Offset = start
		return def
	case p.isWord("class"):
		return p.classDef(decorators)
	}
	p.fail("expected def or class after decorators")
	return nil
}

func (p *parser) funcDef(decorators []Expr, async bool) *FunctionDef {
	start := p.next().start
	def := &FunctionDef{at: at{start}, Decorators: decorators, Async: async}
	def.Name, def.NamePos = p.name()
	if p.isOp("[") {
		def.TypeParams = p.typeParams()
	}
	p.expectOp("(")
	def.Params = p.params(")", true)
	p.expectOp(")")
	if p.acceptOp("->") {
		def.Returns = p.expression()
	}
	def.Body = p.block()
	return def
}

func (p *parser) classDef(decorators []Expr) *ClassDef {
	start := p.next().start
	class := &ClassDef{at: at{start}, Decorators: decorators}
	class.Name, class.NamePos = p.name()
	if p.isOp("[") {
		class.TypeParams = p.typeParams()
	}
	if p.acceptOp("(") {
		class.Bases, class.Keywords = p.arguments()
		p.expectOp(")")
	}
	class.Body = p.block()
	return class
}

// params reads parameters up to closing, with annotations when annotated.
func (p *parser) params(closing string, annotated bool) *Params {
	params := &Params{}
	keywordOnly := false
	for !p.isOp(closing) {
		switch {
		case p.acceptOp("/"):
			for _, param := range params.List {
				param.PositionalOnly = true
			}
		case p.isOp("*") || p.isOp("**"):
			kind := p.next().text
			if kind == "*" && (p.isOp(",") || p.isOp(closing)) {
				keywordOnly = true
				break
			}
			param := &Param{Kind: kind, KeywordOnly: keywordOnly}
			param.Name, param.NamePos = p.name()
			if annotated && p.acceptOp(":") {
				if kind == "*" && p.isOp("*") {
					start := p.next().start
					param.Annotation = &Starred{at{start}, p.expression()}
				} else {
					param.Annotation = p.expression()
				}
			}
			if kind == "*" {
				keywordOnly = true
			}
			params.List = append(params.List, param)
		default:
			param := &Param{KeywordOnly: keywordOnly}
			param.Name, param.NamePos = p.name()
			if annotated && p.acceptOp(":") {
				param.Annotation = p.expression()
			}
			if p.acceptOp("=") {
				param.Default = p.expression()
			}
			params.List = append(params.List, param)
		}
		if !p.acceptOp(",") {
			break
		}
	}
	return params
}

func (p *parser) ifStmt() Stmt {
	start := p.next().start
	stmt := &If{at: at{start}, Test: p.namedExpression()}
	stmt.Body = p.block()
	switch {
	case p.isWord("elif"):
		stmt.Else = []Stmt{p.ifStmt()}
	case p.acceptWord("else"):
		stmt.Else = p.block()
	}
	return stmt
}

func (p *parser) whileStmt() Stmt {
	start := p.next().start
	stmt := &While{at: at{start}, Test: p.namedExpression()}
	stmt.Body = p.block()
	if p.acceptWord("else") {
		stmt.Else = p.block()
	}
	return stmt
}

func (p *parser) forStmt(async bool) Stmt {
	start := p.next().start
	stmt := &For{at: at{start}, Async: async, Target: p.targetList()}
	p.expectWord("in")
	stmt.Iter = p.starExpressions()
	stmt.Body = p.block()
	if p.acceptWord("else") {
		stmt.Else = p.block()
	}
	return stmt
}

// targetList reads assignment targets of a for loop or a comprehension: `a`, `a, b`, `*rest`.
func (p *parser) targetList() Expr {
	start := p.peek().start
	first := p.starTarget()
	if !p.isOp(",") {
		return first
	}
	elts := []Expr{first}
	for p.acceptOp(",") {
		if p.isWord("in") || p.isOp("=") {
			break
		}
		elts = append(elts, p.starTarget())
	}
	return &Tuple{at{start}, elts}
}

func (p *parser) starTarget() Expr {
	if p.isOp("*") {
		start := p.next().start
		return &Starred{at{start}, p.bitOr()}
	}
	return p.bitOr()
}

func (p *parser) tryStmt() Stmt {
	start := p.next().start
	stmt := &Try{at: at{start}, Body: p.block()}
	for p.isWord("except") {
		p.next()
		p.acceptOp("*")
		var handler Handler
		if !p.isOp(":") {
			first := p.expression()
			if p.isOp(",") {
				elts := []Expr{first}
				for p.acceptOp(",") {
					if p.isOp(":") {
						break
					}
					elts = append(elts, p.expression())
				}
				first = &Tuple{at{first.Pos()}, elts}
			}
			handler.Type = first
			if p.acceptWord("as") {
				handler.Name, handler.NamePos = p.name()
			}
		}
		handler.Body = p.block()
		stmt.Handlers = append(stmt.Handlers, handler)
	}
	if p.acceptWord("else") {
		stmt.Else = p.block()
	}
	if p.acceptWord("finally") {
		stmt.Finally = p.block()
	}
	return stmt
}

func (p *parser) withStmt(async bool) Stmt {
	start := p.next().start
	stmt := &With{at: at{start}, Async: async}
	if p.isOp("(") {
		var items []WithItem
		if p.attempt(func() {
			p.expectOp("(")
			for !p.isOp(")") {
				items = append(items, p.withItem())
				if !p.acceptOp(",") {
					break
				}
			}
			p.expectOp(")")
			if !p.isOp(":") {
				p.fail("expected ':'")
			}
		}) {
			stmt.Items = items
			stmt.Body = p.block()
			return stmt
		}
	}
	for {
		stmt.Items = append(stmt.Items, p.withItem())
		if !p.acceptOp(",") {
			break
		}
	}
	stmt.Body = p.block()
	return stmt
}

func (p *parser) withItem() WithItem {
	item := WithItem{Context: p.expression()}
	if p.acceptWord("as") {
		item.Target = p.starTarget()
		if p.isOp(",") && !(p.peekAt(1).kind == tOp && (p.peekAt(1).text == ")" || p.peekAt(1).text == ":")) {
			// `as (a, b)` is written in parentheses; a bare comma starts the next item.
		}
	}
	return item
}

func (p *parser) matchStmt() Stmt {
	start := p.next().start
	stmt := &Match{at: at{start}}
	subject := p.starNamedExpression()
	if p.isOp(",") {
		elts := []Expr{subject}
		for p.acceptOp(",") {
			if p.isOp(":") {
				break
			}
			elts = append(elts, p.starNamedExpression())
		}
		subject = &Tuple{at{subject.Pos()}, elts}
	}
	stmt.Subject = subject
	p.expectOp(":")
	if p.peek().kind != tNewline {
		p.fail("expected a newline")
	}
	p.next()
	if p.peek().kind != tIndent {
		p.fail("expected an indented block")
	}
	p.next()
	for p.peek().kind != tDedent && p.peek().kind != tEOF {
		if !p.isWord("case") {
			p.fail("expected case")
		}
		p.next()
		var c MatchCase
		c.Pattern = p.openPatterns()
		if p.acceptWord("if") {
			c.Guard = p.namedExpression()
		}
		c.Body = p.block()
		stmt.Cases = append(stmt.Cases, c)
	}
	if p.peek().kind == tDedent {
		p.next()
	}
	if len(stmt.Cases) == 0 {
		p.fail("expected case")
	}
	return stmt
}

// ---------------------------------------------------------------- patterns

func (p *parser) openPatterns() *Pattern {
	first := p.asPattern()
	if !p.isOp(",") {
		return first
	}
	sequence := &Pattern{Kind: "sequence", Patterns: []*Pattern{first}}
	for p.acceptOp(",") {
		if p.isOp(":") || p.isWord("if") {
			break
		}
		sequence.Patterns = append(sequence.Patterns, p.asPattern())
	}
	return sequence
}

func (p *parser) asPattern() *Pattern {
	if p.isOp("*") {
		p.next()
		name, pos := p.name()
		return &Pattern{Kind: "star", Name: name, NamePos: pos}
	}
	pattern := p.orPattern()
	if p.acceptWord("as") {
		name, pos := p.name()
		return &Pattern{Kind: "as", Name: name, NamePos: pos, Patterns: []*Pattern{pattern}}
	}
	return pattern
}

func (p *parser) orPattern() *Pattern {
	first := p.closedPattern()
	if !p.isOp("|") {
		return first
	}
	or := &Pattern{Kind: "or", Patterns: []*Pattern{first}}
	for p.acceptOp("|") {
		or.Patterns = append(or.Patterns, p.closedPattern())
	}
	return or
}

func (p *parser) closedPattern() *Pattern {
	tok := p.peek()
	switch {
	case tok.kind == tOp && tok.text == "(":
		p.next()
		if p.acceptOp(")") {
			return &Pattern{Kind: "sequence"}
		}
		first := p.asPattern()
		if p.acceptOp(")") {
			return first
		}
		sequence := &Pattern{Kind: "sequence", Patterns: []*Pattern{first}}
		for p.acceptOp(",") {
			if p.isOp(")") {
				break
			}
			sequence.Patterns = append(sequence.Patterns, p.asPattern())
		}
		p.expectOp(")")
		return sequence
	case tok.kind == tOp && tok.text == "[":
		p.next()
		sequence := &Pattern{Kind: "sequence"}
		for !p.isOp("]") {
			sequence.Patterns = append(sequence.Patterns, p.asPattern())
			if !p.acceptOp(",") {
				break
			}
		}
		p.expectOp("]")
		return sequence
	case tok.kind == tOp && tok.text == "{":
		p.next()
		mapping := &Pattern{Kind: "mapping"}
		for !p.isOp("}") {
			if p.acceptOp("**") {
				mapping.Name, mapping.NamePos = p.name()
			} else {
				mapping.Keys = append(mapping.Keys, p.sum())
				p.expectOp(":")
				mapping.Patterns = append(mapping.Patterns, p.asPattern())
			}
			if !p.acceptOp(",") {
				break
			}
		}
		p.expectOp("}")
		return mapping
	case tok.kind == tName && !keywords[tok.text] || tok.kind == tName && (tok.text == "None" || tok.text == "True" || tok.text == "False"):
		if tok.text == "None" || tok.text == "True" || tok.text == "False" {
			p.next()
			return &Pattern{Kind: "value", Value: &Constant{at{tok.start}, tok.text}}
		}
		next := p.peekAt(1)
		if next.kind == tOp && (next.text == "." || next.text == "(") {
			var value Expr = &Name{at{tok.start}, tok.text}
			p.next()
			for p.acceptOp(".") {
				attr, pos := p.name()
				value = &Attribute{at{tok.start}, value, attr, pos}
			}
			if !p.isOp("(") {
				return &Pattern{Kind: "value", Value: value}
			}
			p.next()
			class := &Pattern{Kind: "class", Value: value}
			for !p.isOp(")") {
				if p.peek().kind == tName && p.peekAt(1).kind == tOp && p.peekAt(1).text == "=" {
					attr, pos := p.name()
					p.next()
					class.Keywords = append(class.Keywords, PatternKeyword{attr, pos, p.asPattern()})
				} else {
					class.Patterns = append(class.Patterns, p.asPattern())
				}
				if !p.acceptOp(",") {
					break
				}
			}
			p.expectOp(")")
			return class
		}
		p.next()
		if tok.text == "_" {
			return &Pattern{Kind: "capture"}
		}
		return &Pattern{Kind: "capture", Name: tok.text, NamePos: tok.start}
	}
	// A literal: a number, a signed or complex one, a string.
	return &Pattern{Kind: "value", Value: p.sum()}
}

// ---------------------------------------------------------------- expressions

func (p *parser) starExpressionsOrYield() Expr {
	if p.isWord("yield") {
		return p.yieldExpr()
	}
	return p.starExpressions()
}

// starExpressions reads `a`, `a, b`, `*a, b` — a tuple when there is a comma.
func (p *parser) starExpressions() Expr {
	start := p.peek().start
	first := p.starExpression()
	if !p.isOp(",") {
		return first
	}
	elts := []Expr{first}
	for p.acceptOp(",") {
		if p.endsList() {
			break
		}
		elts = append(elts, p.starExpression())
	}
	return &Tuple{at{start}, elts}
}

// endsList: the token after a trailing comma ends the list.
func (p *parser) endsList() bool {
	tok := p.peek()
	switch tok.kind {
	case tNewline, tEOF:
		return true
	case tOp:
		switch tok.text {
		case "=", ")", "]", "}", ";", ":":
			return true
		}
		return isAugmented(tok.text)
	}
	return false
}

func (p *parser) starExpression() Expr {
	if p.isOp("*") {
		start := p.next().start
		return &Starred{at{start}, p.bitOr()}
	}
	return p.expression()
}

func (p *parser) starNamedExpression() Expr {
	if p.isOp("*") {
		start := p.next().start
		return &Starred{at{start}, p.bitOr()}
	}
	return p.namedExpression()
}

func (p *parser) yieldExpr() Expr {
	start := p.next().start
	if p.acceptWord("from") {
		return &Yield{at{start}, p.expression(), true}
	}
	var value Expr
	if !p.atStatementEnd() && !p.isOp(")") && !p.isOp("]") && !p.isOp("}") && !p.isOp("=") {
		value = p.starExpressions()
	}
	return &Yield{at{start}, value, false}
}

func (p *parser) namedExpression() Expr {
	tok := p.peek()
	if tok.kind == tName && !keywords[tok.text] && p.peekAt(1).kind == tOp && p.peekAt(1).text == ":=" {
		p.p += 2
		return &NamedExpr{at{tok.start}, &Name{at{tok.start}, tok.text}, p.expression()}
	}
	return p.expression()
}

func (p *parser) expression() Expr {
	if p.isWord("lambda") {
		return p.lambda()
	}
	start := p.peek().start
	body := p.disjunction()
	if p.isWord("if") {
		p.next()
		test := p.disjunction()
		p.expectWord("else")
		return &IfExp{at{start}, test, body, p.expression()}
	}
	return body
}

func (p *parser) lambda() Expr {
	start := p.next().start
	params := p.params(":", false)
	p.expectOp(":")
	return &Lambda{at{start}, params, p.expression()}
}

func (p *parser) disjunction() Expr {
	start := p.peek().start
	first := p.conjunction()
	if !p.isWord("or") {
		return first
	}
	values := []Expr{first}
	for p.acceptWord("or") {
		values = append(values, p.conjunction())
	}
	return &BoolOp{at{start}, values}
}

func (p *parser) conjunction() Expr {
	start := p.peek().start
	first := p.inversion()
	if !p.isWord("and") {
		return first
	}
	values := []Expr{first}
	for p.acceptWord("and") {
		values = append(values, p.inversion())
	}
	return &BoolOp{at{start}, values}
}

func (p *parser) inversion() Expr {
	if p.isWord("not") {
		start := p.next().start
		return &UnaryOp{at{start}, "not", p.inversion()}
	}
	return p.comparison()
}

func (p *parser) comparison() Expr {
	start := p.peek().start
	left := p.bitOr()
	var comparators []Expr
	for {
		tok := p.peek()
		switch {
		case tok.kind == tOp && (tok.text == "==" || tok.text == "!=" || tok.text == "<" || tok.text == ">" ||
			tok.text == "<=" || tok.text == ">="):
			p.next()
		case tok.kind == tName && tok.text == "in":
			p.next()
		case tok.kind == tName && tok.text == "not" && p.peekAt(1).kind == tName && p.peekAt(1).text == "in":
			p.p += 2
		case tok.kind == tName && tok.text == "is":
			p.next()
			p.acceptWord("not")
		default:
			if comparators == nil {
				return left
			}
			return &Compare{at{start}, left, comparators}
		}
		comparators = append(comparators, p.bitOr())
	}
}

func (p *parser) binary(next func() Expr, ops ...string) Expr {
	start := p.peek().start
	left := next()
	for {
		tok := p.peek()
		if tok.kind != tOp {
			return left
		}
		matched := false
		for _, op := range ops {
			if tok.text == op {
				matched = true
				break
			}
		}
		if !matched {
			return left
		}
		p.next()
		left = &BinOp{at{start}, left, tok.text, next()}
	}
}

func (p *parser) bitOr() Expr  { return p.binary(p.bitXor, "|") }
func (p *parser) bitXor() Expr { return p.binary(p.bitAnd, "^") }
func (p *parser) bitAnd() Expr { return p.binary(p.shift, "&") }
func (p *parser) shift() Expr  { return p.binary(p.sum, "<<", ">>") }
func (p *parser) sum() Expr    { return p.binary(p.term, "+", "-") }
func (p *parser) term() Expr   { return p.binary(p.factor, "*", "/", "//", "%", "@") }

func (p *parser) factor() Expr {
	tok := p.peek()
	if tok.kind == tOp && (tok.text == "+" || tok.text == "-" || tok.text == "~") {
		p.next()
		return &UnaryOp{at{tok.start}, tok.text, p.factor()}
	}
	return p.power()
}

func (p *parser) power() Expr {
	start := p.peek().start
	var base Expr
	if p.isWord("await") {
		p.next()
		base = &Await{at{start}, p.primary()}
	} else {
		base = p.primary()
	}
	if p.acceptOp("**") {
		return &BinOp{at{start}, base, "**", p.factor()}
	}
	return base
}

func (p *parser) primary() Expr {
	start := p.peek().start
	expr := p.atom()
	for {
		switch {
		case p.isOp("."):
			p.next()
			attr, pos := p.name()
			expr = &Attribute{at{start}, expr, attr, pos}
		case p.isOp("("):
			p.next()
			args, keywords := p.arguments()
			p.expectOp(")")
			expr = &Call{at{start}, expr, args, keywords}
		case p.isOp("["):
			p.next()
			index := p.slices()
			p.expectOp("]")
			expr = &Subscript{at{start}, expr, index}
		default:
			return expr
		}
	}
}

// arguments reads a call's arguments up to its `)`.
func (p *parser) arguments() ([]Expr, []Keyword) {
	var args []Expr
	var keywords []Keyword
	for !p.isOp(")") {
		tok := p.peek()
		switch {
		case tok.kind == tOp && tok.text == "*":
			p.next()
			args = append(args, &Starred{at{tok.start}, p.expression()})
		case tok.kind == tOp && tok.text == "**":
			p.next()
			keywords = append(keywords, Keyword{Value: p.expression()})
		case tok.kind == tName && p.peekAt(1).kind == tOp && p.peekAt(1).text == "=":
			p.p += 2
			keywords = append(keywords, Keyword{Arg: tok.text, ArgPos: tok.start, Value: p.expression()})
		default:
			arg := p.namedExpression()
			if p.isWord("for") || p.isWord("async") {
				arg = &Comp{at: at{arg.Pos()}, Kind: "gen", Elt: arg, Generators: p.comprehensions()}
			}
			args = append(args, arg)
		}
		if !p.acceptOp(",") {
			break
		}
	}
	return args, keywords
}

func (p *parser) slices() Expr {
	start := p.peek().start
	first := p.slice()
	if !p.isOp(",") {
		return first
	}
	elts := []Expr{first}
	for p.acceptOp(",") {
		if p.isOp("]") {
			break
		}
		elts = append(elts, p.slice())
	}
	return &Tuple{at{start}, elts}
}

func (p *parser) slice() Expr {
	start := p.peek().start
	if p.isOp("*") {
		return p.starNamedExpression()
	}
	var lower Expr
	if !p.isOp(":") {
		lower = p.namedExpression()
		if !p.isOp(":") {
			return lower
		}
	}
	s := &Slice{at: at{start}, Lower: lower}
	p.expectOp(":")
	if !p.isOp(":") && !p.isOp("]") && !p.isOp(",") {
		s.Upper = p.expression()
	}
	if p.acceptOp(":") {
		if !p.isOp("]") && !p.isOp(",") {
			s.Step = p.expression()
		}
	}
	return s
}

func (p *parser) comprehensions() []Comprehension {
	var generators []Comprehension
	for p.isWord("for") || p.isWord("async") && p.peekAt(1).kind == tName && p.peekAt(1).text == "for" {
		var c Comprehension
		if p.acceptWord("async") {
			c.Async = true
		}
		p.expectWord("for")
		c.Target = p.targetList()
		p.expectWord("in")
		c.Iter = p.disjunction()
		for p.acceptWord("if") {
			c.Ifs = append(c.Ifs, p.disjunction())
		}
		generators = append(generators, c)
	}
	return generators
}

func (p *parser) atom() Expr {
	tok := p.peek()
	switch tok.kind {
	case tName:
		switch tok.text {
		case "True", "False", "None":
			p.next()
			return &Constant{at{tok.start}, tok.text}
		}
		if keywords[tok.text] {
			p.fail("unexpected %q", tok.text)
		}
		p.next()
		return &Name{at{tok.start}, tok.text}
	case tNumber:
		p.next()
		return &Constant{at{tok.start}, "number"}
	case tString:
		return p.strings()
	case tOp:
		switch tok.text {
		case "...":
			p.next()
			return &Constant{at{tok.start}, "..."}
		case "(":
			return p.parenthesized()
		case "[":
			p.next()
			if p.acceptOp("]") {
				return &List{at: at{tok.start}}
			}
			first := p.starNamedExpression()
			if p.isWord("for") || p.isWord("async") {
				comp := &Comp{at: at{tok.start}, Kind: "list", Elt: first, Generators: p.comprehensions()}
				p.expectOp("]")
				return comp
			}
			elts := []Expr{first}
			for p.acceptOp(",") {
				if p.isOp("]") {
					break
				}
				elts = append(elts, p.starNamedExpression())
			}
			p.expectOp("]")
			return &List{at{tok.start}, elts}
		case "{":
			return p.braces()
		}
	}
	p.fail("unexpected %q", tok.text)
	return nil
}

func (p *parser) parenthesized() Expr {
	start := p.next().start
	if p.acceptOp(")") {
		return &Tuple{at: at{start}}
	}
	if p.isWord("yield") {
		value := p.yieldExpr()
		p.expectOp(")")
		return value
	}
	first := p.starNamedExpression()
	if p.isWord("for") || p.isWord("async") {
		comp := &Comp{at: at{start}, Kind: "gen", Elt: first, Generators: p.comprehensions()}
		p.expectOp(")")
		return comp
	}
	if p.acceptOp(")") {
		return first
	}
	elts := []Expr{first}
	for p.acceptOp(",") {
		if p.isOp(")") {
			break
		}
		elts = append(elts, p.starNamedExpression())
	}
	p.expectOp(")")
	return &Tuple{at{start}, elts}
}

func (p *parser) braces() Expr {
	start := p.next().start
	if p.acceptOp("}") {
		return &Dict{at: at{start}}
	}
	dictEntry := func(d *Dict) {
		if p.isOp("**") {
			s := p.next().start
			d.Keys = append(d.Keys, nil)
			d.Values = append(d.Values, &DoubleStarred{at{s}, p.bitOr()})
			return
		}
		d.Keys = append(d.Keys, p.expression())
		p.expectOp(":")
		d.Values = append(d.Values, p.expression())
	}
	if p.isOp("**") {
		d := &Dict{at: at{start}}
		dictEntry(d)
		for p.acceptOp(",") {
			if p.isOp("}") {
				break
			}
			dictEntry(d)
		}
		p.expectOp("}")
		return d
	}
	first := p.starNamedExpression()
	if p.acceptOp(":") {
		value := p.expression()
		if p.isWord("for") || p.isWord("async") {
			comp := &Comp{at: at{start}, Kind: "dict", Elt: first, Value: value, Generators: p.comprehensions()}
			p.expectOp("}")
			return comp
		}
		d := &Dict{at: at{start}, Keys: []Expr{first}, Values: []Expr{value}}
		for p.acceptOp(",") {
			if p.isOp("}") {
				break
			}
			dictEntry(d)
		}
		p.expectOp("}")
		return d
	}
	if p.isWord("for") || p.isWord("async") {
		comp := &Comp{at: at{start}, Kind: "set", Elt: first, Generators: p.comprehensions()}
		p.expectOp("}")
		return comp
	}
	elts := []Expr{first}
	for p.acceptOp(",") {
		if p.isOp("}") {
			break
		}
		elts = append(elts, p.starNamedExpression())
	}
	p.expectOp("}")
	return &Set{at{start}, elts}
}

// strings reads adjacent string literals as one, with the expressions of their fields.
func (p *parser) strings() Expr {
	first := p.peek()
	s := &Str{at: at{first.start}}
	count := 0
	for p.peek().kind == tString {
		tok := p.next()
		count++
		lower := strings.ToLower(tok.text)
		formatted := strings.ContainsAny(lower, "ft")
		if strings.Contains(lower, "b") {
			s.Bytes = true
		}
		if count == 1 && !tok.escape && !formatted {
			s.Value = p.src[tok.inner.start:tok.inner.end]
			s.ValuePos = tok.inner.start
			s.Plain = true
		} else {
			s.Plain = false
		}
		for _, field := range tok.fields {
			tokens, err := tokenize(p.src, field.start, field.end, true)
			if err != nil {
				panic(err)
			}
			tokens = append(tokens, token{kind: tEOF, start: field.end, end: field.end})
			sub := &parser{src: p.src, tokens: tokens}
			if sub.peek().kind == tEOF {
				panic(&Error{Offset: field.start, Message: "f-string: empty expression"})
			}
			s.Fields = append(s.Fields, sub.starExpressionsOrYield())
			if sub.peek().kind != tEOF {
				panic(&Error{Offset: sub.peek().start, Message: "f-string: unexpected " + sub.peek().text})
			}
		}
	}
	if count > 1 {
		s.Value = ""
	}
	return s
}
