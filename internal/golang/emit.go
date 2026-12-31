package golang

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/veksa/shallowlint/internal/model"
)

// packageModel is what one package adds to the model.
type packageModel struct {
	items      []model.Item
	references []model.Reference
	imports    []model.ImportEdge
	generated  []model.Pair
	// leftOutUses are what the files of the package's folder that the model leaves out use.
	leftOutUses []model.LeftOutUse
	unresolved  []string
	// names are what the package's templates call by name, and what it reads off values of types that are not known, as
	// `file: name`.
	names []string
	files []string
}

// emitter writes the model records of one package.
type emitter struct {
	l     *loader
	p     *pkg
	info  *types.Info
	keys  map[token.Pos]string
	out   *packageModel
	known map[*types.Package]*pkg
	// shapes marks the structs whose fields carry serialization tags, by key.
	types map[string]*model.Item
	// own is the package's own build, not its test build.
	own bool
}

// moduleOf is the model module of a repository file: its package. A package's module is its folder; the folder's
// own module, which holds the package and the packages below it, takes a slash: `internal/store` is the package,
// `internal/store/` the folder. The package at the root of the repository is `.`, the root folder "".
func (l *loader) moduleOf(file string) string {
	return packageModule(folderOf(file))
}

func packageModule(folder string) string {
	if folder == "" {
		return "."
	}
	return folder
}

func folderModule(folder string) string {
	if folder == "" {
		return ""
	}
	return folder + "/"
}

func folderOf(file string) string {
	dir := path.Dir(file)
	if dir == "." {
		return ""
	}
	return dir
}

func (l *loader) emit(p *pkg, sources []*source, info *types.Info) {
	// A test build of a package starts from the keys of the package's own items.
	own := p.keys == nil
	keys := maps.Clone(p.keys)
	if keys == nil {
		keys = map[token.Pos]string{}
	}
	e := &emitter{l: l, p: p, info: info, keys: keys, out: &packageModel{}, known: map[*types.Package]*pkg{}, types: map[string]*model.Item{}, own: own}
	var kept []*source
	for _, s := range sources {
		switch s.generated {
		case "":
			kept = append(kept, s)
			e.out.files = append(e.out.files, s.rel)
		case "skip":
		default:
			e.out.generated = append(e.out.generated, model.Pair{Key: s.rel, Value: s.generated})
		}
	}
	typeKeys := map[string]string{}
	for _, s := range kept {
		for _, decl := range s.file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
				for _, spec := range gen.Specs {
					e.declareType(s, spec.(*ast.TypeSpec), typeKeys)
				}
			}
		}
	}
	for _, s := range kept {
		handed := handedOut(s.text)
		for _, decl := range s.file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok == token.VAR || d.Tok == token.CONST {
					numbered := 0
					for _, spec := range d.Specs {
						spec := spec.(*ast.ValueSpec)
						// A constant without a value repeats the one above.
						if len(spec.Values) > 0 {
							numbered = 0
							if e.usesIota(spec) {
								numbered, _, _ = s.position(d.Pos())
							}
						}
						e.declareValues(s, spec, d.Tok == token.CONST, numbered)
					}
				}
			case *ast.FuncDecl:
				e.declareFunc(s, d, typeKeys, handed)
			}
		}
	}
	slices.SortStableFunc(e.out.items, func(a, b model.Item) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return offsetOf(a.Key) - offsetOf(b.Key)
	})
	p.keys = e.keys
	edges := newEdges()
	for _, s := range kept {
		w := &walker{e: e, s: s, edges: edges, built: map[*types.Var]bool{}}
		w.file(s.file)
		e.importEdges(s, edges)
		if own {
			e.namesByText(s)
		}
	}
	for _, s := range sources {
		if s.generated != "" && s.generated != "skip" && own {
			e.leftOutUses(s, l.moduleOf(s.rel))
		}
	}
	e.out.imports = edges.all()
	p.out = e.out
}

func offsetOf(key string) int {
	i := strings.LastIndexByte(key, ':')
	n, _ := strconv.Atoi(key[i+1:])
	return n
}

// position is the line, the column and the offset of a position in UTF-16 code units, as the other languages count.
func (s *source) position(pos token.Pos) (line, column, offset int) {
	at := s.tf.Offset(pos)
	line = s.tf.PositionFor(pos, false).Line
	start := s.tf.Offset(s.tf.LineStart(line))
	column = 1 + utf16Len(s.text[start:at])
	if s.lineUnits == nil {
		s.lineUnits = lineUnits(s.text, s.tf)
	}
	if len(s.lineUnits) == 0 {
		return line, column, at
	}
	return line, column, s.lineUnits[line-1] + column - 1
}

