// Package clones finds function bodies that are copies of each other, and modules that are near copies. It reads the
// model's source files itself, with one small lexer for all the languages: a body is cut into tokens, its names are
// renamed in order of first use, its literals made one token each, and the result hashed. Names after a dot stay as
// written: two bodies that call the same members on differently named things are copies; two that only share a shape
// are not. Same-named functions of modules that share several names are compared token by token, and the string
// literals that name something are listed where a constant declares their value and another file writes it too.
package clones

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/veksa/shallowlint/internal/model"
)

// Floor is the fewest tokens a body may have to be fingerprinted at all; the rule's minimum can only be higher.
const Floor = 60

// maxFile is the size in bytes of the largest file that is read: a bigger one is data or a bundle.
const maxFile = 1 << 20

// Scan reads the source files of the model under root, tests of other languages left out.
//
// unread are the files of the languages whose frontend is not installed. Only the frontend can tell which of them are
// tests and what their modules are called, so nothing is said about them, nor about what the others have in common with
// them: a check that lacks a frontend finds less than one that has it, and nothing else, so that a baseline holds for
// both.
func Scan(root string, m *model.Model, unread ...string) model.Scanned {
	tests := map[string]bool{}
	for _, file := range m.Tests {
		tests[file] = true
	}
	units := map[string]string{}
	var files []string
	for _, module := range m.Modules {
		for _, file := range module.Files {
			if !tests[file] {
				files = append(files, file)
				units[file] = module.ID
			}
		}
	}
	slices.Sort(files)
	files = slices.Compact(files)
	var bodies []model.Body
	var long []model.LongFunction
	var functions []function
	var uses []model.StringUse
	var envs []model.EnvRead
	classes := map[string]bool{}
	checked := map[model.TextAt]bool{}
	for _, text := range m.Checked {
		checked[text] = true
	}
	for i, result := range read(root, files) {
		bodies = append(bodies, result.bodies...)
		long = append(long, result.long...)
		for _, f := range result.functions {
			f.unit = units[files[i]]
			functions = append(functions, f)
		}
		for _, use := range result.strings {
			uses = append(uses, model.StringUse{Value: use.value, Module: units[files[i]], File: files[i],
				Line: use.line, Column: use.column, Constant: use.name, Type: use.of, Typed: use.typed,
				Checked: checked[model.TextAt{File: files[i], Line: use.line, Value: use.value}]})
		}
		for _, class := range result.classes {
			classes[class] = true
		}
		for _, read := range result.envs {
			envs = append(envs, model.EnvRead{Key: read.key, Module: units[files[i]], File: files[i], Line: read.line,
				Column: read.column, Fallback: read.fallback, HasFallback: read.hasFallback, Compare: read.compare,
				Write: read.write})
		}
	}
	others := unknown(root, slices.DeleteFunc(slices.Clone(unread), func(file string) bool { return units[file] != "" }))
	bodies = slices.DeleteFunc(bodies, func(body model.Body) bool { return others.bodies[body.Hash] })
	uses = slices.DeleteFunc(uses, func(use model.StringUse) bool {
		return others.constants[use.Value] || classes[use.Value] && languageOf(use.File) == "ts"
	})
	return model.Scanned{Bodies: shared(bodies), Long: long, Twins: twins(functions, others.names), Strings: twinStrings(uses), Envs: envs}
}

// unknownCode is what files no frontend read have: the bodies by their hashes, the values their constants declare, and
// how many of the files declare a function of a name.
type unknownCode struct {
	bodies, constants map[string]bool
	names             map[string]int
}

func unknown(root string, files []string) unknownCode {
	code := unknownCode{bodies: map[string]bool{}, constants: map[string]bool{}, names: map[string]int{}}
	for _, result := range read(root, files) {
		for _, body := range result.bodies {
			code.bodies[body.Hash] = true
		}
		for _, use := range result.strings {
			if use.name != "" {
				code.constants[use.value] = true
			}
		}
		names := map[string]bool{}
		for _, f := range result.functions {
			names[f.name] = true
		}
		for name := range names {
			code.names[name]++
		}
	}
	return code
}

// twinStrings keeps the literals of the values a constant declares that more than one file writes, in file order.
func twinStrings(uses []model.StringUse) []model.StringUse {
	declared := map[string]bool{}
	files := map[string]map[string]bool{}
	for _, use := range uses {
		if use.Constant != "" {
			declared[use.Value] = true
		}
		if files[use.Value] == nil {
			files[use.Value] = map[string]bool{}
		}
		files[use.Value][use.File] = true
	}
	return slices.DeleteFunc(uses, func(use model.StringUse) bool {
		return !declared[use.Value] || len(files[use.Value]) < 2
	})
}

// scanned is what one file gives: its fingerprinted bodies, its long functions and its named ones.
type scanned struct {
	bodies    []model.Body
	long      []model.LongFunction
	functions []function
	strings   []stringUse
	envs      []envRead
	// classes are the style classes its markup lists.
	classes []string
}

// read cuts the files.
func read(root string, files []string) []scanned {
	return inParallel(files, func(file string) scanned { return scanFile(root, file) })
}

