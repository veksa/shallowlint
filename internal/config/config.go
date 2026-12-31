// Package config reads the configuration: `shallowlint.config.json` at the repository root, or a `"shallowlint"` key
// in the root `package.json`. JSON only, every key optional. Rules cannot be turned off, only tuned: a finding is
// fixed or recorded in the baseline.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/veksa/shallowlint/internal/jsjson"
)

// Config is the whole configuration. Its JSON form (field order included) is part of the cache key of a revision's
// findings.
type Config struct {
	// HeldInMind is how many exports a caller can keep in mind before a module counts as shallow for it.
	HeldInMind int `json:"heldInMind"`
	// Exclude lists files and folders shallowlint does not read at all.
	Exclude []string `json:"exclude"`
	// Generated lists files read for resolution but left out of the model, like generated code.
	Generated []string `json:"generated"`
	// Tests lists files that are tests though their name does not say so.
	Tests []string `json:"tests"`
	Rules Rules    `json:"rules"`
}

type Rules struct {
	FieldLeak            FieldLeak            `json:"field-leak"`
	Tangle               Tangle               `json:"tangle"`
	ShallowModule        ShallowModule        `json:"shallow-module"`
	Layers               Layers               `json:"layers"`
	DeadExport           DeadExport           `json:"dead-export"`
	DuplicateCode        DuplicateCode        `json:"duplicate-code"`
	ClonedModule         ClonedModule         `json:"cloned-module"`
	TwinConstant         TwinConstant         `json:"twin-constant"`
	ScatteredEnv         ScatteredEnv         `json:"scattered-env"`
	DeadHandler          DeadHandler          `json:"dead-handler"`
	UndeclaredDependency UndeclaredDependency `json:"undeclared-dependency"`
	UnusedDependency     UnusedDependency     `json:"unused-dependency"`
	StaleDoc             StaleDoc             `json:"stale-doc"`
	DocSize              DocSize              `json:"doc-size"`
	OrphanDoc            OrphanDoc            `json:"orphan-doc"`
	LongFunction         LongFunction         `json:"long-function"`
}

// LongFunction tunes the long-function rule.
type LongFunction struct {
	// MaxLines are the most lines of its own a function may have.
	MaxLines int `json:"maxLines"`
}

// StaleDoc tunes the stale-doc rule.
type StaleDoc struct {
	// History lists globs of documents about the past: what they point to may be gone.
	History []string `json:"history"`
}

// DocSize tunes the doc-size rule.
type DocSize struct {
	// Limits are the most characters the documents each glob names may have. Of several globs that name a document the
	// smallest limit holds.
	Limits map[string]int `json:"limits"`
}

// OrphanDoc tunes the orphan-doc rule.
type OrphanDoc struct {
	// Entry lists globs of documents that something outside the repository leads to.
	Entry []string `json:"entry"`
}

// UnusedDependency tunes the unused-dependency rule.
type UnusedDependency struct {
	// Ignore lists packages of the repository that are needed in a way no file shows.
	Ignore []string `json:"ignore"`
}

// UndeclaredDependency tunes the undeclared-dependency rule.
type UndeclaredDependency struct {
	// Ignore lists packages the place the code runs in provides, so no package.json declares them.
	Ignore []string `json:"ignore"`
}

// DeadHandler tunes the dead-handler rule.
type DeadHandler struct {
	// Matchers lists more functions that take a message factory to recognise its messages, as libraries' `ofType`
	// and `isTypeOf` do: handing a factory to one receives it.
	Matchers []string `json:"matchers"`
}

// ScatteredEnv tunes the scattered-env rule.
type ScatteredEnv struct {
	// MinModules is how many modules must read a variable with one default, or none, to be reported; reads with
	// different defaults are reported from two.
	MinModules int `json:"minModules"`
}

// TwinConstant tunes the twin-constant rule.
type TwinConstant struct {
	// CrossLanguage: a value a constant of one language declares and a module of another language writes again counts
	// too, as between a server and a client of one repository.
	CrossLanguage bool `json:"crossLanguage"`
}

