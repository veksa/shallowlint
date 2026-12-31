// Package docs reads the Markdown of a repository: how long each document is, what it points to that is gone, and
// whether anything points to it.
package docs

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/veksa/shallowlint/internal/model"
)

// Repository is what the documents are read in.
type Repository struct {
	// Root is the folder the files are relative to.
	Root string
	// Files are all its files, sorted.
	Files []string
	// Skip leaves a document out, nil for none.
	Skip func(file string) bool
	// Baseline is the name of a file with the findings of earlier checks: it names documents and leads nobody to them.
	Baseline string
}

// notRead are the documents of others, and those made up for tests.
var notRead = regexp.MustCompile(`(^|/)(node_modules|vendor|dist|Pods|testdata|__tests__|fixtures?|third_party|\.claude/plugins)/`)

// Scan reads the repository's Markdown documents, in the order of its files.
func Scan(repository Repository) []model.Doc {
	var names []string
	for _, file := range repository.Files {
		if strings.EqualFold(path.Ext(file), ".md") && !notRead.MatchString(file) && (repository.Skip == nil || !repository.Skip(file)) {
			names = append(names, file)
		}
	}
	if len(names) == 0 {
		return nil
	}
	there := lookAround(repository.Root, repository.Files)
	var docs []model.Doc
	texts := map[string]string{}
	for _, file := range names {
		data, err := os.ReadFile(filepath.Join(repository.Root, filepath.FromSlash(file)))
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		texts[file] = text
		docs = append(docs, model.Doc{File: file, Characters: utf8.RuneCountInString(text), Bytes: len(text),
			Description: utf8.RuneCountInString(frontMatter(text, "description")), Gone: there.gone(file, text)})
	}
	loose := unnamed(repository, texts)
	for i := range docs {
		docs[i].Loose = loose[docs[i].File]
	}
	return docs
}

// frontMatter is the value of a key in the YAML a document opens with: on its line, or in the lines under it that are
// set in deeper.
func frontMatter(text, key string) string {
	var parts []string
	for i, line := range frontLines(text, key) {
		line.text = strings.TrimSpace(line.text)
		if i == 0 && slices.Contains([]string{"|", ">", "|-", ">-"}, line.text) {
			line.text = ""
		}
		parts = append(parts, line.text)
	}
	return strings.Trim(strings.TrimSpace(strings.Join(parts, " ")), `"'`)
}

// frontLine is a line of the YAML a document opens with, and its number in the document.
type frontLine struct {
	text   string
	number int
}

// frontLines are the lines of a key's value: what stands after the key, then the lines that belong to it, which are set
// in deeper or are items of a list.
func frontLines(text, key string) []frontLine {
	if !strings.HasPrefix(text, "---\n") {
		return nil
	}
	header, _, ok := strings.Cut(text[4:], "\n---")
	if !ok {
		return nil
	}
	lines := strings.Split(header, "\n")
	for i, line := range lines {
		value, found := strings.CutPrefix(line, key+":")
		if !found {
			continue
		}
		list := []frontLine{{value, i + 2}}
		for at, next := range lines[i+1:] {
			if next != "" && next[0] != ' ' && next[0] != '\t' && next[0] != '-' {
				break
			}
			list = append(list, frontLine{next, i + at + 3})
		}
		return list
	}
	return nil
}

// readByName are the documents people and tools know by their name or their place: nothing has to point to them.
var readByName = regexp.MustCompile(`(?i)(^|/)(README|CLAUDE|AGENTS|GEMINI|SKILL|CHANGELOG|HISTORY|LICENSE|NOTICE|CONTRIBUTING|SECURITY|SUPPORT|CODE_OF_CONDUCT|GOVERNANCE|MAINTAINERS|index)[\w.-]*\.md$|(^|/)\.[\w-]+/|(^|/)(commands|agents|skills|references|prompts?|content|articles|posts|blog|legal|locales?|i18n)/`)