// lineUnits are the UTF-16 offsets of the file's line starts, or an empty list for an ASCII file, whose offsets
// are its byte offsets.
func lineUnits(text []byte, tf *token.File) []int {
	if isASCII(text) {
		return []int{}
	}
	units := make([]int, tf.LineCount())
	previous, count := 0, 0
	for i := range units {
		start := tf.Offset(tf.LineStart(i + 1))
		count += utf16Len(text[previous:start])
		units[i] = count
		previous = start
	}
	return units
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func utf16Len(b []byte) int {
	n := 0
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		b = b[size:]
		if r == utf8.RuneError && size == 1 {
			// A byte that is not UTF-8 counts as one unit, as a decoder that replaces it does.
			n++
			continue
		}
		n += utf16.RuneLen(r)
	}
	return n
}

// add records an item and returns its key.
func (e *emitter) add(s *source, name *ast.Ident, item model.Item) string {
	line, column, offset := s.position(name.Pos())
	item.Key = s.rel + ":" + strconv.Itoa(offset)
	item.Name = name.Name
	item.Module = e.l.moduleOf(s.rel)
	item.File = s.rel
	item.Line, item.Column = line, column
	if item.Visibility == "" {
		item.Visibility = visibility(name.Name)
	}
	if item.Decorators == nil {
		item.Decorators = []string{}
	}
	e.keys[name.Pos()] = item.Key
	e.out.items = append(e.out.items, item)
	return item.Key
}

var errorInterface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

// isError: the named type, or a pointer to it, implements `error`.
func (e *emitter) isError(name *ast.Ident) bool {
	obj, ok := e.info.Defs[name].(*types.TypeName)
	if !ok {
		return false
	}
	return types.Implements(obj.Type(), errorInterface) || types.Implements(types.NewPointer(obj.Type()), errorInterface)
}

func visibility(name string) string {
	if token.IsExported(name) {
		return "public"
	}
	return "private"
}

func (e *emitter) declareType(s *source, spec *ast.TypeSpec, typeKeys map[string]string) {
	if spec.Name.Name == "_" {
		return
	}
	exported := token.IsExported(spec.Name.Name)
	item := model.Item{Kind: "type", Exported: exported}
	if !spec.Assign.IsValid() {
		switch t := spec.Type.(type) {
		case *ast.StructType:
			item.Kind = "class"
			if embedded := firstEmbedded(t); embedded != "" {
				item.Extends = &embedded
			}
			item.DataShape = isTagged(t) || allExported(t)
			item.Supertypes = embeddedTypes(t.Fields)
		case *ast.InterfaceType:
			item.Kind = "interface"
			item.Abstract = true
			item.Supertypes = embeddedTypes(t.Methods)
		}
	}
	key := e.add(s, spec.Name, item)
	if item.Kind == "class" && e.isError(spec.Name) {
		// Its fields are what the error is returned to tell, as an error class's are.
		added := &e.out.items[len(e.out.items)-1]
		added.Decorators = append(added.Decorators, "error")
	}
	typeKeys[spec.Name.Name] = key
	if obj, ok := e.info.Defs[spec.Name].(*types.TypeName); ok && e.own {
		e.l.mu.Lock()
		if e.l.named == nil {
			e.l.named = map[string]*types.TypeName{}
		}
		e.l.named[key] = obj
		e.l.mu.Unlock()
	}
	switch t := spec.Type.(type) {
	case *ast.StructType:
		e.declareFields(s, t, key, exported)
	case *ast.InterfaceType:
		for _, field := range t.Methods.List {
			if _, ok := field.Type.(*ast.FuncType); !ok {
				continue
			}
			for _, name := range field.Names {
				if name.Name == "_" {
					continue
				}
				e.add(s, name, model.Item{Kind: "method", Parent: &key, Exported: exported && token.IsExported(name.Name), Abstract: true})
			}
		}
	}
}

// declareFields records a struct's fields, an embedded one under its type's name, and the fields of a struct type
// written in place under the field that holds it.
func (e *emitter) declareFields(s *source, st *ast.StructType, parent string, exported bool) {
	if st.Fields == nil {
		return
	}
	for _, field := range st.Fields.List {
		names := field.Names
		if len(names) == 0 {
			if name := embeddedName(field.Type); name != nil {
				names = []*ast.Ident{name}
			}
		}
		for _, name := range names {
			if name.Name == "_" {
				continue
			}
			key := e.add(s, name, model.Item{Kind: "field", Parent: &parent, Exported: exported && token.IsExported(name.Name)})
			if inner, ok := unstar(field.Type).(*ast.StructType); ok {
				e.declareFields(s, inner, key, exported && token.IsExported(name.Name))
			}
		}
	}
}

