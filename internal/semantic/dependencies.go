package semantic

import (
	"maps"
	"path"
	"path/filepath"
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/module"
	"github.com/microsoft/typescript-go/shim/vfs"
)

// Dependencies are the paths whose text can change what file means on this platform, relative to the root, sorted: the
// files it imports, and what those depend on in turn unless they have such a list of their own, as listed tells. For an
// import that leads nowhere they are the paths it was looked for at, those of folders with a slash at the end.
func (p *Project) Dependencies(file string, listed func(file string) bool) []string {
	found := map[string]bool{}
	for queue := []string{file}; len(queue) > 0; {
		next := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, dependency := range p.imported(next) {
			if dependency == "" || dependency == file || found[dependency] {
				continue
			}
			found[dependency] = true
			if !listed(dependency) {
				queue = append(queue, dependency)
				for _, manifest := range p.manifestsOf(dependency) {
					found[manifest] = true
				}
			}
		}
	}
	return slices.SortedFunc(maps.Keys(found), codeUnits)
}

// manifestsOf are the package.json that tells how a file is found and read, and the paths of nearer ones there may be.
func (p *Project) manifestsOf(file string) (manifests []string) {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		manifest := path.Join(dir, "package.json")
		manifests = append(manifests, manifest)
		if dir == "." || path.Base(dir) == ".." || p.host.FS().FileExists(p.workspace.root+"/"+manifest) {
			return manifests
		}
	}
}

// imported are the Dependencies of a file alone, "" for each that is in a package.
func (p *Project) imported(file string) []string {
	if known, ok := p.imports[file]; ok {
		return known
	}
	var found []string
	defer func() { p.imports[file] = found }()
	sourceFile := p.sourceFile(file)
	if sourceFile == nil {
		return found
	}
	add := func(fileName string) { found = append(found, p.fileOf(fileName)) }
	literals := slices.Clone(sourceFile.Imports())
	for _, augmentation := range sourceFile.ModuleAugmentations {
		if ast.IsStringLiteralLike(augmentation) {
			literals = append(literals, augmentation)
		}
	}
	for _, literal := range literals {
		mode := p.program.GetModeForUsageLocation(sourceFile, literal)
		if resolved := p.program.GetResolvedModule(sourceFile, literal.Text(), mode); resolved.IsResolved() {
			add(resolved.ResolvedFileName)
		} else if !isAsset(literal.Text()) {
			found = append(found, p.lookedFor(literal.Text(), sourceFile.FileName(), mode)...)
		}
	}
	for _, literal := range p.requires(file) {
		if resolved := p.requiredFile(literal); resolved != "" {
			add(resolved)
		} else if !isAsset(literal.Text()) {
			found = append(found, p.lookedFor(literal.Text(), sourceFile.FileName(), p.program.GetModeForUsageLocation(sourceFile, literal))...)
		}
	}
	for _, reference := range sourceFile.ReferencedFiles {
		referenced := filepath.Join(filepath.Dir(sourceFile.FileName()), reference.FileName)
		if in := p.program.GetSourceFile(referenced); in != nil {
			add(in.FileName())
		} else {
			add(referenced)
		}
	}
	return found
}

// lookedFor is the file an import leads to, or, when it leads nowhere, the paths where it would be found.
func (p *Project) lookedFor(specifier, containingFile string, mode core.ResolutionMode) (paths []string) {
	defer func() { _ = recover() }()
	missing := &missing{FS: p.host.FS()}
	resolver := module.NewResolver(lookup{missing, p.workspace.cwd}, p.options, "", "", nil)
	if resolved, _ := resolver.ResolveModuleName(specifier, containingFile, mode, nil); resolved.IsResolved() {
		return []string{p.fileOf(resolved.ResolvedFileName)}
	}
	for _, name := range missing.files {
		paths = append(paths, p.fileOf(name))
	}
	for _, name := range missing.folders {
		if folder := p.fileOf(name); folder != "" {
			paths = append(paths, folder+"/")
		}
	}
	return paths
}

// missing is the disk that notes what was asked for and is not there.
type missing struct {
	vfs.FS
	files, folders []string
}

func (m *missing) FileExists(name string) bool {
	there := m.FS.FileExists(name)
	if !there {
		m.files = append(m.files, name)
	}
	return there
}

func (m *missing) DirectoryExists(name string) bool {
	there := m.FS.DirectoryExists(name)
	if !there {
		m.folders = append(m.folders, name)
	}
	return there
}

// lookup is all a resolver asks of its host.
type lookup struct {
	fs  vfs.FS
	cwd string
}

func (l lookup) FS() vfs.FS                  { return l.fs }
func (l lookup) GetCurrentDirectory() string { return l.cwd }
