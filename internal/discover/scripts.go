package discover

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/tsoptions"

	"github.com/veksa/shallowlint/internal/syntax"
	"github.com/veksa/shallowlint/internal/textorder"
)

// scriptOptions are the compiler options a script outside every tsconfig is read with: what tsx, ts-node, bun, deno
// and vite-node take with no config — modern modules resolved the bundler's way, JavaScript and `.ts` extensions in
// imports allowed.
func scriptOptions() map[string]any {
	return map[string]any{
		"target": "esnext", "module": "esnext", "moduleResolution": "bundler", "jsx": "react-jsx", "allowJs": true,
		"allowImportingTsExtensions": true, "resolveJsonModule": true, "esModuleInterop": true, "noEmit": true,
		"skipLibCheck": true,
	}
}

// scriptProjects reads the files that need options of their own: the scripts a package.json runs that no project's
// folder holds (`tsx scripts/gen.ts` in a folder with no tsconfig) and the rest of what adoptOrphans leaves, with the
// files they import by a relative path that no project has either. Each package's files make one project, named by its
// package.json and read with scriptOptions; what they import from a project's files stays that project's and only
// counts as used.
func scriptProjects(repository RepositoryFiles, homeless []string, orphan func(string) bool, loose *looseFiles,
	projects []*Project, packages map[string]*PackageInfo, generated map[string]string, host *configHost) []*Project {
	if len(homeless) == 0 {
		return nil
	}
	taken := map[string]bool{}
	for _, project := range projects {
		for _, file := range project.Files {
			taken[file] = true
		}
	}
	group := map[string]string{}
	queue := slices.Clone(homeless)
	for _, file := range homeless {
		group[file] = loose.packageOf(file)
	}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		text, err := os.ReadFile(filepath.Join(repository.Root, filepath.FromSlash(file)))
		if err != nil {
			continue
		}
		for _, imported := range syntax.ReadFacts(file, string(text)).Imports {
			target := resolveRelative(file, imported.Specifier, loose.known)
			if _, seen := group[target]; target == "" || seen || taken[target] || declaration.MatchString(target) ||
				!orphan(target) {
				continue
			}
			group[target] = group[file]
			queue = append(queue, target)
		}
	}
	files := make([]string, 0, len(group))
	for file := range group {
		files = append(files, file)
	}
	for file := range MarkedGenerated(repository, files) {
		generated[file] = "linguist-generated"
		delete(group, file)
	}
	byDir := map[string][]string{}
	for file, dir := range group {
		byDir[dir] = append(byDir[dir], file)
	}
	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}
	slices.SortFunc(dirs, textorder.Compare)
	var result []*Project
	for _, dir := range dirs {
		owned := byDir[dir]
		slices.SortFunc(owned, textorder.CodeUnits)
		config := path.Join(dir, "package.json")
		configPath := filepath.Join(repository.Root, filepath.FromSlash(config))
		var programFiles []string
		for _, file := range owned {
			programFiles = append(programFiles, filepath.Join(repository.Root, filepath.FromSlash(file)))
		}
		base := filepath.Join(repository.Root, filepath.FromSlash(dir))
		parsed := tsoptions.ParseJsonConfigFileContent(map[string]any{"compilerOptions": scriptOptions(), "files": []any{}},
			host, base, nil, configPath, nil, nil).WithFileNames(programFiles)
		var diagnostics []string
		for _, diagnostic := range parsed.Errors {
			if diagnostic.Code() != 18002 { // The empty `files` list: the files are set right after.
				diagnostics = append(diagnostics, DiagnosticText(diagnostic))
			}
		}
		result = append(result, &Project{
			Config:       config,
			ConfigPath:   configPath,
			Dir:          dir,
			Parsed:       parsed,
			programFiles: programFiles,
			Files:        owned,
			Package:      packages[dir],
			Presets:      []string{},
			Platforms:    []Platform{""},
			Diagnostics:  diagnostics,
		})
	}
	return result
}

// resolveRelative is the repository file a relative import names, by the extensions and index files tsx and bundlers
// try; a `.js` specifier names its `.ts` source. "" for a package or a path outside the repository.
func resolveRelative(from, specifier string, known map[string]bool) string {
	if !strings.HasPrefix(specifier, "./") && !strings.HasPrefix(specifier, "../") {
		return ""
	}
	target := path.Clean(path.Join(path.Dir(from), specifier))
	if strings.HasPrefix(target, "../") || target == ".." {
		return ""
	}
	return sourceAt(target, known)
}

// sourceAt is the repository file a path names, with its extension or without.
func sourceAt(target string, known map[string]bool) string {
	if known[target] && sourcePattern.MatchString(target) {
		return target
	}
	stem := target
	if ext := path.Ext(target); ext == ".js" || ext == ".jsx" || ext == ".mjs" || ext == ".cjs" {
		stem = strings.TrimSuffix(target, ext)
	}
	for _, form := range []string{stem, stem + "/index"} {
		for _, ext := range sourceExtensions {
			if known[form+ext] {
				return form + ext
			}
		}
	}
	return ""
}

var sourceExtensions = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}
