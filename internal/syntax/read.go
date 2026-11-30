package syntax

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tspath"
)

// generatedHeader is matched against the ASCII-lowercased comment text, the way a case-insensitive JavaScript
// pattern without the `u` flag folds case.
var generatedHeader = regexp.MustCompile(`@generated\b|do not edit|auto-?generated|\bcode generated\b`)

const headerWindow = 4096

// ReadFacts reads the facts of one file. fileName picks the language by its extension.
func ReadFacts(fileName string, source string) FileFacts {
	bom := 0
	text := source
	if strings.HasPrefix(text, "\uFEFF") {
		bom = 1
		text = text[len("\uFEFF"):]
	}
	kind := core.EnsureScriptKindFromFileName(fileName)
	// The parser wants an absolute name; only the extension matters here.
	name := tspath.NormalizePath(fileName)
	if !tspath.PathIsAbsolute(name) {
		name = "/" + name
	}
	file := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: name, Path: tspath.Path(name)}, text, kind)

	statements := file.Statements.Nodes
	// The reference parser gives up on a syntax error: the tree comes back empty, while what it recorded of the
	// module's imports and exports so far stays. So does this reader.
	fatal := []string{}
	stopsAt := -1
	for _, diagnostic := range file.Diagnostics() {
		if stopsAt < 0 || diagnostic.Pos() < stopsAt {
			stopsAt = diagnostic.Pos()
		}
		fatal = append(fatal, diagnostic.MessageText())
	}
	if stopsAt < 0 && strings.Contains(text, "enum") {
		if member := numericEnumMember(file.AsNode()); member != nil {
			stopsAt = member.Pos()
			fatal = append(fatal, "An enum member cannot have a numeric name.")
		}
	}
	recorded := statements
	if stopsAt >= 0 {
		recorded = nil
		for _, statement := range statements {
			if skipTrivia(text, statement.Pos()) < stopsAt {
				recorded = append(recorded, statement)
			}
		}
	}
	imports, localExports := moduleRecord(text, recorded)
	if len(fatal) > 0 {
		statements = nil
	}
	exported := make(map[string]bool, len(localExports))
	for _, name := range localExports {
		exported[name] = true
	}
	w := &walker{text: text, exported: exported, seenMembers: map[int]map[string]bool{}}
	for _, statement := range statements {
		w.topLevel(statement)
	}

	if file.AsNode().Flags&ast.NodeFlagsPossiblyContainsDynamicImport != 0 {
		imports = dynamicImports(text, file.AsNode(), imports, stopsAt)
	}
	imports = append(imports, w.requires...)

	firstStatement := len(text)
	if len(statements) > 0 {
		firstStatement = w.start(statements[0])
	}

	positions := newPositions(text, bom)
	for i := range imports {
		imports[i].Position = positions.at(imports[i].Position)
	}
	for i := range w.items {
		item := &w.items[i]
		item.Position = positions.at(item.Position)
		item.Parent = positions.at(item.Parent)
		item.Forward = positions.at(item.Forward)
	}
	for i := range w.references {
		reference := &w.references[i]
		reference.Position = positions.at(reference.Position)
		reference.From = positions.at(reference.From)
		reference.Via = positions.at(reference.Via)
	}

	parseErrors := fatal
	if len(parseErrors) == 0 {
		parseErrors = ambientDeclareErrors(statements, tspath.IsDeclarationFileName(name), false, parseErrors)
	}
	if imports == nil {
		imports = []ImportFact{}
	}
	items := w.items
	if items == nil {
		items = []ItemFact{}
	}
	references := w.references
	if references == nil {
		references = []ReferenceFact{}
	}
	return FileFacts{
		Imports:         imports,
		Items:           items,
		References:      references,
		LineStarts:      lineStartsOf(text, positions),
		LocalExports:    localExports,
		GeneratedHeader: hasGeneratedHeader(text, firstStatement, positions),
		ParseErrors:     parseErrors,
	}
}

// ── positions ──────────────────────────────────────────────────────────────

// positions turns byte offsets into the UTF-16 offsets of the original text, BOM included.
type positions struct {
	bom int
	// utf16 holds, for a file with non-ASCII text, the UTF-16 offset of every byte offset; nil when they agree.
	utf16 []int
}

