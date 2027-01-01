package rules

import (
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
)

// dataDecorators are validator, ORM and schema decorators: a class carrying them describes stored or transferred data.
var dataDecorators = map[string]bool{
	"Entity": true, "ViewEntity": true, "Column": true, "PrimaryColumn": true, "PrimaryGeneratedColumn": true,
	"ObjectType": true, "InputType": true, "ArgsType": true, "InterfaceType": true, "Field": true, "Schema": true,
	"Prop": true, "ApiProperty": true, "ApiPropertyOptional": true, "Expose": true, "Exclude": true, "Type": true,
	"IsString": true, "IsNumber": true, "IsInt": true, "IsBoolean": true, "IsOptional": true, "IsEnum": true,
	"IsArray": true, "ValidateNested": true, "Table": true, "Model": true,
}

// isTestFile: tests, mocks and stories use a module's internals on purpose, so they are not callers for the rules.
func isTestFile(file string) bool { return discover.IsTestFile(file) }

// facts are indexes over the model that several rules share: items by key and by parent, the top-level item a member
// belongs to, the module tree, and the references that count — those from real code, not tests.
type facts struct {
	items map[string]*model.Item
	// itemOrder is the keys of items in the order a JavaScript Map built from the model enumerates them.
	itemOrder []string
	// all is every item, in model order, duplicates included.
	all      []*model.Item
	children map[string][]*model.Item
	// references are those from code that is not a test, mock, story or a TypeScript helper only tests use.
	references []*model.Reference
	// into holds the references into each item, from code that is not a test.
	into map[string][]*model.Reference
	// parents is the parent module of each module; nil at a project root.
	parents map[string]*string
	tops    map[string]*model.Item
	tests   map[string]bool
	// imports are the import edges, for the facts drawn from them on demand.
	imports []model.ImportEdge
	// started are the files something starts or loads by itself (model.Entries): never a test helper.
	started map[string]bool
	files   map[string][]string
	helpers map[string]bool
	// frameworkUsers are the modules that import a test framework from code that is not a test.
	frameworkUsers map[string]bool
	shapes         map[string]bool
	// classes are the top-level classes by name, indexed when a superclass is first looked up.
	classes map[string][]*model.Item
	// languages is the language of each module's project: "kotlin", "swift", "rust", "csharp", "go", "python"; "" for
	// TypeScript.
	languages map[string]string
	// unparsed are the names written in files that do not parse, by language and name.
	unparsed map[string]bool
	// unresolved are the names the frontends could not follow (model.UnresolvedNames), by language and name.
	unresolved map[string]bool
}

