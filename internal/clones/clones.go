// Package clones finds function bodies that are copies of each other. It reads the model's source files itself, with
// one small lexer for the six languages: a body is cut into tokens, its names are renamed in order of first use, its
// literals made one token each, and the result hashed. Names after a dot stay as written: two bodies that call the
// same members on differently named things are copies; two that only share a shape are not.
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

// Scan fingerprints the function bodies of the model's source files under root, tests of other languages left out,
// and of the unread files — those of a language whose frontend could not run — and returns those with at least Floor
// tokens whose fingerprint a body in another file shares, in file and line order.
func Scan(root string, m *model.Model, unread ...string) []model.Body {
	tests := map[string]bool{}
	for _, file := range m.Tests {
		tests[file] = true
	}
	var files []string
	for _, module := range m.Modules {
		for _, file := range module.Files {
			if !tests[file] {
				files = append(files, file)
			}
		}
	}
	files = append(files, unread...)
	slices.Sort(files)
	return scan(root, slices.Compact(files))
}

func scan(root string, files []string) []model.Body {
	// Files are read and cut in parallel; each worker fills the slots of its files, so the order stays the files'.
	found := make([][]model.Body, len(files))
	next := make(chan int)
	var wait sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := range next {
				found[index] = bodiesIn(root, files[index])
			}
		}()
	}
	for index := range files {
		next <- index
	}
	close(next)
	wait.Wait()
	bodies := slices.Concat(found...)
	owners := map[string]map[string]bool{}
	for _, body := range bodies {
		if owners[body.Hash] == nil {
			owners[body.Hash] = map[string]bool{}
		}
		owners[body.Hash][body.File] = true
	}
	shared := slices.DeleteFunc(bodies, func(body model.Body) bool { return len(owners[body.Hash]) < 2 })
	slices.SortFunc(shared, func(a, b model.Body) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return shared
}

// bodiesIn fingerprints the bodies of one file with at least Floor tokens.
func bodiesIn(root, file string) []model.Body {
	language := languageOf(file)
	if language == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil || len(data) > 1<<20 {
		return nil
	}
	var bodies []model.Body
	for _, span := range bodiesOf(lex(string(data), language), language) {
		if len(span.tokens) >= Floor {
			bodies = append(bodies, model.Body{File: file, Name: span.name, Within: span.within, Line: span.line,
				EndLine: span.endLine, Tokens: len(span.tokens), Hash: fingerprint(span.tokens)})
		}
	}
	return bodies
}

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
		Self raise except global nonlocal assert del it`) {
		keywords[word] = true
	}
}