// embeddedName is the name an embedded field goes by: its type's name.
func embeddedName(expr ast.Expr) *ast.Ident {
	for {
		switch t := expr.(type) {
		case *ast.Ident:
			return t
		case *ast.StarExpr:
			expr = t.X
		case *ast.SelectorExpr:
			return t.Sel
		case *ast.IndexExpr:
			expr = t.X
		case *ast.IndexListExpr:
			expr = t.X
		case *ast.ParenExpr:
			expr = t.X
		default:
			return nil
		}
	}
}

// embeddedTypes lists the types a struct or interface embeds, as written and without type arguments: `Base`,
// `sync.Mutex`. An interface's union constraints (`~int | ~string`) are not types it embeds.
func embeddedTypes(fields *ast.FieldList) []string {
	if fields == nil {
		return nil
	}
	var names []string
	for _, field := range fields.List {
		if len(field.Names) > 0 {
			continue
		}
		expr := field.Type
		for {
			switch t := expr.(type) {
			case *ast.StarExpr:
				expr = t.X
				continue
			case *ast.IndexExpr:
				expr = t.X
				continue
			case *ast.IndexListExpr:
				expr = t.X
				continue
			case *ast.ParenExpr:
				expr = t.X
				continue
			}
			break
		}
		switch t := expr.(type) {
		case *ast.Ident:
			names = append(names, t.Name)
		case *ast.SelectorExpr:
			if pkg, ok := t.X.(*ast.Ident); ok {
				names = append(names, pkg.Name+"."+t.Sel.Name)
			}
		}
	}
	return names
}

func firstEmbedded(st *ast.StructType) string {
	if st.Fields == nil {
		return ""
	}
	for _, field := range st.Fields.List {
		if len(field.Names) == 0 {
			if name := embeddedName(field.Type); name != nil {
				return name.Name
			}
		}
	}
	return ""
}

// serializationTags are the struct tag keys of encoders, decoders and mappers: a struct whose fields carry them
// describes data that is stored or sent, like a class with a serialization annotation in other languages.
var serializationTags = []string{"json", "yaml", "xml", "toml", "db", "bson", "gorm", "protobuf", "msgpack", "mapstructure", "sql", "bun", "pg", "dynamodbav", "firestore", "datastore", "csv", "form", "query", "env", "hcl", "cbor", "avro", "parquet", "redis", "ini", "koanf", "validate"}

// allExported: a struct whose every field is exported. A Go field is private to its package unless its name says
// otherwise, so a struct that exports them all is a record handed out on purpose (a key, a wire value, options),
// as a Rust struct with every field `pub` is.
func allExported(st *ast.StructType) bool {
	if st.Fields == nil || len(st.Fields.List) == 0 {
		return false
	}
	for _, field := range st.Fields.List {
		if len(field.Names) == 0 {
			if name := embeddedName(field.Type); name == nil || !name.IsExported() {
				return false
			}
			continue
		}
		for _, name := range field.Names {
			if !token.IsExported(name.Name) {
				return false
			}
		}
	}
	return true
}

func isTagged(st *ast.StructType) bool {
	if st.Fields == nil {
		return false
	}
	for _, field := range st.Fields.List {
		if field.Tag == nil {
			continue
		}
		tag, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			continue
		}
		for _, key := range serializationTags {
			if _, ok := reflect.StructTag(tag).Lookup(key); ok {
				return true
			}
		}
	}
	return false
}

func unstar(expr ast.Expr) ast.Expr {
	for {
		switch t := expr.(type) {
		case *ast.StarExpr:
			expr = t.X
		case *ast.ParenExpr:
			expr = t.X
		default:
			return expr
		}
	}
}

func (e *emitter) declareValues(s *source, spec *ast.ValueSpec, constant bool, numbered int) {
	for _, name := range spec.Names {
		if name.Name == "_" {
			continue
		}
		item := model.Item{Kind: "variable", Exported: token.IsExported(name.Name), Constant: constant, Readonly: constant, Numbered: numbered}
		if constant {
			item.Set = e.setOf(name, spec)
		}
		e.add(s, name, item)
	}
}

// setOf is the type of the package a constant is a value of, as an enum has them. A constant made of the type's other
// values (`All = Read | Write`) is none of its own.
func (e *emitter) setOf(name *ast.Ident, spec *ast.ValueSpec) string {
	constant, ok := e.info.Defs[name].(*types.Const)
	if !ok {
		return ""
	}
	named, ok := types.Unalias(constant.Type()).(*types.Named)
	if !ok || named.Obj().Pkg() != constant.Pkg() {
		return ""
	}
	made := false
	for _, value := range spec.Values {
		ast.Inspect(value, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				other, ok := e.info.Uses[id].(*types.Const)
				made = made || ok && types.Identical(other.Type(), constant.Type())
			}
			return !made
		})
	}
	if made {
		return ""
	}
	return named.Obj().Name()
}

