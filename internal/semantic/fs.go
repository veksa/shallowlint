package semantic

import (
	"encoding/json"
	"strings"
	"sync"

	"github.com/microsoft/typescript-go/shim/vfs"

	"github.com/veksa/shallowlint/internal/discover"
)

// overlay is the disk as the programs see it. It serves the texts the build has read, and links the repository's own
// packages into the node_modules they belong in where nothing links them: an import of a workspace package that is not
// installed then resolves into the package's folder, as the reference's fallback does.
// The linked package.json loses its exports map: the reference resolves the folder as a path, by types and main.
type overlay struct {
	vfs.FS
	root string
	// links: the node_modules path of each unlinked package → its folder.
	links map[string]string
	// scopes: virtual folders on the way to a link (node_modules, node_modules/@scope).
	scopes map[string]bool

	mu    sync.Mutex
	texts map[string]string
}

func newOverlay(base vfs.FS, root string, packages []discover.PackageFolder, texts map[string]string) *overlay {
	o := &overlay{FS: base, root: root, links: map[string]string{}, scopes: map[string]bool{}, texts: map[string]string{}}
	for file, text := range texts {
		o.texts[root+"/"+file] = text
	}
	for _, pkg := range packages {
		link := strings.TrimSuffix(root+"/"+pkg.In, "/") + "/node_modules/" + pkg.Name
		if base.FileExists(link) || base.DirectoryExists(link) {
			continue
		}
		o.links[link] = root + "/" + pkg.Dir
		for dir := link; ; {
			slash := strings.LastIndexByte(dir, '/')
			dir = dir[:slash]
			if len(dir) <= len(root) {
				break
			}
			if !base.DirectoryExists(dir) {
				o.scopes[dir] = true
			}
		}
	}
	return o
}

// target maps a path under a link to the package's folder.
func (o *overlay) target(p string) (string, bool) {
	if len(o.links) == 0 {
		return p, false
	}
	for from := 0; ; {
		at := strings.Index(p[from:], "/node_modules/")
		if at < 0 {
			return p, false
		}
		from += at + len("/node_modules/")
		end := from + len(discover.PackageName(p[from:]))
		if dir, ok := o.links[p[:end]]; ok {
			return dir + p[end:], true
		}
	}
}

func (o *overlay) FileExists(p string) bool {
	if _, ok := o.text(p, false); ok {
		return true
	}
	mapped, _ := o.target(p)
	return o.FS.FileExists(mapped)
}

func (o *overlay) text(p string, take bool) (string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	text, ok := o.texts[p]
	if ok && take {
		// Taken, not kept: from here the source file holds it.
		delete(o.texts, p)
	}
	return text, ok
}

func (o *overlay) ReadFile(p string) (string, bool) {
	if text, ok := o.text(p, true); ok {
		return text, true
	}
	mapped, linked := o.target(p)
	text, ok := o.FS.ReadFile(mapped)
	if ok && linked && strings.HasSuffix(p, "/package.json") {
		if _, isLink := o.links[strings.TrimSuffix(p, "/package.json")]; isLink {
			text = withoutExports(text)
		}
	}
	return text, ok
}

func withoutExports(text string) string {
	var manifest map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &manifest) != nil {
		return text
	}
	if _, ok := manifest["exports"]; !ok {
		return text
	}
	delete(manifest, "exports")
	out, err := json.Marshal(manifest)
	if err != nil {
		return text
	}
	return string(out)
}

func (o *overlay) DirectoryExists(p string) bool {
	if o.scopes[p] {
		return true
	}
	mapped, _ := o.target(p)
	return o.FS.DirectoryExists(mapped)
}

func (o *overlay) GetAccessibleEntries(p string) vfs.Entries {
	mapped, _ := o.target(p)
	return o.FS.GetAccessibleEntries(mapped)
}

func (o *overlay) Stat(p string) vfs.FileInfo {
	mapped, _ := o.target(p)
	return o.FS.Stat(mapped)
}

func (o *overlay) Realpath(p string) string {
	mapped, _ := o.target(p)
	return o.FS.Realpath(mapped)
}