func newPositions(text string, bom int) positions {
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return positions{bom: bom}
	}
	table := make([]int, len(text)+1)
	units := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		for j := 0; j < size; j++ {
			table[i+j] = units
		}
		if r >= 0x10000 {
			units += 2
		} else {
			units++
		}
		i += size
	}
	table[len(text)] = units
	return positions{bom: bom, utf16: table}
}

func (p positions) at(offset int) int {
	if offset < 0 {
		return offset
	}
	if p.utf16 != nil {
		if offset >= len(p.utf16) {
			offset = len(p.utf16) - 1
		}
		return p.utf16[offset] + p.bom
	}
	return offset + p.bom
}

func lineStartsOf(text string, p positions) []int {
	starts := []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, p.at(i+1))
		}
	}
	return starts
}

// ── imports ────────────────────────────────────────────────────────────────

// stringValue is the text of a quoted specifier written between start and end, or false.
func stringValue(text string, start, end int) (string, bool) {
	if start < 0 || end > len(text) || start > end {
		return "", false
	}
	raw := strings.TrimFunc(text[start:end], isJSWhitespace)
	if len(raw) < 2 {
		return "", false
	}
	quote := raw[0]
	if (quote == '\'' || quote == '"' || quote == '`') && raw[len(raw)-1] == quote {
		inner := raw[1 : len(raw)-1]
		if quote == '`' && strings.Contains(inner, "${") {
			return "", false
		}
		return inner, true
	}
	return "", false
}

func isJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// importedBinding is a name an import declaration binds.
type importedBinding struct {
	start     int
	position  int
	specifier string
	isType    bool
	// source is the name the module exports it by (`default` for a default import), or "" for a namespace import.
	source string
}

// reexportEntry is one name the module re-exports: from `export … from`, or an imported name exported again, which
// counts as re-exported from the import's module.
type reexportEntry struct {
	start     int
	position  int
	specifier string
	isType    bool
	// name is the name the source module exports it by, or "" for all of its exports (`export *`, a namespace).
	name string
}