// ClonedModule tunes the cloned-module rule.
type ClonedModule struct {
	// MinFunctions is the fewest alike functions two modules need to be reported as near copies; below 4 it is 4.
	MinFunctions int `json:"minFunctions"`
}

// DuplicateCode tunes the duplicate-code rule.
type DuplicateCode struct {
	// MinTokens is the fewest tokens a function body needs to be reported as a copy; below 60 it is 60.
	MinTokens int `json:"minTokens"`
}

// DeadExport tunes the dead-export rule: what counts as an entry point besides the built-in ones.
type DeadExport struct {
	// Mode: "app" keeps only entry points alive, "library" also keeps a package's public surface alive, "auto"
	// decides per project (a non-private package with main/exports/bin, a SwiftPM library, a Rust lib crate, a Go
	// package outside main and internal is a library).
	Mode string `json:"mode"`
	// Entry lists globs of files whose items are all alive.
	Entry []string `json:"entry"`
	// Annotations lists extra decorator and annotation names (without @) that make an item an entry point.
	Annotations []string `json:"annotations"`
	// BaseTypes lists extra base type names: an item that extends or implements one is an entry point.
	BaseTypes []string `json:"baseTypes"`
}

// Layers is the order the code is built in, top first: a layer may use the layers below it, never one above. Files
// in no layer are free. With no layers the rule reports nothing.
type Layers struct {
	Order []Layer `json:"order"`
	// Allow lists uses the order forbids but the project accepts, as `"lower -> upper"` with layer names.
	Allow []string `json:"allow"`
	// IgnoreTypeImports: a use only as a type does not count, nor does an import of types only.
	IgnoreTypeImports bool `json:"ignoreTypeImports"`
}

// Layer is a name and the globs of the files that belong to it; a file belongs to the first layer that matches it.
type Layer struct {
	Name  string   `json:"name"`
	Paths []string `json:"paths"`
}

// Allowed: the uses from layer from into layer to that the config accepts.
func (l Layers) Allowed(from, to string) bool {
	for _, entry := range l.Allow {
		lower, upper, _ := strings.Cut(entry, "->")
		if strings.TrimSpace(lower) == from && strings.TrimSpace(upper) == to {
			return true
		}
	}
	return false
}

type FieldLeak struct {
	// Reads: report reads of objects with invariants, not only writes.
	Reads      bool `json:"reads"`
	MinPlaces  int  `json:"minPlaces"`
	MinModules int  `json:"minModules"`
}

type Tangle struct {
	// MinItems is how many items are needed on each side of the parent–child boundary.
	MinItems int `json:"minItems"`
}

type ShallowModule struct {
	// Types: count exports a caller uses only as types.
	Types bool `json:"types"`
}

// Default is the configuration without a file.
func Default() Config {
	return Config{
		HeldInMind: 7,
		Exclude:    []string{},
		Generated:  []string{},
		Tests:      []string{},
		Rules: Rules{
			FieldLeak:            FieldLeak{Reads: true, MinPlaces: 2, MinModules: 2},
			Tangle:               Tangle{MinItems: 2},
			ShallowModule:        ShallowModule{Types: false},
			Layers:               Layers{Order: []Layer{}, Allow: []string{}},
			DeadExport:           DeadExport{Mode: "auto", Entry: []string{}, Annotations: []string{}, BaseTypes: []string{}},
			DuplicateCode:        DuplicateCode{MinTokens: 60},
			ClonedModule:         ClonedModule{MinFunctions: 4},
			TwinConstant:         TwinConstant{CrossLanguage: true},
			ScatteredEnv:         ScatteredEnv{MinModules: 3},
			DeadHandler:          DeadHandler{Matchers: []string{}},
			UndeclaredDependency: UndeclaredDependency{Ignore: []string{}},
			UnusedDependency:     UnusedDependency{Ignore: []string{}},
			StaleDoc:             StaleDoc{History: []string{}},
			DocSize:              DocSize{Limits: map[string]int{}},
			OrphanDoc:            OrphanDoc{Entry: []string{}},
			LongFunction:         LongFunction{MaxLines: 150},
		},
	}
}

