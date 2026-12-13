package rules

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// modeKeys are the variables that tell which build or mode runs: code everywhere checks them, by design.
var modeKeys = map[string]bool{"NODE_ENV": true, "DEV": true, "PROD": true, "MODE": true, "SSR": true, "CI": true,
	"DEBUG": true}

// systemKeys are variables the operating system or a shell sets for every program: a program reads them where it
// needs a path, not as its own configuration.
var systemKeys = map[string]bool{"PATH": true, "HOME": true, "USER": true, "USERNAME": true, "USERPROFILE": true,
	"LOCALAPPDATA": true, "APPDATA": true, "PROGRAMDATA": true, "PROGRAMFILES": true, "SYSTEMROOT": true,
	"WINDIR": true, "TMPDIR": true, "TEMP": true, "TMP": true, "SHELL": true, "PWD": true, "LANG": true,
	"LC_ALL": true, "TERM": true, "HOSTNAME": true, "XDG_CONFIG_HOME": true, "XDG_DATA_HOME": true,
	"XDG_CACHE_HOME": true, "XDG_RUNTIME_DIR": true, "XDG_STATE_HOME": true}

// envTooling matches the files that set up a build rather than run in the program: scripts, build and tool configs.
var envTooling = regexp.MustCompile(`(?i)(?:^|/)[._]?(?:scripts?|tools?|webpack|build|github)/|` +
	`(?:^|/)[^/]*\.config\.[^/]+$|(?:^|/)(?:webpack|vite|rollup|metro|babel|jest|vitest|playwright|next|nuxt|` +
	`tsup|esbuild|eslint|app|expo)\.config$`)

// scatteredEnv reports an environment variable read in several modules of one package root: each read is a second
// place to rename and to give a default. Reads that fall back to different defaults are reported from two modules up,
// as they disagree on what an unset variable means; reads that agree, from minModules (3).
func scatteredEnv(c *context) []Finding {
	share := newSharing(c.model.PackageRoots)
	minModules := max(c.config.Rules.ScatteredEnv.MinModules, 2)
	type group struct {
		root, key, language string
	}
	reads := map[group][]model.EnvRead{}
	var order []group
	for _, read := range c.model.Envs {
		if c.facts.isTest(read.File) || c.testHelper(read.Module) || helperPath.MatchString(read.File) ||
			envTooling.MatchString(read.File) || envTooling.MatchString(strings.TrimSuffix(read.File, path.Ext(read.File))) ||
			modeKeys[read.Key] && !read.HasFallback && !read.Write || systemKeys[strings.ToUpper(read.Key)] {
			continue
		}
		g := group{share.rootOf(read.File), read.Key, clones.Language(read.File)}
		if reads[g] == nil {
			order = append(order, g)
		}
		reads[g] = append(reads[g], read)
	}
	var findings []Finding
	for _, g := range order {
		list := reads[g]
		modules := map[string]bool{}
		owner := ""
		defaults := map[string][]string{}
		for _, read := range list {
			modules[read.Module] = true
			if read.Write && (owner == "" || textorder.Compare(read.Module, owner) < 0) {
				owner = read.Module
			}
			if read.HasFallback && !strings.HasPrefix(read.Fallback, "(") {
				defaults[read.Fallback] = append(defaults[read.Fallback], read.Module)
			}
		}
		readers := map[string]bool{}
		for module := range modules {
			if module != owner {
				readers[module] = true
			}
		}
		disagree := len(defaults) >= 2
		if disagree && len(modules) < 2 || !disagree && len(readers) < minModules {
			continue
		}
		findings = append(findings, scatteredFinding(g.root, g.key, list, owner, defaults, disagree))
	}
	return findings
}

func scatteredFinding(root, key string, reads []model.EnvRead, owner string, defaults map[string][]string, disagree bool) Finding {
	slices.SortFunc(reads, func(a, b model.EnvRead) int {
		return cmp.Or(textorder.Compare(a.File, b.File), a.Line-b.Line, a.Column-b.Column)
	})
	anchor := reads[0]
	for _, read := range reads {
		if read.Module == owner && read.Write {
			anchor = read
			break
		}
	}
	modules := map[string]bool{}
	var notes []Note
	for _, read := range reads {
		modules[read.Module] = true
		if read == anchor {
			continue
		}
		what := "reads it"
		switch {
		case read.Write:
			what = "sets it"
		case read.HasFallback:
			what = "reads it, falling back to " + shownDefault(read.Fallback)
		case read.Compare != "":
			what = "compares it with " + strconv.Quote(read.Compare)
		}
		notes = append(notes, note(fmt.Sprintf("%s:%d:%d %s", read.File, read.Line, read.Column, what)))
	}
	if len(notes) > maxPlaces {
		notes = append(notes[:maxPlaces], note(fmt.Sprintf("… %d more", len(notes)-maxPlaces)))
	}
	where := "the package"
	if root != "" {
		where = root
	}
	message := fmt.Sprintf("%s is read in %d modules of %s", key, len(modules), where)
	if disagree {
		values := make([]string, 0, len(defaults))
		for value := range defaults {
			values = append(values, shownDefault(value))
		}
		slices.Sort(values)
		message = fmt.Sprintf("%s is read in %d modules of %s with different defaults: %s", key, len(modules), where,
			strings.Join(values, ", "))
		notes = append(notes, help("read it once, in one config module that gives it one default, and pass the value on"))
	} else {
		notes = append(notes, help("read it once, in one config module, and pass the value on; renaming it then is one change"))
	}
	return Finding{
		Rule:     ScatteredEnv,
		Key:      "scattered-env:" + Show(root) + "#" + key,
		Severity: "warning",
		Message:  message,
		File:     anchor.File,
		Line:     anchor.Line,
		Column:   anchor.Column,
		Notes:    notes,
		Metric:   len(modules),
	}
}

// shownDefault is a fallback as the message shows it: a literal quoted, an expression as it is.
func shownDefault(value string) string {
	if strings.HasPrefix(value, "(") {
		return "an expression " + value
	}
	return strconv.Quote(value)
}