// moduleRecord reads the static imports and re-exports of the top-level statements, and the local names the module
// exports without a source, in source order.
func moduleRecord(text string, statements []*ast.Node) ([]ImportFact, []string) {
	facts := []ImportFact{}
	start := func(n *ast.Node) int { return skipTrivia(text, n.Pos()) }
	imported := map[string]importedBinding{}
	for _, statement := range statements {
		if isReparsed(statement) || statement.Kind != ast.KindImportDeclaration {
			continue
		}
		declaration := statement.AsImportDeclaration()
		specifier := declaration.ModuleSpecifier
		names := []string{}
		bindings := []string{}
		entries := 0
		types := 0
		add := func(name *ast.Node, source string, isType bool) {
			entries++
			bindings = append(bindings, name.Text())
			if isType {
				types++
			} else {
				names = append(names, name.Text())
			}
			if _, seen := imported[name.Text()]; !seen {
				imported[name.Text()] = importedBinding{
					start: start(statement), position: start(specifier), specifier: specifier.Text(), isType: isType,
					source: source,
				}
			}
		}
		if declaration.ImportClause != nil {
			clause := declaration.ImportClause.AsImportClause()
			clauseType := clause.IsTypeOnly()
			if clause.Name() != nil {
				add(clause.Name(), "default", clauseType)
			}
			if bindingsNode := clause.NamedBindings; bindingsNode != nil {
				switch bindingsNode.Kind {
				case ast.KindNamespaceImport:
					add(bindingsNode.Name(), "", clauseType)
				case ast.KindNamedImports:
					for _, element := range bindingsNode.Elements() {
						specifier := element.AsImportSpecifier()
						source := element.Name()
						if specifier.PropertyName != nil {
							source = specifier.PropertyName
						}
						add(element.Name(), source.Text(), clauseType || specifier.IsTypeOnly)
					}
				}
			}
		}
		kind := ImportValue
		switch {
		case entries == 0:
			kind = ImportSideEffect
		case types == entries:
			kind = ImportType
		}
		facts = append(facts, ImportFact{
			Specifier: specifier.Text(), Kind: kind, Names: names, Bindings: bindings, Position: start(specifier),
		})
	}

	localExports := []string{}
	seenLocal := map[string]bool{}
	addLocal := func(name string) {
		if name != "" && !seenLocal[name] {
			seenLocal[name] = true
			localExports = append(localExports, name)
		}
	}
	reexports := []reexportEntry{}
	for _, statement := range statements {
		if isReparsed(statement) {
			continue
		}
		switch statement.Kind {
		case ast.KindExportDeclaration:
			declaration := statement.AsExportDeclaration()
			clause := declaration.ExportClause
			if declaration.ModuleSpecifier != nil {
				entry := reexportEntry{
					start: start(statement), position: start(declaration.ModuleSpecifier),
					specifier: declaration.ModuleSpecifier.Text(),
				}
				if clause == nil || clause.Kind == ast.KindNamespaceExport {
					entry.isType = declaration.IsTypeOnly
					reexports = append(reexports, entry)
					continue
				}
				for _, element := range clause.Elements() {
					entry.isType = declaration.IsTypeOnly || element.AsExportSpecifier().IsTypeOnly
					entry.name = element.Name().Text()
					if property := element.AsExportSpecifier().PropertyName; property != nil {
						entry.name = property.Text()
					}
					reexports = append(reexports, entry)
				}
				continue
			}
			if clause == nil || clause.Kind != ast.KindNamedExports {
				continue
			}
			for _, element := range clause.Elements() {
				local := element.AsExportSpecifier().PropertyName
				if local == nil {
					local = element.Name()
				}
				if local.Kind != ast.KindIdentifier {
					continue
				}
				if binding, ok := imported[local.Text()]; ok {
					reexports = append(reexports, reexportEntry{
						start: binding.start, position: binding.position, specifier: binding.specifier,
						isType: binding.isType || declaration.IsTypeOnly || element.AsExportSpecifier().IsTypeOnly,
						name:   binding.source,
					})
					continue
				}
				addLocal(local.Text())
			}
			continue
		case ast.KindExportAssignment:
			if statement.AsExportAssignment().IsExportEquals {
				continue
			}
			if expression := skipParens(statement.Expression()); expression != nil && expression.Kind == ast.KindIdentifier {
				addLocal(expression.Text())
			}
			continue
		}
		if modifierFlags(statement)&ast.ModifierFlagsExport == 0 {
			continue
		}
		switch statement.Kind {
		case ast.KindVariableStatement:
			for _, declarator := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
				for _, name := range bindingNames(declarator.Name(), nil) {
					addLocal(name)
				}
			}
		case ast.KindFunctionDeclaration, ast.KindClassDeclaration, ast.KindEnumDeclaration, ast.KindInterfaceDeclaration,
			ast.KindTypeAliasDeclaration, ast.KindImportEqualsDeclaration, ast.KindModuleDeclaration:
			if name := statement.Name(); name != nil && name.Kind == ast.KindIdentifier {
				addLocal(name.Text())
			}
		}
	}

	// Re-exported imports sit with their import declaration, so the facts follow the order of those statements.
	sort.SliceStable(reexports, func(i, j int) bool { return reexports[i].start < reexports[j].start })
	byPosition := map[int]int{}
	allTypes := map[int]bool{}
	for _, entry := range reexports {
		index, seen := byPosition[entry.position]
		if !seen {
			byPosition[entry.position] = len(facts)
			allTypes[entry.position] = true
			facts = append(facts, ImportFact{
				Specifier: entry.specifier, Kind: ImportValue, Reexport: true, Names: []string{}, Bindings: []string{},
				Position: entry.position,
			})
			index = len(facts) - 1
		}
		if !entry.isType {
			allTypes[entry.position] = false
		}
		// One name for all of them is all of them.
		switch {
		case facts[index].ReexportsAll:
		case entry.name == "":
			facts[index].ReexportsAll, facts[index].Reexports = true, nil
		case !slices.Contains(facts[index].Reexports, entry.name):
			facts[index].Reexports = append(facts[index].Reexports, entry.name)
		}
		if allTypes[entry.position] {
			facts[index].Kind = ImportType
		} else {
			facts[index].Kind = ImportValue
		}
	}
	return facts, localExports
}

