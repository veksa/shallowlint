package rules

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// deadMember is `dead-member`: a method of a live class that no code but tests calls. Only the languages whose
// references are resolved by the compiler's types are read — TypeScript, Kotlin and Go: in Swift, Rust and Python a
// call on a value is matched by name, and a member the frontend cannot place would read as dead. A member is not a
// candidate when something other than a direct call may reach it: it overrides or implements a supertype's member
// (in TypeScript also a type its class's values are handed to), it is abstract, it is a public Kotlin property a JSON
// mapper may read, it carries an annotation or a decorator, a language or framework calls it by its name (Kotlin
// operators, `toString`, Nest lifecycle hooks), a name the frontend could not resolve may be it, or it is public in a
// library. One finding per class, listing its dead members.
func deadMember(c *context) []Finding {
	d := c.live()
	f := d.f
	// twins is what the platform variants of a member share, "" for a top-level item.
	twins := func(key string) string {
		member, top := f.items[key], f.topOf(key)
		if member == nil || member.Parent == nil || top == nil {
			return ""
		}
		return d.variantGroup(top) + "." + qualifiedName(member, f.items)
	}
	// Platform variants (`player.ts` and `player.native.ts`, a source set): a member a variant's twin class uses is used.
	used := map[string]bool{}
	for key, references := range f.into {
		if len(references) > 0 {
			used[twins(key)] = true
		}
	}
	// A name the frontend could not resolve — a Kotlin call on a library's value off the classpath, a TypeScript read
	// off `any` — may be a member of that name in any project of the language: projects of one repository call each
	// other.
	languageOfFile := map[string]string{}
	for module, files := range d.moduleFiles {
		for _, file := range files {
			languageOfFile[file] = f.languageOf(module)
		}
	}
	unresolved := map[string]bool{}
	for _, where := range c.model.UnresolvedNames {
		if file, name, ok := strings.Cut(where, ": "); ok {
			unresolved[languageOfFile[file]+"\x00"+name] = true
		}
	}
	leftOut := map[string]bool{}
	for _, use := range c.model.LeftOutUses {
		if top := f.topOf(use.From); top != nil && d.alive[top.Key] || top == nil && (use.Module == "" || d.loaded[use.Module]) {
			leftOut[use.Target] = true
		}
	}
	tested := map[string][]string{}
	for _, reference := range c.model.ReferenceList() {
		if !f.isTest(reference.File) && !reference.Test && !f.isTestHelper(reference.Module) {
			continue
		}
		if name := shortFile(reference.File); !slices.Contains(tested[reference.Target], name) {
			tested[reference.Target] = append(tested[reference.Target], name)
		}
	}
	testedTwins := map[string][]string{}
	for _, key := range slices.Sorted(maps.Keys(tested)) {
		if shared := twins(key); shared != "" {
			testedTwins[shared] = append(testedTwins[shared], key)
		}
	}
	// testsOf are the tests that call a member, or a variant of it in another file: another one of its name in its own
	// file is an overload.
	testsOf := func(member *model.Item) []string {
		users := slices.Clone(tested[member.Key])
		for _, key := range testedTwins[twins(member.Key)] {
			if f.items[key].File == member.File {
				continue
			}
			for _, name := range tested[key] {
				if !slices.Contains(users, name) {
					users = append(users, name)
				}
			}
		}
		return users
	}
	type deadClass struct {
		class   *model.Item
		members []*model.Item
	}
	var classes []*deadClass
	byClass := map[string]*deadClass{}
	for _, key := range f.itemOrder {
		member := f.items[key]
		if !d.deadMemberCandidate(member) || len(f.into[key]) > 0 || leftOut[key] {
			continue
		}
		if used[twins(key)] || unresolved[f.languageOf(member.Module)+"\x00"+member.Name] || f.inUnparsed(member) {
			continue
		}
		class := f.items[*member.Parent]
		entry := byClass[class.Key]
		if entry == nil {
			entry = &deadClass{class: class}
			byClass[class.Key] = entry
			classes = append(classes, entry)
		}
		entry.members = append(entry.members, member)
	}
	var findings []Finding
	for _, entry := range classes {
		var names, testOnly []string
		var notes []Note
		for _, member := range entry.members {
			names = append(names, member.Name)
			if users := testsOf(member); len(users) > 0 {
				testOnly = append(testOnly, member.Name)
				notes = append(notes, note(fmt.Sprintf("%s is used only by tests: %s", member.Name, listed(users, 4))))
			}
		}
		// A nested class is named by its path, so two `Inner`s of one file tell apart.
		class, first := *entry.class, entry.members[0]
		class.Name = qualifiedName(entry.class, f.items)
		message := fmt.Sprintf("%s.%s is never called", class.Name, first.Name)
		if len(names) > 1 {
			message = fmt.Sprintf("%d members of %s are never called: %s", len(names), class.Name, listed(names, 6))
		}
		switch {
		case len(testOnly) == len(names) && len(names) == 1:
			message = fmt.Sprintf("%s.%s is called only by tests", class.Name, first.Name)
		case len(testOnly) == len(names):
			message = fmt.Sprintf("%d members of %s are called only by tests: %s", len(names), class.Name, listed(names, 6))
		}
		if len(testOnly) > 0 {
			notes = append(notes, help("a test does not keep code alive: test the public path that should call it, or "+
				"delete it with its tests"))
		} else if len(names) > 1 {
			notes = append(notes, help("delete them"))
		} else {
			notes = append(notes, help("delete it"))
		}
		notes = append(notes, help("if a framework calls a member by its name, mark it with the framework's annotation "+
			"or implement the interface it calls"))
		findings = append(findings, Finding{
			Rule:     DeadMember,
			Key:      fmt.Sprintf("dead-member:%s#%s", class.File, class.Name),
			Severity: "warning",
			Message:  message,
			File:     first.File,
			Line:     first.Line,
			Column:   first.Column,
			Notes:    notes,
			Metric:   len(names),
		})
	}
	return findings
}

