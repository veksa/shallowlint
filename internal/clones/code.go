package clones

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// Code is a source file as another repository's may repeat it.
type Code struct {
	File  string
	Lines int
	// Tokens are those of the file's own code: its imports, which name the repository's packages, are not.
	Tokens int
	// Hash is one for the files with the same code, comments and layout aside.
	Hash string
	// Bodies are the function bodies of at least Floor tokens.
	Bodies []model.Body
}

// Read reads source files of the repository at root, in order; those of a language the scan does not know come empty.
func Read(root string, files []string) []Code {
	return inParallel(files, func(file string) Code { return readCode(root, file) })
}

func readCode(root, file string) Code {
	language := languageOf(file)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if language == "" || err != nil || len(data) > maxFile {
		return Code{File: file}
	}
	tokens := lex(string(data), language)
	code := Code{File: file, Lines: strings.Count(strings.TrimRight(string(data), "\n"), "\n") + 1}
	hash := sha256.New()
	for _, t := range ownCode(tokens) {
		code.Tokens++
		hash.Write([]byte{byte(t.kind)})
		hash.Write([]byte(t.value))
		hash.Write([]byte{0})
	}
	code.Hash = hex.EncodeToString(hash.Sum(nil)[:8])
	for _, span := range bodiesOf(tokens, language) {
		if len(span.tokens) >= Floor {
			code.Bodies = append(code.Bodies, bodyOf(file, span, fingerprint(span.tokens)))
		}
	}
	return code
}

// importWords start a line that brings in other code.
var importWords = map[string]bool{"import": true, "from": true, "package": true, "using": true, "use": true, "namespace": true}

// ownCode leaves out the lines that import, and the paths that lines before them were for (`} from '@app/ui'`).
func ownCode(tokens []token) []token {
	var own []token
	importing := false
	for i, t := range tokens {
		if t.first {
			importing = importWords[t.value]
		}
		path := t.kind == text && i > 0 && (tokens[i-1].value == "from" || tokens[i-1].value == "import")
		if !importing && !path {
			own = append(own, t)
		}
	}
	return own
}