func (e *emitter) usesIota(spec *ast.ValueSpec) bool {
	found := false
	for _, value := range spec.Values {
		ast.Inspect(value, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			found = found || ok && e.info.Uses[id] == types.Universe.Lookup("iota")
			return !found
		})
	}
	return found
}

func (e *emitter) declareFunc(s *source, d *ast.FuncDecl, typeKeys, handed map[string]string) {
	name := d.Name.Name
	if name == "_" || (d.Recv == nil && name == "init") {
		return
	}
	if d.Recv == nil || len(d.Recv.List) == 0 {
		item := model.Item{Kind: "function", Exported: token.IsExported(name)}
		if directive := handed[name]; directive != "" {
			item.Decorators = []string{directive}
		}
		e.add(s, d.Name, item)
		return
	}
	receiver := embeddedName(d.Recv.List[0].Type)
	if receiver == nil {
		return
	}
	parent, ok := typeKeys[receiver.Name]
	if !ok {
		// The type is one of the package's, in a file the model has not: a generated one, or in a test build, where
		// the method stands alone, a file that is no test. Nothing tells who calls a method of a type the model does
		// not know, so it is no item, and what its body uses is used by the package.
		if !e.own {
			e.add(s, d.Name, model.Item{Kind: "function", Exported: token.IsExported(name)})
		}
		return
	}
	e.add(s, d.Name, model.Item{Kind: "method", Parent: &parent, Exported: token.IsExported(receiver.Name) && token.IsExported(name)})
}

// handOut is a comment line that hands a function out by its name to code no import leads to: C code (`//export`), the
// host of a WebAssembly program, another package's declaration without a body.
var handOut = regexp.MustCompile(`(?m)^//(export|go:linkname)[ \t]+(\w+)|^//(go:wasmexport)[ \t][^\n]*\n(?://[^\n]*\n)*func[ \t]+(\w+)`)

// handedOut are the functions a file hands out, each with the word that does it.
func handedOut(text []byte) map[string]string {
	if !bytes.Contains(text, []byte("//export")) && !bytes.Contains(text, []byte("//go:linkname")) && !bytes.Contains(text, []byte("//go:wasmexport")) {
		return nil
	}
	names := map[string]string{}
	for _, m := range handOut.FindAllSubmatch(text, -1) {
		names[string(m[2])+string(m[4])] = string(m[1]) + string(m[3])
	}
	return names
}

// edges are the import edges of a package, by source and target module, in the order they are found. An edge is a
// value edge when any of its imports is.
type edges struct {
	list  []model.ImportEdge
	value []bool
	index map[string]int
}

func newEdges() *edges { return &edges{index: map[string]int{}} }

func (g *edges) add(edge model.ImportEdge) {
	id := edge.From + "\x00" + edge.To
	if i, ok := g.index[id]; ok {
		g.value[i] = g.value[i] || edge.Kind == "value"
		return
	}
	g.index[id] = len(g.list)
	g.list = append(g.list, edge)
	g.value = append(g.value, edge.Kind == "value")
}

// all is the edges, each with the kind its imports add up to.
func (g *edges) all() []model.ImportEdge {
	out := make([]model.ImportEdge, 0, len(g.list))
	for i, edge := range g.list {
		if g.value[i] {
			edge.Kind = "value"
		}
		out = append(out, edge)
	}
	return out
}

// importEdges adds a file's imports: each is an edge that runs at load time, as package initialization does. With
// file modules, the edges to the repository's packages come from the references instead.
func (e *emitter) importEdges(s *source, g *edges) {
	from := e.l.moduleOf(s.rel)
	for _, spec := range s.file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil || importPath == "C" || importPath == "unsafe" {
			continue
		}
		line, _, _ := s.position(spec.Pos())
		dir, k := e.l.resolve(importPath, e.p)
		if dir == "" {
			e.out.unresolved = append(e.out.unresolved, s.rel+": "+importPath)
			continue
		}
		to := "package:" + importPath
		if k == fromRepo {
			// An import of a package the model holds, even one that closes a cycle the go command would refuse.
			e.l.mu.Lock()
			target := e.l.pkgs[dir]
			e.l.mu.Unlock()
			if target != nil && target.emitted != nil {
				to = packageModule(filepath.ToSlash(mustRel(e.l.root, dir)))
			}
		}
		if to == from {
			continue
		}
		g.add(model.ImportEdge{From: from, To: to, Kind: "value", Specifier: importPath, File: s.rel, Line: line})
	}
}