// ConfigError is a configuration that cannot be read or does not validate.
type ConfigError struct{ Message string }

func (e *ConfigError) Error() string { return e.Message }

func fail(format string, args ...any) error { return &ConfigError{fmt.Sprintf(format, args...)} }

// LoadedConfig is a configuration and where it came from.
type LoadedConfig struct {
	Config Config
	// Source is the file it came from, relative to the root, or "" for the defaults.
	Source string
	// Own is the settings as the file writes them, before the defaults fill the rest; nil for the defaults.
	Own jsjson.Value
}

// LoadFile reads the configuration from a file given by hand, in the form of `shallowlint.config.json`.
func LoadFile(file string) (LoadedConfig, error) {
	own, found, err := readJSON(file)
	if err != nil {
		return LoadedConfig{}, err
	}
	if !found {
		return LoadedConfig{}, fail("%s: no such file", filepath.Base(file))
	}
	config := Default()
	if err := readTop(own, &config); err != nil {
		return LoadedConfig{}, err
	}
	return LoadedConfig{Config: config, Source: file, Own: own}, nil
}

// Files are the files at the root that Load reads.
var Files = []string{"shallowlint.config.json", "package.json"}

// Load reads the configuration of the repository at root.
func Load(root string) (LoadedConfig, error) {
	own, found, err := readJSON(filepath.Join(root, "shallowlint.config.json"))
	if err != nil {
		return LoadedConfig{}, err
	}
	if found {
		config := Default()
		if err := readTop(own, &config); err != nil {
			return LoadedConfig{}, err
		}
		return LoadedConfig{Config: config, Source: "shallowlint.config.json", Own: own}, nil
	}
	manifest, found, err := readJSON(filepath.Join(root, "package.json"))
	if err != nil {
		return LoadedConfig{}, err
	}
	if object, ok := manifest.(*jsjson.Object); found && ok {
		if section, ok := object.Get("shallowlint"); ok {
			config := Default()
			if err := readTop(section, &config); err != nil {
				return LoadedConfig{}, err
			}
			return LoadedConfig{Config: config, Source: "package.json", Own: section}, nil
		}
	}
	return LoadedConfig{Config: Default()}, nil
}

// readJSON parses a file; a missing file is not found, any other failure is a ConfigError.
func readJSON(file string) (jsjson.Value, bool, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fail("%s: %s", filepath.Base(file), NodeErrorMessage(err, file))
	}
	value, err := jsjson.Parse(data)
	if err != nil {
		return nil, false, fail("%s: %s", filepath.Base(file), err.Error())
	}
	return value, true, nil
}

// NodeErrorMessage is the message Node gives a failed readFileSync, for the common errors.
func NodeErrorMessage(err error, file string) string {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return err.Error()
	}
	switch errno {
	case syscall.EISDIR:
		return "EISDIR: illegal operation on a directory, read"
	case syscall.EACCES:
		return fmt.Sprintf("EACCES: permission denied, open '%s'", file)
	case syscall.ENOTDIR:
		return fmt.Sprintf("ENOTDIR: not a directory, open '%s'", file)
	case syscall.ELOOP:
		return fmt.Sprintf("ELOOP: too many symbolic links encountered, open '%s'", file)
	}
	return err.Error()
}

// Keys every JavaScript object has through its prototype: `key in defaults` holds for them, so readSection lets them
// through without a check.
var prototypeKeys = map[string]bool{
	"constructor": true, "hasOwnProperty": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"toString": true, "toLocaleString": true, "valueOf": true, "__defineGetter__": true, "__defineSetter__": true,
	"__lookupGetter__": true, "__lookupSetter__": true, "__proto__": true,
}

// field is one key of a section: how to check it and where to put it.
type field struct {
	name string
	read func(label string, value jsjson.Value) error
}

func positive(target *int) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error {
		number, ok := value.(float64)
		if !ok || math.IsInf(number, 0) || number != math.Trunc(number) || number < 1 {
			return fail("%s must be a positive integer", label)
		}
		if number >= math.MaxInt {
			*target = math.MaxInt
		} else {
			*target = int(number)
		}
		return nil
	}
}