// unnamed are the documents that no other document and no other file of the repository names: neither the document nor
// the folder it is in.
func unnamed(repository Repository, texts map[string]string) map[string]bool {
	left := map[string]bool{}
	for file := range texts {
		if !readByName.MatchString(file) {
			left[file] = true
		}
	}
	for other, text := range texts {
		forget(left, other, text)
	}
	if len(left) == 0 {
		return left
	}
	var others []string
	for _, file := range repository.Files {
		if _, doc := texts[file]; !doc && mayName(file) && path.Base(file) != repository.Baseline {
			others = append(others, file)
		}
	}
	var lock sync.Mutex
	var wait sync.WaitGroup
	queue := make(chan string)
	for range runtime.GOMAXPROCS(0) {
		wait.Go(func() {
			for file := range queue {
				full := filepath.Join(repository.Root, filepath.FromSlash(file))
				if info, err := os.Stat(full); err != nil || info.Size() > maxRead {
					continue
				}
				data, err := os.ReadFile(full)
				if err != nil {
					continue
				}
				lock.Lock()
				pending := make(map[string]bool, len(left))
				for doc := range left {
					pending[doc] = true
				}
				lock.Unlock()
				before := len(pending)
				if forget(pending, file, string(data)); len(pending) == before {
					continue
				}
				lock.Lock()
				for doc := range left {
					if !pending[doc] {
						delete(left, doc)
					}
				}
				lock.Unlock()
			}
		})
	}
	for _, file := range others {
		queue <- file
	}
	close(queue)
	wait.Wait()
	return left
}

// maxRead is the size of a file that is still read for the names of documents: a larger one is data.
const maxRead = 1 << 20

// forget drops from left the documents a text names.
func forget(left map[string]bool, from, text string) {
	for doc := range left {
		if doc == from {
			continue
		}
		if strings.Contains(text, path.Base(doc)) || namesPage(text, doc) || namesFolder(text, path.Dir(doc), path.Dir(from)) {
			delete(left, doc)
		}
	}
}

// namesPage tells whether a text names a document the way the menu of a site does: by its folder and its name, with no
// extension.
func namesPage(text, doc string) bool {
	folder := path.Base(path.Dir(doc))
	if folder == "." {
		return false
	}
	page := folder + "/" + strings.TrimSuffix(path.Base(doc), path.Ext(doc))
	_, after, ok := strings.Cut(text, page)
	return ok && (after == "" || strings.IndexByte("'\"`)#?/ \n,]", after[0]) >= 0)
}

// namesFolder tells whether a text names the folder a document is in as a whole — `docs/plans/`, `docs/plans/*.md`,
// 'plans' — so that a reader or a program finds the document there. The path of another file in it says nothing, nor
// does a file of the folder itself.
func namesFolder(text, folder, from string) bool {
	if folder == "." || folder == from {
		return false
	}
	name := path.Base(folder)
	for start := 0; ; {
		at := strings.Index(text[start:], name)
		if at < 0 {
			return false
		}
		at += start
		end := at + len(name)
		if (at == 0 || strings.IndexByte("/'\"`( ", text[at-1]) >= 0) && folderEnds(text[end:]) {
			return true
		}
		start = end
	}
}

// folderEnds tells whether a path ends after a folder's name: with a quote, or with a slash and nothing, a pattern or a
// value after it.
func folderEnds(rest string) bool {
	if rest == "" {
		return false
	}
	if strings.IndexByte("'\"`", rest[0]) >= 0 {
		return true
	}
	return rest[0] == '/' && (len(rest) == 1 || strings.IndexByte("'\"` \n)*<{$[,;:", rest[1]) >= 0)
}

// mayName tells whether a file is text that may name a document: code, a script, a config.
func mayName(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts", ".go", ".py", ".rs", ".kt", ".kts", ".swift", ".cs", ".java",
		".rb", ".php", ".sh", ".bash", ".zsh", ".ps1", ".json", ".jsonc", ".yml", ".yaml", ".toml", ".ini", ".cfg", ".conf", ".html",
		".mdx", ".mdc", ".txt", ".gradle", ".xml", ".plist", ".sql", ".prisma", ".tf", "":
		return !slices.Contains([]string{"package-lock.json", "pnpm-lock.yaml"}, path.Base(file))
	}
	return false
}