// targetOf is the model key of the item an object is, or "" when the model has no such item: a local, a parameter,
// a declaration of a package outside the repository.
func (e *emitter) targetOf(obj types.Object) string {
	switch o := obj.(type) {
	case *types.Var:
		obj = o.Origin()
	case *types.Func:
		obj = o.Origin()
	case *types.PkgName, *types.Label, *types.Builtin, *types.Nil:
		return ""
	}
	owner := obj.Pkg()
	if owner == nil {
		return ""
	}
	p, ok := e.known[owner]
	if !ok {
		e.l.mu.Lock()
		p = e.l.byTypes[owner]
		e.l.mu.Unlock()
		e.known[owner] = p
	}
	if p == nil || p.keys == nil {
		return ""
	}
	return p.keys[obj.Pos()]
}

// walker reads the references of one file.
type walker struct {
	e     *emitter
	s     *source
	edges *edges
	stack []ast.Node
	// owners are the keys of the declarations the walk is in, "" where there is none.
	owners []string
	// params are the parameters of the functions the walk is in.
	params []map[types.Object]bool
	depth  int
	// built are the local variables that only hold values their function built (collectBuilt).
	built map[*types.Var]bool
	// pointers are what the functions do through their local variables (collectPointers).
	pointers pointers
}

func (w *walker) file(f *ast.File) {
	for _, decl := range f.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
			continue
		}
		ast.Inspect(decl, w.visit)
	}
}

func (w *walker) visit(n ast.Node) bool {
	if n == nil {
		top := w.stack[len(w.stack)-1]
		if body, ok := top.(*ast.BlockStmt); ok && w.isBody(body) {
			w.depth--
		}
		w.stack = w.stack[:len(w.stack)-1]
		switch top.(type) {
		case *ast.FuncDecl, *ast.TypeSpec, *ast.ValueSpec, *ast.Field:
			w.owners = w.owners[:len(w.owners)-1]
		}
		switch top.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			w.params = w.params[:len(w.params)-1]
		}
		return true
	}
	if spec, ok := w.above(0).(*ast.ValueSpec); ok && len(spec.Names) == len(spec.Values) {
		// `var a, b = f(), g()`: each name has a value of its own.
		if value, ok := n.(ast.Expr); ok {
			if i := slices.Index(spec.Values, value); i > 0 {
				w.owners = w.owners[:len(w.owners)-1]
				w.owners = append(w.owners, w.keyOr(spec.Names[i]))
			}
		}
	}
	w.stack = append(w.stack, n)
	switch node := n.(type) {
	case *ast.FuncDecl:
		w.owners = append(w.owners, w.keyOr(node.Name))
		set := map[types.Object]bool{}
		w.addParams(set, node.Recv)
		w.addParams(set, node.Type.Params)
		w.addParams(set, node.Type.Results)
		w.params = append(w.params, set)
		w.collectBuilt(node.Body)
		w.collectPointers(node.Body)
	case *ast.FuncLit:
		set := map[types.Object]bool{}
		w.addParams(set, node.Type.Params)
		w.addParams(set, node.Type.Results)
		w.params = append(w.params, set)
		if len(w.params) == 1 {
			// A function literal of the package; one inside a function is collected with it.
			w.collectBuilt(node.Body)
			w.collectPointers(node.Body)
		}
	case *ast.TypeSpec:
		w.owners = append(w.owners, w.keyOr(node.Name))
	case *ast.ValueSpec:
		var name *ast.Ident
		if len(node.Names) > 0 {
			name = node.Names[0]
		}
		w.owners = append(w.owners, w.keyOr(name))
	case *ast.Field:
		var name *ast.Ident
		if len(node.Names) > 0 {
			name = node.Names[0]
		} else {
			name = embeddedName(node.Type)
		}
		w.owners = append(w.owners, w.keyOr(name))
	case *ast.BlockStmt:
		if w.isBody(node) {
			w.depth++
		}
	case *ast.Ident:
		w.ident(node)
	}
	return true
}

// keyOr is the key of the item a declared name is, or the enclosing owner's when it is none.
func (w *walker) keyOr(name *ast.Ident) string {
	if name != nil {
		if key, ok := w.e.keys[name.Pos()]; ok {
			return key
		}
	}
	if len(w.owners) > 0 {
		return w.owners[len(w.owners)-1]
	}
	return ""
}

// isBody: the block, the last node of the stack, is a function's body, whose code runs when the function is called,
// not at load time. The body of `init` is none: it runs once, as its package loads.
func (w *walker) isBody(block *ast.BlockStmt) bool {
	if len(w.stack) < 2 {
		return false
	}
	switch fn := w.stack[len(w.stack)-2].(type) {
	case *ast.FuncDecl:
		return fn.Body == block && (fn.Recv != nil || fn.Name.Name != "init")
	case *ast.FuncLit:
		return fn.Body == block
	}
	return false
}

func (w *walker) addParams(set map[types.Object]bool, fields *ast.FieldList) {
	if fields == nil {
		return
	}
	for _, field := range fields.List {
		for _, name := range field.Names {
			if obj := w.e.info.Defs[name]; obj != nil {
				set[obj] = true
			}
		}
	}
}

