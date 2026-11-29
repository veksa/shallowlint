package ratchet

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/rules"
)

// maxDepth is how deep to look for `node_modules` folders of workspace packages.
const maxDepth = 4

// Analyse returns the findings of the same folder in another checkout.
type Analyse func(folder string) ([]rules.Finding, error)

func git(cwd string, args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = cwd
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		message := jsjson.Trim(stderr.String())
		if message == "" {
			if errors.Is(err, exec.ErrNotFound) {
				message = "spawnSync git ENOENT"
			} else {
				message = "Command failed: git " + strings.Join(args, " ")
			}
		}
		return "", fail("git %s: %s", strings.Join(args, " "), message)
	}
	return jsjson.Trim(stdout.String()), nil
}

// FindingsAt is `--base <rev>`: the findings of a git revision, to compare against without a committed baseline —
// "did this change make it worse?". The revision is checked out into a temporary worktree under
// `.git/shallowlint/`, with the current checkout's `node_modules` linked in so packages resolve, and removed after
// the run. Its findings are cached by commit, config and version.
//
// It runs analyse on the same folder as root at revision rev. settings is everything else the findings depend on
// (the config), for the cache key, written as JSON.stringify writes it; version is the shallowlint version.
func FindingsAt(root, rev string, settings any, version string, analyse Analyse) (findings []rules.Finding, err error) {
	top, err := git(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	// git prints real paths: `/tmp` is `/private/tmp` on macOS.
	real, err := filepath.EvalSymlinks(resolve(root))
	if err != nil {
		return nil, err
	}
	prefix := relative(top, real)
	sha, err := git(root, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		return nil, fail("no such revision: %s", rev)
	}
	commonDir, err := git(root, "rev-parse", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(resolve(root), commonDir)
	}
	store := filepath.Join(commonDir, "shallowlint")
	if err := os.MkdirAll(store, 0o777); err != nil {
		return nil, err
	}

	key, err := jsjson.Marshal([]any{version, prefix, settings})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(key)
	id := hex.EncodeToString(sum[:])[:16]
	cached := filepath.Join(store, sha+"-"+id+".json")
	if data, err := os.ReadFile(cached); err == nil {
		var stored []rules.Finding
		if json.Unmarshal(data, &stored) == nil {
			if stored == nil {
				stored = []rules.Finding{}
			}
			return stored, nil
		}
		// A torn write: run again.
	}

	tree := filepath.Join(store, "tree-"+sha[:min(12, len(sha))]+"-"+strconv.Itoa(os.Getpid()))
	if _, err := git(top, "worktree", "add", "--detach", "--quiet", tree, sha); err != nil {
		return nil, err
	}
	var links []string
	defer func() {
		// A failure while cleaning up replaces the run's result, as a throw in a JavaScript `finally` does.
		for _, link := range links {
			if removeErr := os.Remove(link); removeErr != nil {
				findings, err = nil, removeErr
				return
			}
		}
		if _, removeErr := git(top, "worktree", "remove", tree); removeErr != nil {
			// Build output of the run left untracked files: it is our own worktree.
			if _, forceErr := git(top, "worktree", "remove", "--force", tree); forceErr != nil {
				findings, err = nil, forceErr
				return
			}
		}
		if _, statErr := os.Stat(tree); statErr == nil {
			_ = os.RemoveAll(tree)
		}
	}()
	if err := linkDependencies(top, tree, 0, &links); err != nil {
		return nil, err
	}
	findings, err = analyse(filepath.Join(tree, prefix))
	if err != nil {
		return nil, err
	}
	if findings == nil {
		findings = []rules.Finding{}
	}
	data, err := jsjson.Marshal(findings)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(cached, data, 0o666); err != nil {
		return nil, err
	}
	return findings, nil
}

// linkDependencies links every `node_modules` of the checkout into the same place in the worktree.
func linkDependencies(from, to string, depth int, links *[]string) error {
	if _, err := os.Stat(to); err != nil {
		return nil
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		source := filepath.Join(from, entry.Name())
		target := filepath.Join(to, entry.Name())
		if entry.Name() == "node_modules" {
			_, statErr := os.Stat(target)
			if statErr != nil && !isLink(target) {
				if err := os.Symlink(source, target); err != nil {
					return err
				}
				*links = append(*links, target)
			}
		} else if depth < maxDepth {
			if err := linkDependencies(source, target, depth+1, links); err != nil {
				return err
			}
		}
	}
	return nil
}

func isLink(file string) bool {
	info, err := os.Lstat(file)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
