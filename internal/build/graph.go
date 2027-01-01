package build

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/semantic"
	"github.com/veksa/shallowlint/internal/syntax"
	"github.com/veksa/shallowlint/internal/textorder"
)

// ordered is a map that remembers the order its keys came in.
type ordered[V any] struct {
	at   map[string]V
	keys []string
}

func newOrdered[V any]() ordered[V] { return ordered[V]{at: map[string]V{}} }

func (o *ordered[V]) set(key string, value V) {
	if _, ok := o.at[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.at[key] = value
}

// valuesOf are what the pointers point to, in the order of the keys.
func valuesOf[V any](o ordered[*V]) []V {
	list := make([]V, 0, len(o.keys))
	for _, key := range o.keys {
		list = append(list, *o.at[key])
	}
	return list
}

// declarations are the items the files declare, and the names code may call them by.
type declarations struct {
	// items are by key.
	items ordered[*declaration]
	// names are the ones a reference may name an item by: its own, and the ones a module exports it under
	// (`export {openDialog as open}`, `export default openDialog`), which code reads off the module's object.
	names map[string]bool
	// members are the names a read off `any` may be a member of, options those of the members functions take in objects.
	members, options map[string]bool
}

// declaration is an item as its file declares it.
type declaration struct {
	file string
	fact *syntax.ItemFact
}

func declKey(file string, position int) string { return file + ":" + strconv.Itoa(position) }

func declarationsOf(s *sources) *declarations {
	d := &declarations{
		items: newOrdered[*declaration](), names: map[string]bool{"default": true}, members: map[string]bool{}, options: map[string]bool{},
	}
	for _, file := range s.order {
		if s.files[file].generated {
			continue
		}
		facts := &s.files[file].facts
		for _, name := range facts.Renamed {
			d.names[name] = true
		}
		for i := range facts.Items {
			fact := &facts.Items[i]
			d.items.set(declKey(file, fact.Position), &declaration{file, fact})
			d.names[fact.Name] = true
			if fact.Parent >= 0 {
				d.members[fact.Name] = true
			}
			for _, option := range fact.Options {
				if option.Object {
					d.options[option.Name] = true
				}
			}
		}
	}
	return d
}

// graph is the model as the passes fill it in: what they find on two platforms is one reference, one import.
type graph struct {
	*sources
	*declarations
	references ordered[*model.Reference]
	imports    ordered[*model.ImportEdge]
	// leftOut are what the generated files use.
	leftOut ordered[*model.LeftOutUse]
	// implements are the members reached through another type, messages the message factories.
	implements, messages map[string]bool
	// meaning is the item the name at a place was first found to mean.
	meaning map[string]string
	// lost are the imports that lead nowhere on some platform, as `file: specifier`, led those that lead somewhere on one.
	lost, led map[string]bool
	untyped   map[string]bool
	shapes    map[string][]string
	// checked are the string literals the compiler looks up in a list of strings.
	checked map[model.TextAt]bool
}

func newGraph(s *sources, declared *declarations) *graph {
	return &graph{sources: s, declarations: declared, references: newOrdered[*model.Reference](), imports: newOrdered[*model.ImportEdge](),
		leftOut: newOrdered[*model.LeftOutUse](), implements: map[string]bool{}, messages: map[string]bool{}, meaning: map[string]string{}, lost: map[string]bool{}, led: map[string]bool{}, untyped: map[string]bool{}, shapes: map[string][]string{}, checked: map[model.TextAt]bool{}}
}

// take adds what a pass found in a file on a platform.
func (g *graph) take(file string, platform model.Platform, pass Pass) {
	note := func(keys []string, noted map[string]bool) {
		for _, key := range keys {
			noted[key] = true
		}
	}
	note(pass.Implemented, g.implements)
	note(pass.Messages, g.messages)
	for _, name := range pass.Untyped {
		// Only a name some member has may be the member read; the filter is here, not in the cached pass.
		if g.members[name] {
			g.untyped[file+": "+name] = true
		}
	}
	if !discover.IsTestFile(file) {
		note(pass.Taken.Fields, g.implements)
		for _, names := range pass.Taken.Shapes {
			g.shapes[strings.Join(names, " ")] = names
		}
	}
	entry := g.files[file]
	if entry.generated {
		g.leaveOut(file, pass)
		return
	}
	for _, target := range pass.Targets {
		g.refer(file, platform, target, slices.Contains(pass.Calls, target.Index))
	}
	for _, text := range pass.Checked {
		line, _ := syntax.Locate(entry.facts.LineStarts, text.Position)
		g.checked[model.TextAt{File: file, Line: line, Value: text.Value}] = true
	}
	erased := erasedImports(entry)
	for index, fact := range entry.facts.Imports {
		if index < len(pass.Imports) {
			g.link(file, platform, fact, pass.Imports[index], erased)
		}
	}
}

// leaveOut notes what a generated file uses of the model's code. A test keeps nothing in use, whoever wrote it.
func (g *graph) leaveOut(file string, pass Pass) {
	if discover.IsTestFile(file) {
		return
	}
	for _, target := range pass.Targets {
		if g.items.at[target.Key] != nil {
			g.leftOut.set(target.Key, &model.LeftOutUse{Target: target.Key})
		}
	}
	for _, target := range pass.Imports {
		if module, ok := g.moduleAt(target); ok && g.modules[module] != nil {
			g.leftOut.set("module "+module, &model.LeftOutUse{Import: module})
		}
	}
}

// refer adds a reference to an item. called: a method that is no built-in's is called on it.
func (g *graph) refer(file string, platform model.Platform, target Target, called bool) {
	entry := g.files[file]
	if target.Index >= len(entry.facts.References) || g.items.at[target.Key] == nil {
		return
	}
	fact := entry.facts.References[target.Index]
	at := declKey(file, fact.Position)
	if at == target.Key {
		return
	}
	if _, ok := g.meaning[at]; !ok {
		g.meaning[at] = target.Key
	}
	// queue.add(job) on a class of the repository or a package is a call to its interface, not a mutation of queue.
	access := fact.Access
	if called {
		access = syntax.AccessRead
	}
	id := at + ">" + target.Key
	if known := g.references.at[id]; known != nil {
		if access == syntax.AccessRead {
			known.Access = access
		}
		known.Platforms = with(known.Platforms, platform)
		return
	}
	line, column := syntax.Locate(entry.facts.LineStarts, fact.Position)
	var from *string
	if fact.From >= 0 {
		key := declKey(file, fact.From)
		from = &key
	}
	g.references.set(id, &model.Reference{
		Target: target.Key, From: from, Module: entry.module, File: file, Line: line, Column: column,
		Access: access, InFunction: fact.InFunction, InDecorator: fact.InDecorator, OnLocal: fact.OnLocal, JSX: fact.JSX,
		HandedOver: fact.HandedOver, Argument: fact.Argument, Member: fact.Member, Passed: fact.Passed, Valued: fact.Valued,
		Draft: fact.Draft, Default: fact.Default, Arguments: fact.Arguments, Given: given(fact.Given), Platforms: []model.Platform{platform},
	})
}

func given(facts []syntax.GivenFact) []model.Given {
	var all []model.Given
	for _, fact := range facts {
		all = append(all, model.Given(fact))
	}
	return all
}

func with(platforms []model.Platform, platform model.Platform) []model.Platform {
	if slices.Contains(platforms, platform) {
		return platforms
	}
	return append(platforms, platform)
}

// link adds the edge an import makes. erased tells the imports that are gone at run time.
func (g *graph) link(file string, platform model.Platform, fact syntax.ImportFact, target semantic.ModuleTarget, erased func(syntax.ImportFact) bool) {
	where := file + ": " + fact.Specifier
	if target.Kind == "unresolved" {
		g.lost[where] = true
		return
	}
	g.led[where] = true
	from := g.files[file].module
	to, ok := g.moduleAt(target)
	if !ok || to == from {
		return
	}
	kind := fact.Kind
	if kind == syntax.ImportValue && erased(fact) {
		kind = syntax.ImportType
	}
	id := file + ":" + strconv.Itoa(fact.Position) + ">" + to
	known := g.imports.at[id]
	if known == nil {
		line, _ := syntax.Locate(g.files[file].facts.LineStarts, fact.Position)
		edge := &model.ImportEdge{
			From: from, To: to, Kind: kind, Reexport: fact.Reexport, Specifier: fact.Specifier,
			File: file, Line: line, Platforms: []model.Platform{platform}, Own: target.Own,
		}
		if fact.Reexport {
			edge.Reexports = reexported(nil, fact)
		}
		g.imports.set(id, edge)
		return
	}
	// `import {a} from './a'; export {a}` is one edge that re-exports what it imports.
	if fact.Reexport {
		// An edge that hands on all of its module's exports stays so.
		if !known.Reexport || known.Reexports != nil {
			known.Reexports = reexported(known.Reexports, fact)
		}
		known.Reexport = true
		if kind == syntax.ImportValue {
			known.Kind = kind
		}
	}
	known.Platforms = with(known.Platforms, platform)
}

// moduleAt is the module an import leads to; false when it leads to none: to an asset, a declaration file, generated code.
func (g *graph) moduleAt(target semantic.ModuleTarget) (string, bool) {
	switch target.Kind {
	case "file":
		if entry := g.files[target.File]; entry != nil {
			return entry.module, !entry.generated
		}
		return ModuleOf(target.File), g.generated[target.File] == ""
	case "package":
		return "package:" + target.Name, true
	}
	return "", false
}

// erasedImports tells which value imports of a file are gone at run time, as their names are only used as types: such an
// import is a type edge. Decorator metadata keeps the types of a decorated class's members at runtime, so a file with
// decorators erases nothing.
func erasedImports(entry *fileEntry) func(syntax.ImportFact) bool {
	keepsTypes := entry.project.Options().EmitDecoratorMetadata.IsTrue() &&
		slices.ContainsFunc(entry.facts.References, func(reference syntax.ReferenceFact) bool { return reference.InDecorator })
	values := map[string]bool{}
	for _, reference := range entry.facts.References {
		if reference.Access != syntax.AccessType {
			values[reference.Name] = true
		}
	}
	for _, name := range entry.facts.LocalExports {
		values[name] = true
	}
	return func(fact syntax.ImportFact) bool {
		return !keepsTypes && !fact.Reexport && len(fact.Names) > 0 &&
			!slices.ContainsFunc(fact.Names, func(name string) bool { return values[name] })
	}
}

// reexported adds the names a re-export fact hands on to an edge's: all of them is no names.
func reexported(names []string, fact syntax.ImportFact) []string {
	if fact.ReexportsAll || len(fact.Reexports) == 0 {
		return nil
	}
	for _, name := range fact.Reexports {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// model is what the passes made, in order.
func (g *graph) model(version string) *model.Model {
	m := &model.Model{
		Version: version, Backend: semantic.Name, Root: g.workspace.Root, Projects: g.projects(), Modules: g.moduleList(),
		Items: g.itemList(), References: valuesOf(g.references), Imports: valuesOf(g.imports), Generated: g.generatedList(), LeftOutUses: valuesOf(g.leftOut),
		UnresolvedImports: []string{}, UnresolvedNames: slices.SortedFunc(maps.Keys(g.untyped), textorder.CodeUnits),
		QuotedNames: g.quoted(), Diagnostics: g.diagnostics, Unparsed: g.unparsed,
	}
	if m.Diagnostics == nil {
		m.Diagnostics = []string{}
	}
	for _, where := range slices.SortedFunc(maps.Keys(g.lost), textorder.CodeUnits) {
		if !g.led[where] {
			m.UnresolvedImports = append(m.UnresolvedImports, where)
		}
	}
	for _, names := range slices.SortedFunc(maps.Keys(g.shapes), textorder.CodeUnits) {
		m.Shapes = append(m.Shapes, g.shapes[names])
	}
	m.Checked = slices.SortedFunc(maps.Keys(g.checked), func(a, b model.TextAt) int {
		return cmp.Or(textorder.CodeUnits(a.File, b.File), a.Line-b.Line, textorder.CodeUnits(a.Value, b.Value))
	})
	return m
}

func (g *graph) itemList() []model.Item {
	list := make([]model.Item, 0, len(g.items.keys))
	for _, key := range g.items.keys {
		file, fact := g.items.at[key].file, g.items.at[key].fact
		entry := g.files[file]
		line, column := syntax.Locate(entry.facts.LineStarts, fact.Position)
		item := model.Item{
			Key: key, Name: fact.Name, Kind: fact.Kind, Module: entry.module, File: file, Line: line, Column: column,
			Exported: fact.Exported, Visibility: fact.Visibility, Static: fact.Static, Readonly: fact.Readonly, Decorators: fact.Decorators,
			ConstructorLogic: fact.ConstructorLogic, Constant: fact.Constant, Extends: fact.Extends, Abstract: fact.Abstract,
			Supertypes: fact.Supertypes, Implements: g.implements[key], Message: g.messages[key],
		}
		if fact.Parent >= 0 {
			parent := declKey(file, fact.Parent)
			item.Parent = &parent
		}
		if fact.Forward >= 0 {
			if target, ok := g.meaning[declKey(file, fact.Forward)]; ok && target != key {
				item.ForwardsTo = &target
			}
		}
		if item.Decorators == nil {
			item.Decorators = []string{}
		}
		if fact.Beside > 0 {
			item.Beside = declKey(file, fact.Beside)
		}
		for _, option := range fact.Options {
			offered := model.Option{Name: option.Name, Index: option.Index, Object: option.Object}
			if option.Type > 0 {
				offered.Type = declKey(file, option.Type)
			}
			item.Options = append(item.Options, offered)
		}
		list = append(list, item)
	}
	return list
}

func (g *graph) projects() []model.ProjectSummary {
	list := make([]model.ProjectSummary, 0, len(g.workspace.Projects))
	for _, project := range g.workspace.Projects {
		summary := model.ProjectSummary{Config: project.Config, Dir: project.Dir, Presets: project.Presets,
			Platforms: make([]model.Platform, len(project.Platforms))}
		for _, file := range project.Files {
			if !g.files[file].generated {
				summary.Files++
			}
		}
		if project.Package != nil {
			summary.Package = project.Package.Name
		}
		if summary.Presets == nil {
			summary.Presets = []string{}
		}
		for i, platform := range project.Platforms {
			summary.Platforms[i] = model.Platform(platform)
		}
		list = append(list, summary)
	}
	return list
}

func (g *graph) moduleList() []model.Module {
	list := make([]model.Module, 0, len(g.modules))
	for id, draft := range g.modules {
		slices.SortFunc(draft.files, textorder.CodeUnits)
		list = append(list, model.Module{ID: id, Parent: draft.parent, Files: draft.files, Project: draft.project})
	}
	slices.SortFunc(list, func(a, b model.Module) int { return byName(a.ID, b.ID) })
	return list
}

func (g *graph) generatedList() model.Ordered {
	list := make(model.Ordered, 0, len(g.generated))
	for file, reason := range g.generated {
		list = append(list, model.Pair{Key: file, Value: reason})
	}
	slices.SortFunc(list, func(a, b model.Pair) int { return byName(a.Key, b.Key) })
	return list
}

// byName orders names as people read them; the ones that are equal to a reader, by their code.
func byName(a, b string) int {
	if c := textorder.Compare(a, b); c != 0 {
		return c
	}
	return textorder.CodeUnits(a, b)
}

// quoted are the names of members written as strings. A test names a member in what it says, not to read it.
func (g *graph) quoted() []string {
	names := map[string]bool{}
	for file, entry := range g.files {
		if entry.generated || discover.IsTestFile(file) {
			continue
		}
		for _, name := range entry.facts.Quoted {
			if g.members[name] || g.options[name] {
				names[name] = true
			}
		}
	}
	return slices.SortedFunc(maps.Keys(names), textorder.CodeUnits)
}
