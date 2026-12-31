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
// "did this change make it worse?". The revision is checked out into a temporary worktree under
// `.git/shallowlint/`, with the packages of the current checkout's `node_modules` linked in so imports resolve, and
// removed after the run. Its findings are remembered.
//
// It runs analyse on the same folder as root at revision rev. settings is everything else the findings depend on
// (the config), written as JSON.stringify writes it; version is the shallowlint version.
func FindingsAt(root, rev string, settings any, version string, analyse Analyse) (found Found, err error) {
	place, err := placeOf(root)
	if err != nil {
		return Found{}, err
	}
	sha, err := run(root, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		return Found{}, fail("no such revision: %s", rev)
	}
	packages, err := packageFolders(place.top)
	if err != nil {
		return Found{}, err
	}
	seen, err := place.memory(sha, packages, settings, version)
	if err != nil {
		return Found{}, err
	}
	if found, ok := seen.recall(); ok {
		return found, nil
	}

	tree := filepath.Join(place.store, "tree-"+sha[:min(12, len(sha))]+"-"+strconv.Itoa(os.Getpid()))
	if _, err := run(place.top, "worktree", "add", "--detach", "--quiet", tree, sha); err != nil {
		return Found{}, err
	}
	var linked []string
	defer func() {
		// A failure while cleaning up replaces the run's result, as a throw in a JavaScript `finally` does.
		for _, folder := range linked {
			if removeErr := os.RemoveAll(folder); removeErr != nil {
				found, err = Found{}, removeErr
				return
			}
		}
		if _, removeErr := run(place.top, "worktree", "remove", tree); removeErr != nil {
			// Build output of the run left untracked files: it is our own worktree.
			if _, forceErr := run(place.top, "worktree", "remove", "--force", tree); forceErr != nil {
				found, err = Found{}, forceErr
				return
			}
		}
		if _, statErr := os.Stat(tree); statErr == nil {
			_ = os.RemoveAll(tree)
		}
	}()
	for _, folder := range packages {
		if !exists(filepath.Join(tree, filepath.Dir(folder))) || exists(filepath.Join(tree, folder)) {
			continue
		}
		linked = append(linked, filepath.Join(tree, folder))
		if err := linkPackages(place.top, tree, folder); err != nil {
			return Found{}, err
		}
	}
	found, err = analyse(filepath.Join(tree, place.prefix))
	if err != nil {
		return Found{}, err
	}
	return found, seen.keep(found)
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
		if strings.HasPrefix(variable, "SHALLOWLINT_") {
			frontends = append(frontends, variable)
		}
	}
	slices.Sort(frontends)
	key, err := jsjson.Marshal([]any{version, p.prefix, settings, frontends, installed(p.top, packages)})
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