func boolean(target *bool) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error {
		flag, ok := value.(bool)
		if !ok {
			return fail("%s must be true or false", label)
		}
		*target = flag
		return nil
	}
}

func globs(target *[]string) func(string, jsjson.Value) error { return stringList(target, "globs") }

func names(target *[]string) func(string, jsjson.Value) error { return stringList(target, "names") }

// stringList reads a list of strings; what reads as an error names what the strings are.
func stringList(target *[]string, what string) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error {
		list, ok := value.([]jsjson.Value)
		if !ok {
			return fail("%s must be a list of %s", label, what)
		}
		patterns := make([]string, 0, len(list))
		for _, entry := range list {
			pattern, ok := entry.(string)
			if !ok {
				return fail("%s must be a list of %s", label, what)
			}
			patterns = append(patterns, pattern)
		}
		*target = patterns
		return nil
	}
}

// limits reads an object of globs, each with the most characters it allows.
func limits(target *map[string]int) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error {
		object, ok := value.(*jsjson.Object)
		if !ok {
			return fail("%s must be an object of globs, each with a number of characters", label)
		}
		read := map[string]int{}
		for _, glob := range object.Keys() {
			entry, _ := object.Get(glob)
			var limit int
			if err := positive(&limit)(label+"."+glob, entry); err != nil {
				return err
			}
			read[glob] = limit
		}
		*target = read
		return nil
	}
}

func section(fields []field) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error { return readSection(label, value, fields) }
}

func readTop(value jsjson.Value, config *Config) error {
	rules := &config.Rules
	if err := readSection("config", value, []field{
		{"heldInMind", positive(&config.HeldInMind)},
		{"exclude", globs(&config.Exclude)},
		{"generated", globs(&config.Generated)},
		{"tests", globs(&config.Tests)},
		{"rules", section([]field{
			{"field-leak", section([]field{
				{"reads", boolean(&rules.FieldLeak.Reads)},
				{"minPlaces", positive(&rules.FieldLeak.MinPlaces)},
				{"minModules", positive(&rules.FieldLeak.MinModules)},
			})},
			{"tangle", section([]field{{"minItems", positive(&rules.Tangle.MinItems)}})},
			{"shallow-module", section([]field{{"types", boolean(&rules.ShallowModule.Types)}})},
			{"layers", section([]field{
				{"order", layerList(&rules.Layers.Order)},
				{"allow", allowList(&rules.Layers.Allow)},
				{"ignoreTypeImports", boolean(&rules.Layers.IgnoreTypeImports)},
			})},
			{"dead-export", section([]field{
				{"mode", oneOf(&rules.DeadExport.Mode, "app", "library", "auto")},
				{"entry", globs(&rules.DeadExport.Entry)},
				{"annotations", names(&rules.DeadExport.Annotations)},
				{"baseTypes", names(&rules.DeadExport.BaseTypes)},
			})},
			{"duplicate-code", section([]field{{"minTokens", positive(&rules.DuplicateCode.MinTokens)}})},
			{"cloned-module", section([]field{{"minFunctions", positive(&rules.ClonedModule.MinFunctions)}})},
			{"twin-constant", section([]field{{"crossLanguage", boolean(&rules.TwinConstant.CrossLanguage)}})},
			{"scattered-env", section([]field{{"minModules", positive(&rules.ScatteredEnv.MinModules)}})},
			{"dead-handler", section([]field{{"matchers", names(&rules.DeadHandler.Matchers)}})},
			{"undeclared-dependency", section([]field{{"ignore", names(&rules.UndeclaredDependency.Ignore)}})},
			{"unused-dependency", section([]field{{"ignore", names(&rules.UnusedDependency.Ignore)}})},
			{"stale-doc", section([]field{{"history", globs(&rules.StaleDoc.History)}})},
			{"doc-size", section([]field{{"limits", limits(&rules.DocSize.Limits)}})},
			{"orphan-doc", section([]field{{"entry", globs(&rules.OrphanDoc.Entry)}})},
			{"long-function", section([]field{{"maxLines", positive(&rules.LongFunction.MaxLines)}})},
		})},
	}); err != nil {
		return err
	}
	return checkLayers(rules.Layers)
}

