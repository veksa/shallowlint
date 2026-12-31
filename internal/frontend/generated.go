package frontend

import (
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// dropGenerated leaves generated files out of a frontend's output, as the TypeScript build leaves them out: the
// frontend read them for resolution, but they are not the repository's own code. Each file is listed in Generated with
// its reason. What one uses is in use, as a program runs it: that stays, in LeftOutUses. A test keeps nothing in use.
func dropGenerated(output *Output, reason func(string) string, tests []string) {
	generated, seen := map[string]bool{}, map[string]bool{}
	// ownCode are the modules that keep a file.
	ownCode := map[string]bool{}
	for _, module := range output.Modules {
		for _, file := range module.Files {
			if !seen[file] {
				seen[file] = true
				if why := reason(file); why != "" {
					generated[file] = true
					output.Generated = append(output.Generated, model.Pair{Key: file, Value: why})
				}
			}
			ownCode[module.ID] = ownCode[module.ID] || !generated[file]
		}
	}
	if len(generated) == 0 {
		return
	}
	noted := map[model.LeftOutUse]bool{}
	for _, reference := range output.References {
		if !generated[reference.File] || generated[keyFile(reference.Target)] || reference.Test || slices.Contains(tests, reference.File) {
			continue
		}
		use := model.LeftOutUse{Target: reference.Target}
		if ownCode[reference.Module] {
			use.Module = reference.Module
		}
		if !noted[use] {
			noted[use] = true
			output.LeftOutUses = append(output.LeftOutUses, use)
		}
	}
	dropFiles(output, func(file string) bool { return generated[file] })
}

// dropExcluded leaves the files the config excludes out of a frontend's output. A frontend that is given the list of
// files never sees them; one that walks the projects' folders itself, as Kotlin's does, or that reads the modules a
// build file includes, knows nothing of the config. Nothing of the files stays, as if they had not been read.
func dropExcluded(output *Output, excluded func(string) bool) {
	parents := map[string]string{}
	children := map[string]int{}
	files := map[string]int{}
	for _, module := range output.Modules {
		if module.Parent != nil {
			parents[module.ID] = *module.Parent
			children[*module.Parent]++
		}
		for _, file := range module.Files {
			if excluded(file) {
				files[module.Project]++
			}
		}
	}
	for i := range output.Projects {
		output.Projects[i].Files -= files[output.Projects[i].Config]
	}
	// The folders that held nothing but excluded files go with them.
	gone := dropFiles(output, excluded)
	holds := map[string]bool{}
	for _, module := range output.Modules {
		holds[module.ID] = len(module.Files) > 0
	}
	emptied := map[string]bool{}
	for id := range gone {
		for folder, ok := parents[id]; ok; folder, ok = parents[folder] {
			// A module that is gone itself leaves its parent on its own turn, once.
			if children[folder]--; children[folder] > 0 || holds[folder] || gone[folder] {
				break
			}
			emptied[folder] = true
		}
	}
	output.Modules = keep(output.Modules, func(module model.Module) bool { return !emptied[module.ID] })
	// `file: name` and `file: specifier`.
	own := func(where string) bool {
		file, _, _ := strings.Cut(where, ": ")
		return !excluded(file)
	}
	output.UnresolvedImports = keep(output.UnresolvedImports, own)
	output.UnresolvedNames = keep(output.UnresolvedNames, own)
	output.Unparsed = keep(output.Unparsed, func(file model.Unparsed) bool { return !excluded(file.File) })
}

// dropFiles takes files out of a frontend's output: their items, the references from and to them, the imports in them
// and the modules made only of them, which it returns.
func dropFiles(output *Output, drop func(string) bool) map[string]bool {
	dropped := map[string]bool{}
	gone := map[string]bool{}
	modules := output.Modules[:0]
	for _, module := range output.Modules {
		files := module.Files[:0]
		for _, file := range module.Files {
			if dropped[file] = drop(file); !dropped[file] {
				files = append(files, file)
			}
		}
		emptied := len(files) == 0 && len(module.Files) > 0
		module.Files = files
		// Only a module its dropped files made up goes: some frontends list modules with no files of their own.
		if emptied {
			gone[module.ID] = true
			continue
		}
		modules = append(modules, module)
	}
	output.Modules = modules
	output.Items = keep(output.Items, func(item model.Item) bool { return !dropped[item.File] })
	output.References = keep(output.References, func(reference model.Reference) bool {
		return !dropped[reference.File] && !dropped[keyFile(string(reference.Target))]
	})
	output.Imports = keep(output.Imports, func(edge model.ImportEdge) bool {
		return !dropped[edge.File] && !gone[edge.From] && !gone[edge.To]
	})
	output.Tests = keep(output.Tests, func(file string) bool { return !dropped[file] })
	output.Scripts = keep(output.Scripts, func(file string) bool { return !dropped[file] })
	return gone
}

// keyFile is the file of a declaration key, `path:offset`.
func keyFile(key string) string {
	if i := strings.LastIndexByte(key, ':'); i >= 0 {
		return key[:i]
	}
	return key
}

func keep[T any](list []T, ok func(T) bool) []T {
	kept := list[:0]
	for _, value := range list {
		if ok(value) {
			kept = append(kept, value)
		}
	}
	return kept
}
