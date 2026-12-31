package discover

import (
	"path/filepath"
	"strings"

	"github.com/veksa/shallowlint/internal/installed"
	"github.com/veksa/shallowlint/internal/model"
)

// Missing finds the packages that the code imports, a package.json at or above it installs and no node_modules has. It
// returns a note that tells them, "" when all are there, and the source files that are read without their types.
func (w *Workspace) Missing(imports []model.ImportEdge) (note string, files []string) {
	workspaceOf := workspaces(w.packages)
	seen := map[[2]string]bool{}
	names := map[string][]string{}
	for i := range imports {
		name, isPackage := strings.CutPrefix(imports[i].To, "package:")
		if !isPackage || imports[i].Own || !sourcePattern.MatchString(imports[i].File) {
			continue
		}
		importer := nearestPackage(w.packages, parentDir(imports[i].File))
		if importer == nil || seen[[2]string{importer.Dir, name}] {
			continue
		}
		seen[[2]string{importer.Dir, name}] = true
		if by := w.installer(importer, name); by != nil && !w.hasInstalled(importer.Dir, name) {
			in := workspaceOf[by.Dir]
			names[in] = append(names[in], name)
		}
	}
	if len(names) == 0 {
		return "", nil
	}
	for _, project := range w.Projects {
		for _, file := range project.Files {
			if info := nearestPackage(w.packages, parentDir(file)); info != nil && names[workspaceOf[info.Dir]] != nil {
				files = append(files, file)
			}
		}
	}
	return "typescript: packages the code imports are not installed (" + installed.List(names) + "): install them to check what depends on their types", files
}

// installer is the nearest package, from the importing one upwards, that installs the named one; nil when none does.
func (w *Workspace) installer(from *PackageInfo, name string) *PackageInfo {
	for info := from; info != nil; info = nearestPackage(w.packages, parentDir(info.Dir)) {
		if info.installs(name) {
			return info
		}
		if info.Dir == "" {
			break
		}
	}
	return nil
}

// hasInstalled: a node_modules in dir, or above it, has the package. Yarn's Plug'n'Play keeps them where only Node finds
// them.
func (w *Workspace) hasInstalled(dir, name string) bool {
	for at := filepath.Join(w.Root, dir); ; at = filepath.Dir(at) {
		if exists(filepath.Join(at, "node_modules", name)) || exists(filepath.Join(at, ".pnp.cjs")) {
			return true
		}
		if at == filepath.Dir(at) {
			return false
		}
	}
}
