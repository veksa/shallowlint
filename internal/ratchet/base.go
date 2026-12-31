package ratchet

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/installed"
	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/rules"
)

// Found is what a check of a folder finds.
type Found struct {
	Findings []rules.Finding `json:"findings"`
	// Unparsed are the files with a syntax error, their Names left out: nothing in them is checked, so Findings has none
	// of theirs.
	Unparsed []model.Unparsed `json:"unparsed,omitempty"`
	// Outside are the files no project has that the code reads, relative to the folder.
	Outside []string `json:"outside,omitempty"`
	// Unread are the source files Findings may lack something of: those of a language whose frontend is not installed,
	// and those that import packages that are not.
	Unread []string `json:"unread,omitempty"`
}

// Analyse checks the same folder in another checkout.
type Analyse func(folder string) (Found, error)

// run is git in a folder, its failure the ratchet's.
func run(folder string, args ...string) (string, error) {
	line, err := git.Line(folder, args...)
	if err != nil {
		return "", fail("%s", err)
	}
	return line, nil
}

// FindingsAt is `--base <rev>`: the findings of a git revision, to compare against without a committed baseline —
// "did this change make it worse?". They are remembered.
//
// It runs analyse on the same folder as root at revision rev. outside are the files no project has that the code reads
// now: those git ignores were made by a generator, and the revision gets them as they are. settings is everything else
// the findings depend on (the config), written as JSON.stringify writes it; version is the shallowlint version.
func FindingsAt(root, rev string, outside []string, settings any, version string, analyse Analyse) (Found, error) {
	place, err := placeOf(root)
	if err != nil {
		return Found{}, err
	}
	sha, err := commitOf(root, rev)
	if err != nil {
		return Found{}, err
	}
	packages, err := packageFolders(place.top)
	if err != nil {
		return Found{}, err
	}
	made, err := place.madeOf(outside)
	if err != nil {
		return Found{}, err
	}
	seen, err := place.memory(sha, packages, settings, version)
	if err != nil {
		return Found{}, err
	}
	// Found without something a generator has made since, it is not what this check finds: types were not known.
	if found, ok := seen.recall(); ok && !slices.ContainsFunc(made.files, func(file string) bool { return !slices.Contains(found.Outside, file) }) {
		return found, nil
	}
	var found Found
	err = place.checkedOut(sha, packages, made, func(folder string) error {
		var err error
		found, err = analyse(folder)
		return err
	})
	if err != nil {
		return Found{}, err
	}
	found.Outside = slices.Compact(slices.Sorted(slices.Values(slices.Concat(found.Outside, made.files))))
	return found, seen.keep(found)
}

// AtVariable is `--at` for a git hook that runs shallowlint among other checks.
const AtVariable = "SHALLOWLINT_AT"

// At is `--at <rev>`: it runs work on the folder as it is at a git revision. That is the folder itself when its files are
// those of the revision, otherwise the same folder of a checkout, removed after. outside is that of FindingsAt.
func At(root, rev string, outside []string, work func(folder string) error) error {
	place, err := placeOf(root)
	if err != nil {
		return err
	}
	sha, err := commitOf(root, rev)
	if err != nil {
		return err
	}
	now, err := Snapshot(root)
	if err != nil {
		return err
	}
	if same, err := SameFiles(root, sha, now); err != nil {
		return err
	} else if same {
		return work(root)
	}
	packages, err := packageFolders(place.top)
	if err != nil {
		return err
	}
	made, err := place.madeOf(outside)
	if err != nil {
		return err
	}
	return place.checkedOut(sha, packages, made, func(folder string) error {
		if !exists(folder) {
			return fail("no %s at %s", place.prefix, rev)
		}
		return work(folder)
	})
}

// Has tells whether the repository of a folder has a revision.
func Has(root, rev string) bool {
	_, err := commitOf(root, rev)
	return err == nil
}

func commitOf(root, rev string) (string, error) {
	sha, err := run(root, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		return "", fail("no such revision: %s", rev)
	}
	return sha, nil
}

// checkedOut runs work on the folder as it was at a commit: in a temporary worktree under `.git/shallowlint/`, with the
// packages of the current checkout's `node_modules` linked in and what generators made copied, so that imports resolve,
// and removed after the run.
func (p place) checkedOut(sha string, packages []string, made made, work func(folder string) error) (err error) {
	p.sweep()
	if err := os.MkdirAll(p.store, 0o777); err != nil {
		return err
	}
	tree, err := os.MkdirTemp(p.store, treePrefix+sha[:min(12, len(sha))]+"-")
	if err != nil {
		return err
	}
	if _, err := run(p.top, "worktree", "add", "--detach", "--quiet", tree, sha); err != nil {
		_ = os.Remove(tree)
		return err
	}
	var linked []string
	defer func() {
		// A failure while cleaning up replaces the run's result, as a throw in a JavaScript `finally` does.
		for _, folder := range linked {
			if removeErr := os.RemoveAll(folder); removeErr != nil {
				err = removeErr
				return
			}
		}
		if removeErr := p.removeTree(tree); removeErr != nil {
			err = removeErr
		}
	}()
	for _, folder := range packages {
		if !exists(filepath.Join(tree, filepath.Dir(folder))) || exists(filepath.Join(tree, folder)) {
			continue
		}
		linked = append(linked, filepath.Join(tree, folder))
		if err := linkPackages(p.top, tree, folder); err != nil {
			return err
		}
	}
	folder := filepath.Join(tree, p.prefix)
	if err := made.copyTo(folder); err != nil {
		return err
	}
	return work(folder)
}