func layerList(target *[]Layer) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error {
		list, ok := value.([]jsjson.Value)
		if !ok {
			return fail("%s must be a list of layers, top first", label)
		}
		layers := make([]Layer, 0, len(list))
		seen := map[string]bool{}
		for index, entry := range list {
			where := fmt.Sprintf("%s[%d]", label, index)
			var layer Layer
			if err := readSection(where, entry, []field{
				{"name", text(&layer.Name)},
				{"paths", globs(&layer.Paths)},
			}); err != nil {
				return err
			}
			if layer.Name == "" || strings.Contains(layer.Name, "->") {
				return fail("%s.name must be a name without \"->\"", where)
			}
			if len(layer.Paths) == 0 {
				return fail("%s.paths must list at least one glob", where)
			}
			if seen[layer.Name] {
				return fail(`%s: layer "%s" is named twice`, label, layer.Name)
			}
			seen[layer.Name] = true
			layers = append(layers, layer)
		}
		*target = layers
		return nil
	}
}

// allowList reads `"lower -> upper"` entries; the layers they name are checked once the whole config is read.
func allowList(target *[]string) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error {
		list, ok := value.([]jsjson.Value)
		if !ok {
			return fail(`%s must be a list of "lower -> upper"`, label)
		}
		entries := make([]string, 0, len(list))
		for _, entry := range list {
			pair, ok := entry.(string)
			lower, upper, cut := strings.Cut(pair, "->")
			if !ok || !cut || strings.TrimSpace(lower) == "" || strings.TrimSpace(upper) == "" {
				return fail(`%s must be a list of "lower -> upper"`, label)
			}
			entries = append(entries, pair)
		}
		*target = entries
		return nil
	}
}

func oneOf(target *string, choices ...string) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error {
		word, ok := value.(string)
		if !ok || !slices.Contains(choices, word) {
			return fail(`%s must be one of "%s"`, label, strings.Join(choices, `", "`))
		}
		*target = word
		return nil
	}
}

func text(target *string) func(string, jsjson.Value) error {
	return func(label string, value jsjson.Value) error {
		word, ok := value.(string)
		if !ok {
			return fail("%s must be a string", label)
		}
		*target = strings.TrimSpace(word)
		return nil
	}
}

// checkLayers: every layer an allow entry names is in the order.
func checkLayers(layers Layers) error {
	known := map[string]bool{}
	for _, layer := range layers.Order {
		known[layer.Name] = true
	}
	for _, entry := range layers.Allow {
		lower, upper, _ := strings.Cut(entry, "->")
		for _, name := range []string{strings.TrimSpace(lower), strings.TrimSpace(upper)} {
			if !known[name] {
				return fail(`config.rules.layers.allow: no layer named "%s"`, name)
			}
		}
	}
	return nil
}

// readSection checks one object of the config against its known keys, in the order JavaScript enumerates them, and
// stores what it finds; keys it does not have keep their defaults.
func readSection(where string, value jsjson.Value, fields []field) error {
	object, ok := value.(*jsjson.Object)
	if !ok {
		return fail("%s must be an object", where)
	}
	for _, key := range object.Keys() {
		entry, _ := object.Get(key)
		if key == "$schema" && where == "config" {
			continue
		}
		label := where + "." + key
		var known *field
		for i := range fields {
			if fields[i].name == key {
				known = &fields[i]
				break
			}
		}
		if known == nil {
			if !prototypeKeys[key] {
				return fail(`%s: unknown key "%s"`, where, key)
			}
			// `__proto__` holds Object.prototype, an object: its section only lets the prototype's keys in.
			if key == "__proto__" {
				if err := readSection(label, entry, nil); err != nil {
					return err
				}
			}
			continue
		}
		if err := known.read(label, entry); err != nil {
			return err
		}
	}
	return nil
}

// GlobMatcher turns globs into a test on paths relative to the root: `**` crosses folders, `*` and `?` do not, a
// trailing `/` means everything inside, a leading `./` or `/` is the root, a pattern without `/` matches at any depth
// (`*.gen.ts`, `fixtures`), and `{a,b}` is each of its choices.
func GlobMatcher(patterns []string) func(file string) bool { return globMatcher(patterns, true) }