// above is the node i levels above the identifier being read (0 is the identifier itself), or nil.
func (w *walker) above(i int) ast.Node {
	if i >= len(w.stack) {
		return nil
	}
	return w.stack[len(w.stack)-1-i]
}

func (w *walker) ident(id *ast.Ident) {
	obj := w.e.info.Uses[id]
	if obj == nil {
		w.unknown(id)
		return
	}
	target := w.e.targetOf(obj)
	if target == "" {
		return
	}
	u := w.classify(id, obj)
	if u.skip {
		return
	}
	line, column, _ := w.s.position(id.Pos())
	var from *string
	if owner := w.owners[len(w.owners)-1]; owner != "" {
		from = &owner
	}
	module := w.e.l.moduleOf(w.s.rel)
	w.e.out.references = append(w.e.out.references, model.Reference{
		Target: target, From: from, Module: module, File: w.s.rel, Line: line, Column: column, Access: u.access,
		InFunction: w.depth > 0, OnLocal: u.onLocal, HandedOver: u.handedOver, Owned: u.owned,
	})
}

// usage is how an identifier uses what it names.
type usage struct {
	// access is `type`, `call`, `read`, `write` or `mutate`.
	access string
	// onLocal: a write goes through a variable the function itself declares; owned: through a value the function
	// built itself.
	onLocal, owned bool
	// handedOver: the name is only passed on.
	handedOver bool
	// skip is a field named in a composite literal: building a value, not reaching into one.
	skip bool
}

func plain(access string) usage { return usage{access: access} }

// classify tells how an identifier uses what it names.
func (w *walker) classify(id *ast.Ident, obj types.Object) usage {
	var expr ast.Expr = id
	level := 1
	if sel, ok := w.above(1).(*ast.SelectorExpr); ok && sel.Sel == id {
		expr = sel
		level = 2
	}
	for {
		paren, ok := w.above(level).(*ast.ParenExpr)
		if !ok {
			break
		}
		expr = paren
		level++
	}
	user := w.above(level)
	switch obj.(type) {
	case *types.TypeName:
		switch u := user.(type) {
		case *ast.CompositeLit:
			if u.Type == expr {
				return plain("call")
			}
		case *ast.CallExpr:
			if u.Fun == expr {
				return plain("call")
			}
		case *ast.IndexExpr, *ast.IndexListExpr:
			switch outer := w.above(level + 1).(type) {
			case *ast.CompositeLit:
				if outer.Type == user {
					return plain("call")
				}
			case *ast.CallExpr:
				if outer.Fun == user {
					return plain("call")
				}
			}
		}
		return plain("type")
	case *types.Func:
		switch u := user.(type) {
		case *ast.CallExpr:
			if u.Fun == expr {
				return plain("call")
			}
		case *ast.IndexExpr, *ast.IndexListExpr:
			if outer, ok := w.above(level + 1).(*ast.CallExpr); ok && outer.Fun == user {
				return plain("call")
			}
		}
		return usage{access: "read", handedOver: w.handedOver(user, expr, level)}
	}
	if v, ok := obj.(*types.Var); ok && v.IsField() && expr == ast.Expr(id) {
		if kv, ok := user.(*ast.KeyValueExpr); ok && kv.Key == expr {
			if _, ok := w.above(level + 1).(*ast.CompositeLit); ok {
				return usage{skip: true}
			}
		}
	}
	if isWritten(user, expr) {
		return w.changed("write", expr)
	}
	if w.changedWithin(level, expr, obj) {
		return w.changed("mutate", expr)
	}
	switch u := user.(type) {
	case *ast.UnaryExpr:
		if u.Op == token.AND && u.X == expr && w.changedThrough(level) {
			return w.changed("mutate", expr)
		}
	case *ast.CallExpr:
		if len(u.Args) > 0 && u.Args[0] == expr && w.isBuiltin(u.Fun, "delete", "clear") {
			return w.changed("mutate", expr)
		}
	}
	return usage{access: "read", handedOver: w.handedOver(user, expr, level)}
}

// changedWithin: something is written in what expr holds, the expression right below `level`: a field or an element
// of it, or what it points to. A field is judged by what is written right in it, as deeper ones are other types'; a
// package variable at any depth (`Current.Server.Port = 1`), as all of it is that variable's.
func (w *walker) changedWithin(level int, expr ast.Expr, obj types.Object) bool {
	for {
		step, _ := w.above(level).(ast.Expr)
		if step == nil || inner(step) != expr {
			return false
		}
		level++
		for {
			paren, ok := w.above(level).(*ast.ParenExpr)
			if !ok {
				break
			}
			step = paren
			level++
		}
		user := w.above(level)
		if isWritten(user, step) || isAddressed(user, step) && w.changedThrough(level) {
			return true
		}
		if obj.Pkg() == nil || obj.Parent() != obj.Pkg().Scope() {
			return false
		}
		if call, ok := user.(*ast.CallExpr); ok && len(call.Args) > 0 && call.Args[0] == step && w.isBuiltin(call.Fun, "delete", "clear") {
			return true
		}
		expr = step
	}
}