// buildFacts indexes a model. entry tells the files an entry glob of the config names as files: never tests, whatever
// their names. A glob of a folder (`src/**`) keeps the tests in it tests.
func buildFacts(m *model.Model, entry func(file string) bool) *facts {
	f := &facts{
		items:     make(map[string]*model.Item, len(m.Items)),
		children:  map[string][]*model.Item{},
		into:      map[string][]*model.Reference{},
		parents:   make(map[string]*string, len(m.Modules)),
		tops:      map[string]*model.Item{},
		tests:     map[string]bool{},
		shapes:    map[string]bool{},
		languages: map[string]string{},
		unparsed:  map[string]bool{},
	}
	f.all = m.ItemList()
	f.imports = m.Imports
	f.started = map[string]bool{}
	if m.Entries != nil {
		for _, file := range slices.Concat(m.Entries.Files, m.Entries.Surface, m.Entries.Loaded) {
			f.started[file] = true
		}
		for _, object := range m.Entries.Objects {
			file, _, _ := strings.Cut(object, "#")
			f.started[file] = true
		}
	}
	// A file whose top-level code calls its own `main`, `run` or `start` is a program too, run by a path
	// (`tsx server.ts`) even when tests import it for its parts.
	mains := map[string]string{}
	for _, item := range f.all {
		if (item.Name == "main" || item.Name == "run" || item.Name == "start") && item.Parent == nil {
			mains[item.Key] = item.Module
		}
	}
	for _, reference := range m.ReferenceList() {
		if module, ok := mains[reference.Target]; ok && reference.From == nil && module == reference.Module {
			f.started[reference.File] = true
		}
	}
	f.files = make(map[string][]string, len(m.Modules))
	for _, item := range f.all {
		if _, ok := f.items[item.Key]; !ok {
			f.itemOrder = append(f.itemOrder, item.Key)
		}
		f.items[item.Key] = item
	}
	for _, item := range f.all {
		if item.Parent == nil {
			continue
		}
		f.children[*item.Parent] = append(f.children[*item.Parent], item)
	}
	projects := map[string]string{}
	for _, project := range m.Projects {
		projects[project.Config] = project.Language
	}
	for i := range m.Modules {
		f.parents[m.Modules[i].ID] = m.Modules[i].Parent
		f.files[m.Modules[i].ID] = m.Modules[i].Files
		if language := projects[m.Modules[i].Project]; language != "" {
			f.languages[m.Modules[i].ID] = language
		}
		if f.languages[m.Modules[i].ID] == "rust" {
			// The Rust frontend leaves out tests itself — the crate's tests/, benches and examples, and cfg(test)
			// code — so a module that is only named tests, `src/tests/`, is the crate's own code.
			for _, file := range m.Modules[i].Files {
				f.tests[file] = false
			}
		}
	}
	// Other languages' tests are named by the frontends, by their language's rules.
	for _, file := range m.Tests {
		f.tests[file] = true
	}
	// A file the config lists as an entry is started by something, not by a test runner: an eval suite a script's
	// runner loads, a fixture server. Its uses count as the code's own.
	for i := range m.Modules {
		for _, file := range m.Modules[i].Files {
			if entry(file) {
				f.tests[file] = false
			}
		}
	}
	// An eval suite a program loads by a name pattern (model.Entries.Loaded) is the program's, as one it imports is.
	if m.Entries != nil {
		for _, file := range m.Entries.Loaded {
			if evalSuite.MatchString(file) {
				f.tests[file] = false
			}
		}
	}
	f.claimEvalSuites()
	f.unresolved = f.unresolvedNames(m.UnresolvedNames)
	for _, file := range m.Unparsed {
		// A test keeps no code alive, whether it parses or not.
		if f.isTest(file.File) {
			continue
		}
		for _, name := range file.Names {
			f.unparsed[file.Language+"\x00"+name] = true
		}
	}
	for _, reference := range m.ReferenceList() {
		// A TypeScript helper only tests import is test code too. Other languages reach their package's code with no
		// import (Kotlin, Swift), so an import graph cannot tell their helpers.
		helper := f.languages[reference.Module] == "" && f.isTestHelper(reference.Module)
		if reference.Test || f.isTest(reference.File) || helper {
			continue
		}
		f.references = append(f.references, reference)
		f.into[reference.Target] = append(f.into[reference.Target], reference)
	}
	return f
}

// evalSuite is an eval suite's name: run by an eval runner, which may be a test runner or the code's own program.
var evalSuite = regexp.MustCompile(`\.eval\.[cm]?[jt]sx?$`)

// claimEvalSuites: an eval suite (`*.eval.ts`) that code other than tests imports is that code's: a runner a script
// starts loads its suites, and what they use is alive. One that only tests import, or none, is run by an eval runner
// the way tests are.
func (f *facts) claimEvalSuites() {
	for changed := true; changed; {
		changed = false
		for i := range f.imports {
			edge := &f.imports[i]
			if edge.From == edge.To || f.isTest(edge.File) {
				continue
			}
			for _, file := range f.files[edge.To] {
				if evalSuite.MatchString(file) && f.isTest(file) {
					f.tests[file] = false
					changed = true
				}
			}
		}
	}
}