// FileGlobMatcher is GlobMatcher with only the globs that name files: a glob of a folder (`src/jobs/`, `src/**`,
// `fixtures`) matches nothing, and a glob matches a file only as a whole, never as a folder that holds it.
func FileGlobMatcher(patterns []string) func(file string) bool {
	var files []string
	for _, pattern := range withoutBraces(patterns) {
		last := pattern[strings.LastIndexByte(pattern, '/')+1:]
		if last != "" && !strings.Contains(last, "**") && strings.ContainsAny(last, ".*?") {
			files = append(files, pattern)
		}
	}
	return globMatcher(files, false)
}

// withoutBraces writes globs with braces out as the globs they stand for: `src/{a,b/{c,d}}.ts` is `src/a.ts`,
// `src/b/c.ts` and `src/b/d.ts`. Braces with no comma or no pair stand for themselves, as in a shell.
func withoutBraces(patterns []string) []string {
	var list []string
	for _, pattern := range patterns {
		if before, choices, after, ok := firstBraces(pattern); ok {
			for _, choice := range choices {
				list = append(list, withoutBraces([]string{before + choice + after})...)
			}
			continue
		}
		list = append(list, pattern)
	}
	return list
}

// firstBraces are the choices of the first braces in a glob that have any, and what stands before and after them.
func firstBraces(glob string) (before string, choices []string, after string, ok bool) {
	for open := range len(glob) {
		if glob[open] != '{' {
			continue
		}
		depth, start := 1, open+1
		choices = nil
		for at := open + 1; at < len(glob) && depth > 0; at++ {
			switch glob[at] {
			case '{':
				depth++
			case '}':
				if depth--; depth == 0 && choices != nil {
					return glob[:open], append(choices, glob[start:at]), glob[at+1:], true
				}
			case ',':
				if depth == 1 {
					choices, start = append(choices, glob[start:at]), at+1
				}
			}
		}
	}
	return "", nil, "", false
}

func globMatcher(patterns []string, folders bool) func(file string) bool {
	if len(patterns) == 0 {
		return func(string) bool { return false }
	}
	patterns = withoutBraces(patterns)
	// JavaScript's `.` stops at every line terminator, not only at \n.
	const any = `[^\n\r\x{2028}\x{2029}]`
	expressions := make([]*regexp.Regexp, 0, len(patterns))
	for _, raw := range patterns {
		// `./src` and `/src` are both the root's src: globs are relative to the root, where the config sits.
		pattern := strings.TrimPrefix(strings.TrimPrefix(raw, "./"), "/")
		if strings.HasSuffix(pattern, "/") {
			pattern += "**"
		}
		anywhere := !strings.Contains(raw, "/")
		var source strings.Builder
		for index := 0; index < len(pattern); index++ {
			char := pattern[index]
			switch {
			case char == '*' && index+1 < len(pattern) && pattern[index+1] == '*':
				if index+2 < len(pattern) && pattern[index+2] == '/' {
					source.WriteString(`(?:` + any + `*/)?`)
					index += 2
				} else {
					source.WriteString(any + `*`)
					index++
				}
			case char == '*':
				source.WriteString(`[^/]*`)
			case char == '?':
				source.WriteString(`[^/]`)
			case strings.IndexByte(`.+^${}()|[]\`, char) >= 0:
				source.WriteByte('\\')
				source.WriteByte(char)
			default:
				source.WriteByte(char)
			}
		}
		prefix := ""
		if anywhere {
			prefix = `(?:` + any + `*/)?`
		}
		// A match may also be a folder that holds the file.
		suffix := ""
		if folders {
			suffix = `(?:/` + any + `*)?`
		}
		expressions = append(expressions, regexp.MustCompile(`^`+prefix+source.String()+suffix+`$`))
	}
	return func(file string) bool {
		for _, expression := range expressions {
			if expression.MatchString(file) {
				return true
			}
		}
		return false
	}
}