// changed is a write or a mutation of expr, with where it lands.
func (w *walker) changed(access string, expr ast.Expr) usage {
	return usage{access: access, onLocal: w.onLocal(expr), owned: w.owned(expr)}
}

func inner(n ast.Node) ast.Expr {
	switch u := n.(type) {
	case *ast.SelectorExpr:
		return u.X
	case *ast.IndexExpr:
		return u.X
	case *ast.StarExpr:
		return u.X
	}
	return nil
}

// isWritten: the expression is assigned to, incremented or decremented, or assigned by a range clause.
func isWritten(user ast.Node, expr ast.Expr) bool {
	switch u := user.(type) {
	case *ast.AssignStmt:
		return slices.Contains(u.Lhs, expr)
	case *ast.IncDecStmt:
		return u.X == expr
	case *ast.RangeStmt:
		return u.Tok == token.ASSIGN && (u.Key == expr || u.Value == expr)
	}
	return false
}

func isAddressed(user ast.Node, expr ast.Expr) bool {
	u, ok := user.(*ast.UnaryExpr)
	return ok && u.Op == token.AND && u.X == expr
}

// isBuiltin: the called function is one of the built-in ones named, or any of them when none is.
func (w *walker) isBuiltin(fun ast.Expr, names ...string) bool {
	id, ok := unparen(fun).(*ast.Ident)
	if !ok {
		return false
	}
	_, builtin := w.e.info.Uses[id].(*types.Builtin)
	return builtin && (len(names) == 0 || slices.Contains(names, id.Name))
}

func unparen(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok {
			return expr
		}
		expr = paren.X
	}
}

// handedOver: the name is only passed on — a call argument, an element or a value of a composite literal — not called
// or looked into. Arguments of built-ins and conversions are looked into.
func (w *walker) handedOver(user ast.Node, expr ast.Expr, level int) bool {
	switch u := user.(type) {
	case *ast.CallExpr:
		if u.Fun == expr || !slices.Contains(u.Args, expr) {
			return false
		}
		if id, ok := unparen(u.Fun).(*ast.Ident); ok {
			if _, builtin := w.e.info.Uses[id].(*types.Builtin); builtin {
				return false
			}
		}
		if w.isType(u.Fun) {
			return false
		}
		return true
	case *ast.CompositeLit:
		return slices.Contains(u.Elts, expr)
	case *ast.KeyValueExpr:
		_, inLiteral := w.above(level + 1).(*ast.CompositeLit)
		return inLiteral && u.Value == expr
	}
	return false
}

// isType: the expression names a type, so a call of it is a conversion.
func (w *walker) isType(expr ast.Expr) bool {
	var id *ast.Ident
	switch t := unparen(expr).(type) {
	case *ast.Ident:
		id = t
	case *ast.SelectorExpr:
		id = t.Sel
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.InterfaceType, *ast.StructType, *ast.StarExpr:
		return true
	default:
		return false
	}
	_, ok := w.e.info.Uses[id].(*types.TypeName)
	return ok
}

// onLocal: the written expression starts at a variable the function itself declares, so the write fills in a value
// the function is building; or at a parameter or receiver passed by value, reached without a pointer, a slice or a
// map on the way, so the write changes the function's own copy. Not a package variable.
func (w *walker) onLocal(expr ast.Expr) bool {
	v, path := w.chain(expr)
	if v == nil {
		return false
	}
	for _, set := range w.params {
		if set[v] {
			return w.byValue(path)
		}
	}
	return true
}

// owned: the write lands in a value the function has to itself, so setting its fields is building it, whatever its
// type. The written expression starts at a variable, a parameter or a receiver that holds the value itself, a copy
// whoever it came from; or at a local variable that only ever holds the address of a value the function built, a
// composite literal's or `new(T)`'s. From there it reaches the field through no pointer, slice or map.
func (w *walker) owned(expr ast.Expr) bool {
	v, path := w.chain(expr)
	if v == nil {
		return false
	}
	if w.byValue(path) {
		return true
	}
	if !w.built[v] {
		return false
	}
	for _, set := range w.params {
		if set[v] {
			return false
		}
	}
	return w.byValue(path[:len(path)-1])
}