// inParallel works on the files at once; each worker fills the slots of its files, so the order stays the files'.
func inParallel[T any](files []string, work func(file string) T) []T {
	found := make([]T, len(files))
	next := make(chan int)
	var wait sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := range next {
				found[index] = work(files[index])
			}
		}()
	}
	for index := range files {
		next <- index
	}
	close(next)
	wait.Wait()
	return found
}

// shared keeps the bodies whose fingerprint another body has, in file and line order.
func shared(bodies []model.Body) []model.Body {
	copies := map[string]int{}
	for _, body := range bodies {
		copies[body.Hash]++
	}
	kept := slices.DeleteFunc(bodies, func(body model.Body) bool { return copies[body.Hash] < 2 })
	slices.SortFunc(kept, func(a, b model.Body) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return kept
}

// scanFile fingerprints the bodies of one file with at least Floor tokens and keeps its named functions with at least
// twinFloor tokens.
func scanFile(root, file string) scanned {
	language := languageOf(file)
	if language == "" {
		return scanned{}
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil || len(data) > maxFile {
		return scanned{}
	}
	var result scanned
	tokens := lex(string(data), language)
	result.strings = stringUses(tokens, language)
	result.envs = envReads(tokens, language)
	result.classes = styleClasses(tokens, language)
	spans := bodiesOf(tokens, language)
	result.long = longFunctions(file, tokens, spans, language)
	for _, span := range spans {
		hash := ""
		if len(span.tokens) >= Floor || len(span.tokens) >= twinFloor && span.name != "" {
			hash = fingerprint(span.tokens)
		}
		if len(span.tokens) >= Floor {
			result.bodies = append(result.bodies, bodyOf(file, span, hash))
		}
		if len(span.tokens) >= twinFloor && span.name != "" {
			result.functions = append(result.functions, function{file: file, language: language, name: span.name,
				line: span.line, hash: hash, literals: literalsOf(span.tokens), shape: shapeOf(span.tokens)})
		}
	}
	return result
}

func bodyOf(file string, body span, hash string) model.Body {
	return model.Body{File: file, Name: body.name, Within: body.within, Line: body.line, EndLine: body.endLine,
		Tokens: len(body.tokens), Hash: hash, Literals: literalsOf(body.tokens)}
}

// Language is the language the scan reads a file as: "ts" for TypeScript and JavaScript, "kotlin", "swift", "go",
// "rust", "python", "csharp"; "" for a file it does not read.
func Language(file string) string { return languageOf(file) }

func languageOf(file string) string {
	switch path.Ext(file) {
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		if strings.HasSuffix(file, ".d.ts") {
			return ""
		}
		return "ts"
	case ".kt", ".kts":
		return "kotlin"
	case ".swift":
		return "swift"
	case ".go":
		return "go"
	case ".rs":
		return "rust"
	case ".cs":
		return "csharp"
	case ".py":
		return "python"
	}
	return ""
}

// fingerprint renames the names of a body in order of first use, keeps keywords, member names and punctuation, and
// hashes what is left.
func fingerprint(tokens []token) string {
	names := map[string]int{}
	var b strings.Builder
	for i, t := range tokens {
		switch t.kind {
		case text:
			b.WriteString("S")
		case number:
			b.WriteString("N")
		case name:
			member := i > 0 && tokens[i-1].kind == punct && (tokens[i-1].value == "." || tokens[i-1].value == "?.")
			if member || keywords[t.value] {
				b.WriteString(t.value)
				break
			}
			index, ok := names[t.value]
			if !ok {
				index = len(names)
				names[t.value] = index
			}
			b.WriteString("$" + strconv.Itoa(index))
		default:
			b.WriteString(t.value)
		}
		b.WriteByte(' ')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:8])
}

// maxOther is how many literals two copies may differ in: those are what a caller could pass in.
const maxOther = 4

// Copies tells two bodies of one fingerprint that are copies, by their literals, from two tables that stand side by
// side: the names and the labels of the same states, a text in two languages, a shape drawn by numbers. In those a third
// of the literals or more are others, and only their form is the same.
func Copies(one, other string) bool {
	all, others := min(len(one), len(other))/2, 0
	for i := range all {
		if one[2*i:2*i+2] != other[2*i:2*i+2] {
			others++
		}
	}
	return others <= maxOther || 3*others < all
}

// literalsOf is a byte of each literal's own hash, as two digits.
func literalsOf(tokens []token) string {
	var digits []byte
	for _, t := range tokens {
		if t.kind == text || t.kind == number {
			sum := sha256.Sum256([]byte(t.value))
			digits = hex.AppendEncode(digits, sum[:1])
		}
	}
	return string(digits)
}

var keywords = map[string]bool{}

func init() {
	for _, word := range strings.Fields(`if else for while do return function const let var class interface type enum
		switch case default break continue new this self super try catch finally throw throws await async yield import
		export from in of is as fun val func struct impl fn match def lambda pass with elif not and or None True False
		null nil true false undefined guard where override private public internal protected static final open data
		object companion init deinit extension protocol mut pub use mod go defer chan map range select package
		typealias sealed suspend when inline typeof instanceof void delete get set loop unsafe ref move dyn trait
		Self raise except global nonlocal assert del it namespace foreach readonly virtual abstract delegate operator
		implicit explicit params unchecked stackalloc nameof`) {
		keywords[word] = true
	}
}