// topOf is the top-level item an item belongs to: itself for a top-level one.
func (f *facts) topOf(key string) *model.Item {
	if item, ok := f.tops[key]; ok {
		return item
	}
	item := f.items[key]
	for guard := 0; item != nil && item.Parent != nil && guard < 64; guard++ {
		item = f.items[*item.Parent]
	}
	f.tops[key] = item
	return item
}

// ownerOf is the type an item belongs to: the nearest class, interface, type or enum from the item up — the item
// itself when it is one — or the top-level item when there is none. A nested class is its own owner, as in Kotlin.
func (f *facts) ownerOf(key string) *model.Item {
	item := f.items[key]
	for guard := 0; item != nil && guard < 64; guard++ {
		switch item.Kind {
		case "class", "interface", "type", "enum":
			return item
		}
		if item.Parent == nil {
			break
		}
		item = f.items[*item.Parent]
	}
	return f.topOf(key)
}

// isDataLike: a type the rules read as data rather than a module's behaviour — an interface or type, an enum, a
// type its language declares data (DataShape), or an abstract contract.
func (f *facts) isDataLike(item *model.Item) bool {
	switch item.Kind {
	case "interface", "type", "enum":
		return true
	}
	return item.DataShape || f.isAbstractContract(item)
}

// isErrorType: a class that extends `…Error` or `…Exception`, itself or through classes of the repository
// (`class Refused extends Unavailable`, `class Unavailable extends Error`), or a type its frontend marks an error (a
// Go type that implements `error`).
func (f *facts) isErrorType(item *model.Item) bool {
	seen := map[string]bool{}
	for current := item; current != nil && !seen[current.Key]; current = f.superclassOf(current) {
		seen[current.Key] = true
		if slices.Contains(current.Decorators, "error") {
			return true
		}
		if current.Extends != nil &&
			(strings.HasSuffix(*current.Extends, "Error") || strings.HasSuffix(*current.Extends, "Exception")) {
			return true
		}
	}
	return false
}

// isErrorData: an error class that only says what happened — no methods, no private state, no logic in its
// constructor. One with behaviour is a class like any other.
func (f *facts) isErrorData(item *model.Item) bool {
	return item.Kind == "class" && f.isErrorType(item) && f.isDataShape(item)
}