// chain is the local variable a selector, index or star chain starts at, and the steps from the outermost down; nil
// when the expression is no chain or starts elsewhere — a package variable, a field, a call.
func (w *walker) chain(expr ast.Expr) (*types.Var, []ast.Expr) {
	root := expr
	var path []ast.Expr
	for {
		switch t := root.(type) {
		case *ast.SelectorExpr:
			path = append(path, t)
			root = t.X
			continue
		case *ast.IndexExpr:
			path = append(path, t)
			root = t.X
			continue
		case *ast.StarExpr:
			path = append(path, t)
			root = t.X
			continue
		case *ast.ParenExpr:
			root = t.X
			continue
		}
		break
	}
	if root == expr {
		return nil, nil
	}
	id, ok := root.(*ast.Ident)
	if !ok {
		return nil, nil
	}
	v, ok := w.e.info.Uses[id].(*types.Var)
	if !ok || v.IsField() || v.Parent() == nil || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
		return nil, nil
	}
	return v, path
}

// collectBuilt marks the local variables of a function body that only ever hold a value built there: every
// assignment gives them a composite literal, its address or `new(T)`, or they are declared as a struct's zero value,
// and their address is never taken. Parameters are not locals.
func (w *walker) collectBuilt(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	verdict := map[*types.Var]bool{}
	mark := func(id *ast.Ident, fresh bool) {
		v, ok := w.e.info.ObjectOf(id).(*types.Var)
		if !ok || v.IsField() {
			return
		}
		if seen, ok := verdict[v]; ok && !seen {
			return
		}
		verdict[v] = fresh
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range node.Lhs {
				id, ok := unparen(lhs).(*ast.Ident)
				if !ok {
					continue
				}
				mark(id, len(node.Lhs) == len(node.Rhs) && w.fresh(node.Rhs[i]))
			}
		case *ast.ValueSpec:
			for i, id := range node.Names {
				switch {
				case len(node.Values) == len(node.Names):
					mark(id, w.fresh(node.Values[i]))
				case len(node.Values) == 0:
					v, _ := w.e.info.Defs[id].(*types.Var)
					_, isStruct := typeUnder(typeOfVar(v)).(*types.Struct)
					mark(id, isStruct)
				default:
					mark(id, false)
				}
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{node.Key, node.Value} {
				if id, ok := unparen(e).(*ast.Ident); ok {
					mark(id, false)
				}
			}
		case *ast.UnaryExpr:
			if id, ok := unparen(node.X).(*ast.Ident); ok && node.Op == token.AND {
				mark(id, false)
			}
		}
		return true
	})
	for v, fresh := range verdict {
		if fresh {
			w.built[v] = true
		}
	}
}

func typeOfVar(v *types.Var) types.Type {
	if v == nil {
		return nil
	}
	return v.Type()
}

// fresh: the expression makes a new value — a composite literal, its address or `new(T)`.
func (w *walker) fresh(expr ast.Expr) bool {
	switch e := unparen(expr).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.UnaryExpr:
		_, literal := unparen(e.X).(*ast.CompositeLit)
		return e.Op == token.AND && literal
	case *ast.CallExpr:
		return len(e.Args) == 1 && w.isBuiltin(e.Fun, "new")
	}
	return false
}

// byValue: every step of the path reads into the value itself — a field of a struct, not through a pointer, its own
// or one it embeds; an element of an array, not of a slice or a map.
func (w *walker) byValue(path []ast.Expr) bool {
	for _, step := range path {
		switch t := step.(type) {
		case *ast.SelectorExpr:
			inner := w.typeOf(t.X)
			if inner == nil {
				return false
			}
			if _, pointer := inner.Underlying().(*types.Pointer); pointer {
				return false
			}
			if field := w.e.info.Uses[t.Sel]; field != nil {
				if _, _, indirect := types.LookupFieldOrMethod(inner, false, field.Pkg(), field.Name()); indirect {
					return false
				}
			}
		case *ast.IndexExpr:
			inner := w.typeOf(t.X)
			if inner == nil {
				return false
			}
			if _, array := inner.Underlying().(*types.Array); !array {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// typeOf is the type of a variable, a field or an element of one, or nil.
func (w *walker) typeOf(expr ast.Expr) types.Type {
	switch t := unparen(expr).(type) {
	case *ast.Ident:
		if v, ok := w.e.info.Uses[t].(*types.Var); ok {
			return v.Type()
		}
	case *ast.SelectorExpr:
		if v, ok := w.e.info.Uses[t.Sel].(*types.Var); ok {
			return v.Type()
		}
	case *ast.IndexExpr:
		switch container := w.typeOf(t.X); u := typeUnder(container).(type) {
		case *types.Array:
			return u.Elem()
		case *types.Slice:
			return u.Elem()
		case *types.Map:
			return u.Elem()
		}
	}
	return nil
}

func typeUnder(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	return t.Underlying()
}