const (
	treePrefix = "tree-"
	// abandoned is the age of a worktree nobody works in: no run takes that long, so the one that made it was killed.
	abandoned = time.Hour
)

// removeTree removes a worktree of our own, with the build output a run may have left in it.
func (p place) removeTree(tree string) error {
	if _, err := run(p.top, "worktree", "remove", tree); err != nil {
		if _, err := run(p.top, "worktree", "remove", "--force", tree); err != nil {
			return err
		}
	}
	return os.RemoveAll(tree)
}

// sweep removes the worktrees of runs that were killed.
func (p place) sweep() {
	entries, _ := os.ReadDir(p.store)
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && entry.IsDir() && strings.HasPrefix(entry.Name(), treePrefix) && time.Since(info.ModTime()) > abandoned {
			_ = p.removeTree(filepath.Join(p.store, entry.Name()))
		}
	}
}

// FindingsNow are the findings of a folder as it is, when now is a commit of the same files: remembered from the last
// check of these files, or what analyse finds. settings and version are those of FindingsAt.
func FindingsNow(root, now string, settings any, version string, analyse func() (Found, error)) (Found, error) {
	place, err := placeOf(root)
	if err != nil {
		return Found{}, err
	}
	packages, err := packageFolders(place.top)
	if err != nil {
		return Found{}, err
	}
	seen, err := place.memory(now, packages, settings, version)
	if err != nil {
		return Found{}, err
	}
	if found, ok := seen.recall(); ok {
		return found, nil
	}
	found, err := analyse()
	if err != nil {
		return Found{}, err
	}
	after, err := Snapshot(root)
	if err != nil {
		return Found{}, err
	}
	// Files changed in the meantime: the findings are not those of now.
	if same, err := SameFiles(root, now, after); err != nil || !same {
		return found, err
	}
	return found, seen.keep(found)
}

// place is a folder of a checkout: where the checkout is, the folder's path in it, and where shallowlint keeps its own
// things in the repository.
type place struct{ top, prefix, store string }

func placeOf(root string) (place, error) {
	top, err := run(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return place{}, err
	}
	// git writes slashes on Windows too.
	top = filepath.FromSlash(top)
	// git prints real paths: `/tmp` is `/private/tmp` on macOS.
	real, err := filepath.EvalSymlinks(resolve(root))
	if err != nil {
		return place{}, err
	}
	commonDir, err := run(root, "rev-parse", "--git-common-dir")
	if err != nil {
		return place{}, err
	}
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(resolve(root), commonDir)
	}
	return place{top: top, prefix: relative(top, real), store: filepath.Join(commonDir, "shallowlint")}, nil
}

// maxRemembered is how many sets of findings a repository keeps.
const maxRemembered = 40

// memory is the file that keeps the findings of a folder at a revision.
type memory struct{ file string }

// memory names the file by everything the findings depend on: the files themselves, the folder, the config, shallowlint
// and its frontends, and the installed packages, without which types are not known.
func (p place) memory(rev string, packages []string, settings any, version string) (memory, error) {
	tree, err := run(p.top, "rev-parse", "--verify", rev+"^{tree}")
	if err != nil {
		return memory{}, err
	}
	var frontends []string
	for _, variable := range os.Environ() {
		if strings.HasPrefix(variable, "SHALLOWLINT_") && !strings.HasPrefix(variable, AtVariable+"=") {
			frontends = append(frontends, variable)
		}
	}
	slices.Sort(frontends)
	key, err := jsjson.Marshal([]any{version, p.prefix, settings, frontends, installed.Packages(p.top, packages)})
	if err != nil {
		return memory{}, err
	}
	sum := sha256.Sum256(key)
	return memory{filepath.Join(p.store, tree+"-"+hex.EncodeToString(sum[:])[:16]+".json")}, nil
}

func (m memory) recall() (Found, bool) {
	data, err := os.ReadFile(m.file)
	if err != nil {
		return Found{}, false
	}
	var found Found
	if json.Unmarshal(data, &found) != nil {
		return Found{}, false
	}
	now := time.Now()
	_ = os.Chtimes(m.file, now, now)
	return found, true
}

// keep writes what was found and forgets what was not asked for longest.
func (m memory) keep(found Found) error {
	data, err := jsjson.Marshal(found)
	if err != nil {
		return err
	}
	store := filepath.Dir(m.file)
	if err := os.MkdirAll(store, 0o777); err != nil {
		return err
	}
	// Written aside, then moved: another check of the same repository never reads half a file.
	partial := m.file + "." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(partial, data, 0o666); err != nil {
		return err
	}
	if err := os.Rename(partial, m.file); err != nil {
		return err
	}
	entries, err := os.ReadDir(store)
	if err != nil {
		return err
	}
	type remembered struct {
		file string
		used time.Time
	}
	var all []remembered
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() && isMemory(entry.Name()) {
			all = append(all, remembered{filepath.Join(store, entry.Name()), info.ModTime()})
		}
	}
	slices.SortFunc(all, func(a, b remembered) int { return b.used.Compare(a.used) })
	for _, old := range all[min(len(all), maxRemembered):] {
		_ = os.Remove(old.file)
	}
	return nil
}

// isMemory tells the files of remembered findings from what else is kept beside them: `<tree or commit>-<hash>.json`.
func isMemory(name string) bool {
	stem, ok := strings.CutSuffix(name, ".json")
	object, hash, found := strings.Cut(stem, "-")
	return ok && found && len(hash) == 16 && len(object) >= 40 && strings.Trim(object+hash, "0123456789abcdef") == ""
}