// superclassOf is the repository's class an item names in `extends`: one of its own module, else the only class of
// that name in its language. nil when there is none, or when several share the name.
func (f *facts) superclassOf(item *model.Item) *model.Item {
	if item.Extends == nil {
		return nil
	}
	if f.classes == nil {
		f.classes = map[string][]*model.Item{}
		for _, candidate := range f.all {
			if candidate.Kind == "class" && candidate.Parent == nil {
				f.classes[candidate.Name] = append(f.classes[candidate.Name], candidate)
			}
		}
	}
	var found *model.Item
	for _, candidate := range f.classes[*item.Extends] {
		if candidate.Module == item.Module {
			return candidate
		}
		if f.languageOf(candidate.Module) != f.languageOf(item.Module) {
			continue
		}
		if found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// within: `inner` is `outer` or below it in the module tree.
func (f *facts) within(inner, outer string) bool {
	current, ok := inner, true
	for guard := 0; ok && guard < 256; guard++ {
		if current == outer {
			return true
		}
		parent, known := f.parents[current]
		if !known || parent == nil {
			return false
		}
		current = *parent
	}
	return false
}

// parentOf is the parent module, and false at a project root or for an unknown module.
func (f *facts) parentOf(module string) (string, bool) {
	parent, ok := f.parents[module]
	if !ok || parent == nil {
		return "", false
	}
	return *parent, true
}

// languageOf is the language of a module's project: "kotlin", "swift", "rust", "csharp", "go", "python"; "" for
// TypeScript.
func (f *facts) languageOf(module string) string { return f.languages[module] }

// unresolvedNames takes `file: name` apart into the file's language and the name.
func (f *facts) unresolvedNames(all []string) map[string]bool {
	languageOfFile := map[string]string{}
	for module, files := range f.files {
		for _, file := range files {
			languageOfFile[file] = f.languageOf(module)
		}
	}
	names := map[string]bool{}
	for _, where := range all {
		if file, name, ok := strings.Cut(where, ": "); ok {
			names[languageOfFile[file]+"\x00"+name] = true
		}
	}
	return names
}

// isUnresolved: a name that code of this language uses, and that no frontend could follow — a Kotlin call on a library's
// value off the classpath, a TypeScript read off `any` — may be this one, in any project of the language: projects of one
// repository call each other. Code of another language says nothing: it has words of its own for a count or a name.
func (f *facts) isUnresolved(language, name string) bool { return f.unresolved[language+"\x00"+name] }

// inUnparsed: a file of the item's language that does not parse has its name in it. What such a file uses is not known, so
// the item may be in use.
func (f *facts) inUnparsed(item *model.Item) bool {
	return f.namedInUnparsed(f.languageOf(item.Module), item.Name)
}

func (f *facts) namedInUnparsed(language, name string) bool {
	return len(f.unparsed) > 0 && f.unparsed[language+"\x00"+name]
}

func (f *facts) isTest(file string) bool {
	value, ok := f.tests[file]
	if !ok {
		value = isTestFile(file)
		f.tests[file] = value
	}
	return value
}

// isTestHelper: a module only tests import — a fixture builder, a fake, a test server — that looks like test code
// (looksLikeTestCode). It may be imported by another helper too (a fixture built from another fixture): a module tests reach
// whose every importer is a test or a helper. A module nothing imports is not one, and neither is a test itself.
func (f *facts) isTestHelper(module string) bool {
	if f.helpers == nil {
		importers := map[string][]*model.ImportEdge{}
		uses := map[string][]string{}
		var pending []string
		reached := map[string]bool{}
		for i := range f.imports {
			edge := &f.imports[i]
			if edge.From == edge.To {
				continue
			}
			importers[edge.To] = append(importers[edge.To], edge)
			uses[edge.From] = append(uses[edge.From], edge.To)
			if f.isTest(edge.File) && !reached[edge.To] {
				reached[edge.To] = true
				pending = append(pending, edge.To)
			}
		}
		for len(pending) > 0 {
			module := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			for _, to := range uses[module] {
				if !reached[to] {
					reached[to] = true
					pending = append(pending, to)
				}
			}
		}
		// Drop every reached module that is started or that some code imports, until none is left: what stays only tests
		// and helpers use.
		for module := range reached {
			if slices.ContainsFunc(f.files[module], func(file string) bool { return f.started[file] }) {
				delete(reached, module)
			}
		}
		f.helpers = reached
		for changed := true; changed; {
			changed = false
			for module := range f.helpers {
				for _, edge := range importers[module] {
					if !f.isTest(edge.File) && !f.helpers[edge.From] {
						delete(f.helpers, module)
						changed = true
						break
					}
				}
			}
		}
	}
	return f.helpers[module] && !f.moduleIsTest(module) && f.looksLikeTestCode(module)
}

// helperPath names test support by its folder or file: fixtures/, __mocks__/, testing/, testutil/, __evals/,
// conftest.py, test-utils.ts, testing.go, turn-test-harness.ts, test-versions.ts, testPosts.ts, fakeClock.ts,
// store_mock.py, worker.fixture.ts, fixtures.ts, orderFixtures.ts, and gifts.contract.ts — the interface tests are written
// against.
var helperPath = regexp.MustCompile(`(?i)(?:^|/)_*(?:tests?|testing|fixtures?|mocks|fakes|stubs|evals?|e2e|testutils?|` +
	`testhelpers?|testkit|testdata|test-?support)_*/|(?:^|/)conftest\.py$|` +
	`(?:^|/)[^/]*(?:testing|test-?utils?|test-?helpers?|test-?kit|test-?support|test-?harness)[^/]*$|` +
	`(?:^|/)(?:test[-_]|(?-i:test[A-Z]))[^/]*$|` +
	`(?:^|/)(?:fake|mock|stub)[^/]*$|(?:^|/)[^/]*[-_.](?:fake|mock|stub|fixture)s?(?:\.[^/]*)?$|` +
	`(?:^|/)(?:fixtures?|[^/]*(?-i:[a-z0-9]Fixtures?))(?:\.[^/]*)?$|` +
	`(?:^|/)[^/]*\.contract\.[^/]*$`)

// testFrameworks are packages only test code imports: a module importing one is test support whatever its name.
var testFrameworks = map[string]bool{
	"jest": true, "@jest/globals": true, "vitest": true, "mocha": true, "chai": true, "sinon": true, "supertest": true,
	"node:test": true, "msw": true, "nock": true, "@testing-library": true, "@nestjs/testing": true,
	"@playwright/test": true, "testing": true, "net/http/httptest": true, "github.com/stretchr/testify": true,
	"pytest": true, "unittest": true, "hypothesis": true,
}

// looksLikeTestCode: a module only tests import is a helper when it says so — by its path or name, or by importing a
// test framework itself. A product file only its own test imports is product code nothing uses: dead, not a helper.
func (f *facts) looksLikeTestCode(module string) bool {
	if slices.ContainsFunc(f.files[module], helperPath.MatchString) {
		return true
	}
	if f.frameworkUsers == nil {
		f.frameworkUsers = map[string]bool{}
		for _, edge := range f.imports {
			name, ok := strings.CutPrefix(edge.To, "package:")
			if !ok || f.isTest(edge.File) {
				continue
			}
			if isTestFramework(name) || isTestFramework(edge.Specifier) {
				f.frameworkUsers[edge.From] = true
			}
		}
	}
	return f.frameworkUsers[module]
}

// isTestFramework: the package or a path in it is a test framework, or a package's own `testing` entry
// (`@scope/kit/testing`).
func isTestFramework(name string) bool {
	for name != "" && name != "." {
		if testFrameworks[name] {
			return true
		}
		if strings.HasSuffix(name, "/testing") {
			return true
		}
		cut := strings.LastIndexByte(name, '/')
		if cut < 0 {
			return false
		}
		name = name[:cut]
	}
	return false
}

// moduleIsTest: every file of the module is a test.
func (f *facts) moduleIsTest(module string) bool {
	files := f.files[module]
	if len(files) == 0 {
		return false
	}
	for _, file := range files {
		if !f.isTest(file) {
			return false
		}
	}
	return true
}

// isDataShape: a class or a type that only describes data, with no behaviour to protect.
func (f *facts) isDataShape(item *model.Item) bool {
	if value, ok := f.shapes[item.Key]; ok {
		return value
	}
	members := f.children[item.Key]
	var value bool
	switch item.Kind {
	case "enum":
		value = true
	case "interface", "type":
		value = true
		for _, member := range members {
			if member.Kind == "method" {
				value = false
				break
			}
		}
	case "class":
		decorated := item.DataShape || hasDataDecorator(item)
		behaviour := false
		for _, member := range members {
			if hasDataDecorator(member) {
				decorated = true
			}
			if member.Kind == "method" || member.Kind == "accessor" || member.Visibility == "private" || member.Visibility == "#private" {
				behaviour = true
			}
		}
		value = decorated || (!behaviour && !item.ConstructorLogic)
	}
	f.shapes[item.Key] = value
	return value
}

// isAbstractContract: an abstract class whose members are all abstract — the NestJS idiom for an interface that can
// serve as an injection token. It describes a contract like an interface does, and holds no state or behaviour.
func (f *facts) isAbstractContract(item *model.Item) bool {
	if item.Kind != "class" || !item.Abstract || item.ConstructorLogic {
		return false
	}
	for _, member := range f.children[item.Key] {
		if !member.Abstract || member.Visibility == "private" || member.Visibility == "#private" {
			return false
		}
	}
	return true
}

func hasDataDecorator(item *model.Item) bool {
	for _, name := range item.Decorators {
		if dataDecorators[name] {
			return true
		}
	}
	return false
}
