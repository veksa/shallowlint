package gate

import (
	"os"
	"path/filepath"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/ratchet"
)

// settings is what only a person decides: the config as it is written, and the findings the baseline lets in.
type settings struct {
	// config is where it is written and what it says, not the defaults: a new version of shallowlint that changes those
	// does not move the gate a person set. "" when it cannot be read.
	config   string
	baseline *ratchet.Baseline
}

func settingsIn(folder string) settings {
	var found settings
	if loaded, err := config.Load(folder); err == nil {
		if text, err := jsjson.Marshal([]any{loaded.Source, loaded.Own}); err == nil {
			found.config = string(text)
		}
	}
	found.baseline, _ = ratchet.ReadBaseline(filepath.Join(folder, ratchet.BaselineFile))
	return found
}

// settingsAt are the settings of a folder at a revision.
func settingsAt(folder, rev string) (settings, error) {
	copied, err := os.MkdirTemp("", "shallowlint-")
	if err != nil {
		return settings{}, err
	}
	defer os.RemoveAll(copied)
	for _, name := range append([]string{ratchet.BaselineFile}, config.Files...) {
		data, err := git.Call{Folder: folder}.Run("show", rev+":./"+name)
		if err != nil {
			// There was none.
			continue
		}
		if err := os.WriteFile(filepath.Join(copied, name), data, 0o600); err != nil {
			return settings{}, err
		}
	}
	return settingsIn(copied), nil
}

// loosened says how the settings let in more than they did before; "" when they do not. let is what the baseline has
// let in since. Taking findings out of the baseline is no loosening: `--shrink` is for agents too.
func loosened(before, after settings) (how string, let *ratchet.Baseline) {
	let = ratchet.NewBaseline()
	switch {
	case before.baseline != nil && after.baseline == nil:
		how = "deleted " + ratchet.BaselineFile
	case after.baseline != nil:
		let = after.baseline.Beyond(before.baseline)
		if let.Len() > 0 {
			how = "added findings to " + ratchet.BaselineFile
		}
	}
	if before.config != after.config {
		if how != "" {
			how = " and " + how
		}
		how = "changed the shallowlint config" + how
	}
	return how, let
}