// memberLanguages are the languages whose calls on a value the frontend resolves by the value's type.
var memberLanguages = map[string]bool{"": true, "kotlin": true, "go": true, "csharp": true}

// calledByName are members a language or a framework calls by their name alone.
var calledByName = map[string]bool{
	// Kotlin operators and conventions.
	"invoke": true, "get": true, "set": true, "getValue": true, "setValue": true, "provideDelegate": true,
	"iterator": true, "next": true, "hasNext": true, "contains": true, "compareTo": true, "plus": true, "minus": true,
	"times": true, "div": true, "rem": true, "unaryMinus": true, "unaryPlus": true, "not": true, "inc": true,
	"dec": true, "rangeTo": true, "rangeUntil": true, "plusAssign": true, "minusAssign": true, "equals": true,
	"hashCode": true, "toString": true, "close": true,
	// JavaScript: conversions, iteration, thenables, JSON.
	"toJSON": true, "valueOf": true, "then": true, "inspect": true,
	// React calls a class component's static hooks by name.
	"getDerivedStateFromError": true, "getDerivedStateFromProps": true,
	// Nest calls its lifecycle hooks by name, declared or not.
	"onModuleInit": true, "onModuleDestroy": true, "onApplicationBootstrap": true, "onApplicationShutdown": true,
	"beforeApplicationShutdown": true,
	// Go: fmt and error formatting.
	"String": true, "Error": true, "GoString": true, "Format": true, "Unwrap": true, "Is": true, "As": true,
}

// csharpCalledByName are the C# members the compiler or the runtime bind by name: foreach, await, deconstruction,
// collection initializers, using, fixed, and the object members.
var csharpCalledByName = map[string]bool{
	"GetEnumerator": true, "MoveNext": true, "Current": true, "GetAwaiter": true, "GetResult": true, "IsCompleted": true,
	"OnCompleted": true, "UnsafeOnCompleted": true, "Deconstruct": true, "Add": true, "Dispose": true,
	"DisposeAsync": true, "ToString": true, "Equals": true, "GetHashCode": true, "Main": true, "PrintMembers": true,
	"GetPinnableReference": true,
}