func dynamicImports(text string, root *ast.Node, facts []ImportFact, stopsAt int) []ImportFact {
	var visit func(n *ast.Node) bool
	visit = func(n *ast.Node) bool {
		if isReparsed(n) && n.Kind != ast.KindAsExpression && n.Kind != ast.KindSatisfiesExpression &&
			n.Kind != ast.KindTypeAssertionExpression {
			return false
		}
		if isImportCall(n) {
			if args := n.Arguments(); len(args) > 0 {
				argument := skipParens(args[0])
				position := skipTrivia(text, argument.Pos())
				if specifier, ok := stringValue(text, position, argument.End()); ok && (stopsAt < 0 || n.End() <= stopsAt) {
					facts = append(facts, ImportFact{
						Specifier: specifier, Kind: ImportDynamic, Names: []string{}, Bindings: []string{},
						Position: position,
					})
				}
			}
		}
		n.ForEachChild(visit)
		return false
	}
	root.ForEachChild(visit)
	return facts
}

// ── generated header ───────────────────────────────────────────────────────

func skipTrivia(text string, pos int) int {
	return scanner.SkipTrivia(text, pos)
}

func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// hasGeneratedHeader: a comment that starts before the first statement and within the first 4096 UTF-16 units
// says the file is generated.
func hasGeneratedHeader(text string, firstStatement int, p positions) bool {
	limit := p.at(firstStatement)
	if limit > headerWindow {
		limit = headerWindow
	}
	i := 0
	if strings.HasPrefix(text, "#!") {
		for i < len(text) && !isLineTerminatorAt(text, i) {
			i++
		}
	}
	for i < len(text) && i < firstStatement {
		r, size := utf8.DecodeRuneInString(text[i:])
		switch {
		case isJSWhitespace(r):
			i += size
		case strings.HasPrefix(text[i:], "//"):
			start := i
			end := i + 2
			for end < len(text) && !isLineTerminatorAt(text, end) {
				end++
			}
			if p.at(start) < limit && generatedHeader.MatchString(asciiLower(text[start+2:end])) {
				return true
			}
			i = end
		case strings.HasPrefix(text[i:], "/*"):
			start := i
			close := strings.Index(text[i+2:], "*/")
			end := len(text)
			valueEnd := len(text)
			if close >= 0 {
				valueEnd = i + 2 + close
				end = valueEnd + 2
			}
			if p.at(start) < limit && generatedHeader.MatchString(asciiLower(text[start+2:valueEnd])) {
				return true
			}
			i = end
		default:
			return false
		}
	}
	return false
}

func isLineTerminatorAt(text string, i int) bool {
	switch text[i] {
	case '\n', '\r':
		return true
	case 0xE2:
		return strings.HasPrefix(text[i:], " ") || strings.HasPrefix(text[i:], " ")
	}
	return false
}

// ambientDeclareErrors reports `declare` inside an already ambient namespace or module, which the reference parser
// refuses while this one leaves it to the checker.
func ambientDeclareErrors(statements []*ast.Node, declarationFile, ambient bool, errors []string) []string {
	for _, statement := range statements {
		if isReparsed(statement) {
			continue
		}
		flags := modifierFlags(statement)
		if ambient && flags&ast.ModifierFlagsAmbient != 0 && flags&ast.ModifierFlagsExport == 0 {
			errors = append(errors, "A 'declare' modifier cannot be used in an already ambient context.")
		}
		if statement.Kind != ast.KindModuleDeclaration {
			continue
		}
		inner := ambient || declarationFile || flags&ast.ModifierFlagsAmbient != 0
		body := statement.Body()
		for body != nil && body.Kind == ast.KindModuleDeclaration {
			body = body.Body()
		}
		if body != nil && body.Kind == ast.KindModuleBlock {
			errors = ambientDeclareErrors(body.Statements(), declarationFile, inner, errors)
		}
	}
	return errors
}

func numericEnumMember(root *ast.Node) *ast.Node {
	var found *ast.Node
	var visit func(n *ast.Node) bool
	visit = func(n *ast.Node) bool {
		if n.Kind == ast.KindEnumMember && n.Name() != nil && n.Name().Kind == ast.KindNumericLiteral {
			found = n
			return true
		}
		return n.ForEachChild(visit)
	}
	root.ForEachChild(visit)
	return found
}
