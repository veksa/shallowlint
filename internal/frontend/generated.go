package frontend

import (
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// dropGenerated leaves generated files out of a frontend's output, as the TypeScript build leaves them out: the
// frontend read them for resolution, but their items, the references from and to them, the imports in them and the
// modules made only of them are not the repository's own code. Each file is listed in Generated with its reason.
func dropGenerated(output *Output, reason func(string) string) {
	generated := map[string]bool{}
	gone := map[string]bool{}
	modules := output.Modules[:0]
	for _, module := range output.Modules {
		files := module.Files[:0]
		for _, file := range module.Files {
			if why := reason(file); why != "" {
				if !generated[file] {
					generated[file] = true
					output.Generated = append(output.Generated, model.Pair{Key: file, Value: why})
				}
				continue
			}
			files = append(files, file)
		}
		dropped := len(files) < len(module.Files)
		module.Files = files
		// Only a module its generated files made up goes: some frontends list modules with no files of their own.
		if dropped && len(files) == 0 {
			gone[module.ID] = true
			continue
		}
		modules = append(modules, module)
	}
	output.Modules = modules
	if len(generated) == 0 {
		return
	}
	output.Items = keep(output.Items, func(item model.Item) bool { return !generated[item.File] })
	output.References = keep(output.References, func(reference model.Reference) bool {
		return !generated[reference.File] && !generated[keyFile(string(reference.Target))]
	})
	output.Imports = keep(output.Imports, func(edge model.ImportEdge) bool {
		return !generated[edge.File] && !gone[edge.From] && !gone[edge.To]
	})
	output.Tests = keep(output.Tests, func(file string) bool { return !generated[file] })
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
