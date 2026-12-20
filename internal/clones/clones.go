// Package clones finds function bodies that are copies of each other, and modules that are near copies. It reads the
// model's source files itself, with one small lexer for the six languages: a body is cut into tokens, its names are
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

// Found is what the scan finds, for the model's lists of the same names.
type Found struct {
	// Bodies are the function bodies with at least Floor tokens whose fingerprint a body in another file shares, in
	// file and line order.
	Bodies []model.Body
	// Twins are the same-named functions of modules that share several names.
	Twins []model.Twin
	// Strings are the literals of the values a constant declares that more than one file writes.
	Strings []model.StringUse
	// Envs are the reads and writes of environment variables with a literal key.
	Envs []model.EnvRead
}

// Scan reads the source files of the model under root, tests of other languages left out, and the unread files —
// those of a language whose frontend could not run.
func Scan(root string, m *model.Model, unread ...string) Found {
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
	for _, file := range unread {
		files = append(files, file)
		if _, ok := units[file]; !ok {
			units[file] = file
		}
	}
	slices.Sort(files)
	files = slices.Compact(files)
	found := read(root, files)
	var bodies []model.Body
	var functions []function
	var uses []model.StringUse
	var envs []model.EnvRead
	for i, result := range found {
		bodies = append(bodies, result.bodies...)
		for _, f := range result.functions {
			f.unit = units[files[i]]
			functions = append(functions, f)
		}
		for _, use := range result.strings {
			uses = append(uses, model.StringUse{Value: use.value, Module: units[files[i]], File: files[i],
				Line: use.line, Column: use.column, Constant: use.name})
		}
		for _, read := range result.envs {
			envs = append(envs, model.EnvRead{Key: read.key, Module: units[files[i]], File: files[i], Line: read.line,
				Column: read.column, Fallback: read.fallback, HasFallback: read.hasFallback, Compare: read.compare,
				Write: read.write})
		}
	}
	return Found{Bodies: shared(bodies), Twins: twins(functions), Strings: twinStrings(uses), Envs: envs}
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

// scanned is what one file gives: its fingerprinted bodies and its named functions.
type scanned struct {
	bodies    []model.Body
	functions []function
	strings   []stringUse
	envs      []envRead
}

// read cuts the files in parallel; each worker fills the slots of its files, so the order stays the files'.
func read(root string, files []string) []scanned {
	found := make([]scanned, len(files))
	next := make(chan int)
	var wait sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := range next {
				found[index] = scanFile(root, files[index])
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

// shared keeps the bodies whose fingerprint a body in another file has, in file and line order.
func shared(bodies []model.Body) []model.Body {
	owners := map[string]map[string]bool{}
	for _, body := range bodies {
		if owners[body.Hash] == nil {
			owners[body.Hash] = map[string]bool{}
		}
		owners[body.Hash][body.File] = true
	}
	kept := slices.DeleteFunc(bodies, func(body model.Body) bool { return len(owners[body.Hash]) < 2 })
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
	if err != nil || len(data) > 1<<20 {
		return scanned{}
	}
	var result scanned
	tokens := lex(string(data), language)
	result.strings = stringUses(tokens, language)
	result.envs = envReads(tokens, language)
	for _, span := range bodiesOf(tokens, language) {
		hash := ""
		if len(span.tokens) >= Floor || len(span.tokens) >= twinFloor && span.name != "" {
			hash = fingerprint(span.tokens)
		}
		if len(span.tokens) >= Floor {
			result.bodies = append(result.bodies, model.Body{File: file, Name: span.name, Within: span.within,
				Line: span.line, EndLine: span.endLine, Tokens: len(span.tokens), Hash: hash})
		}
		if len(span.tokens) >= twinFloor && span.name != "" {
			result.functions = append(result.functions, function{file: file, language: language, name: span.name,
				line: span.line, hash: hash, shape: shapeOf(span.tokens)})
		}
	}
	return result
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