// csharpBuilderMembers are the members the compiler calls on an async method builder, a class named `…MethodBuilder`
// by convention, and the one the debugger reads.
var csharpBuilderMembers = map[string]bool{
	"Create": true, "Start": true, "Task": true, "SetStateMachine": true, "SetResult": true, "SetException": true,
	"AwaitOnCompleted": true, "AwaitUnsafeOnCompleted": true, "ObjectIdForDebugger": true,
}

func (d *liveness) deadMemberCandidate(member *model.Item) bool {
	f := d.f
	if member == nil || member.Parent == nil || (member.Kind != "method" && member.Kind != "accessor") ||
		member.Implements || member.Abstract || len(member.Decorators) > 0 || calledByName[member.Name] ||
		strings.HasPrefix(member.Name, "component") && member.Kind == "method" && d.f.languageOf(member.Module) == "kotlin" {
		return false
	}
	language := f.languageOf(member.Module)
	if !memberLanguages[language] || f.isTest(member.File) || f.isTestHelper(member.Module) {
		return false
	}
	// A JSON mapper reads every public Kotlin property of what it writes, computed ones too; so do C# serializers,
	// inspectors and data bindings.
	if (language == "kotlin" || language == "csharp") && member.Kind != "method" && member.Visibility != "private" {
		return false
	}
	// The compiler binds some C# members by name; a Unity event or animation in a serialized file calls one by its
	// name too, and a build starts a static method.
	if language == "csharp" && (csharpCalledByName[member.Name] || d.calledFromAssets[member.Name] || d.startedByName(member)) {
		return false
	}
	class := f.items[*member.Parent]
	top := f.topOf(member.Key)
	if class == nil || top == nil || class.Parent != nil && class.Kind != "class" || !d.alive[top.Key] {
		return false
	}
	if language == "csharp" && csharpBuilderMembers[member.Name] && strings.HasSuffix(class.Name, "MethodBuilder") {
		return false
	}
	// A TypeScript type alias is an interface's shape; a Go named type other than a struct has methods of its own.
	switch {
	case class.Kind == "class" || class.Kind == "struct" || class.Kind == "object":
	case class.Kind == "type" && language == "go":
	default:
		return false
	}
	// A library's users call its public members, and whatever starts an entry calls those of the classes it declares.
	// A C# library's users also subclass its public classes and call their protected members.
	public := member.Visibility != "private" && member.Visibility != "protected" &&
		(language == "" || d.public(member, language)) || language == "csharp" && member.Visibility == "protected"
	if public && (d.libs[d.projectOf[top.Module]] && top.Exported || d.api[top.Key]) {
		return false
	}
	return true
}

// variantGroup names an item the same in every Gradle source set and build variant folder.
func (d *liveness) variantGroup(item *model.Item) string {
	return d.f.languageOf(item.Module) + ":" + variantFolder.ReplaceAllString("/"+item.Module, "/src/*/$1/") + "#" + item.Name
}

// shortFile is a file's name without its folder.
func shortFile(file string) string {
	return file[strings.LastIndex(file, "/")+1:]
}

// startedByName: a build starts the static method by its full name (`Build.Run`), or by a name it builds from this
// one's start (`Build.Run*`).
func (d *liveness) startedByName(member *model.Item) bool {
	if member.Parent == nil || member.Kind != "method" || !member.Static || len(d.started) == 0 {
		return false
	}
	class := d.f.items[*member.Parent]
	return class != nil && slices.ContainsFunc(d.started[class.Name], func(method string) bool {
		start, built := strings.CutSuffix(method, "*")
		return member.Name == method || built && strings.HasPrefix(member.Name, start)
	})
}
