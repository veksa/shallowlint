// Command shallowlint is the CLI: check, model, explain, agents-md, init, hook, copies and mcp.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/veksa/shallowlint"
	"github.com/veksa/shallowlint/internal/build"
	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/docs"
	"github.com/veksa/shallowlint/internal/entries"
	"github.com/veksa/shallowlint/internal/frontend"
	"github.com/veksa/shallowlint/internal/genheader"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/report"
	"github.com/veksa/shallowlint/internal/rules"
)

var version = shallowlint.Version

func helpText() string {
	return `shallowlint ` + version + `

Usage:
  shallowlint [check] [path] [options]     check the repository at path
  shallowlint model [path] [--json]        print the model of the repository at path
  shallowlint explain <rule>               print the docs of a rule
  shallowlint agents-md                    print the block for AGENTS.md or CLAUDE.md
  shallowlint init --claude|--codex [path] add the gate's hooks to .claude/settings.json or .codex/hooks.json
  shallowlint hook session-start|stop      the gate itself, run by the hooks of Claude Code and Codex (JSON on stdin)
  shallowlint copies <folder>…             list the code that stands in several repositories
  shallowlint mcp                          serve the check and explain tools over MCP (stdio)

A check fails on a finding that is not in the baseline (` + ratchet.BaselineFile + ` at the repository root, used when it
exists) or is worse than recorded there. With no baseline it fails on errors only.

Exit codes: 0 clean, nothing new, or no baseline and only warnings; 1 new or worse findings; 2 usage, config or git error.

Options:
  --format <f>        text (default), json, sarif or github (workflow annotations)
  --json              the same as --format json; with model, the whole model as JSON; with copies, every copy
  --all               text: list the findings the baseline covers too; with copies, every place
  --baseline <file>   read and write the baseline here
  --config <file>     read the config from this file instead of the root's
  --update-baseline   record the current findings as the baseline and exit 0
  --shrink            drop stale keys and lower improved metrics in the baseline, never add any; then check
  --base <rev>        compare with the findings of a git revision instead of the baseline file
  --at <rev>          check the code of a git revision instead of the files as they are
  --no-cache          build the model afresh and do not store it
  --claude, --codex   init: write the hooks of Claude Code, of Codex
  -h, --help          show this help
  -v, --version       show the version
`
}

// Io is where a command writes: stdout, stderr and, for hooks, stdin read once.
type Io struct {
	Out   func(string)
	Err   func(string)
	Input func() string
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "mcp" {
		cwd, _ := os.Getwd()
		serveMcp(cwd, os.Stdin, func(line string) { os.Stdout.WriteString(line) })
		return
	}
	io := Io{
		Out: func(text string) { os.Stdout.WriteString(text) },
		Err: func(text string) { os.Stderr.WriteString(text) },
		Input: func() string {
			if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
				return ""
			}
			data, _ := readAll(os.Stdin)
			return string(data)
		},
	}
	os.Exit(run(os.Args[1:], io))
}

func readAll(r io.Reader) ([]byte, error) { return io.ReadAll(r) }

// run guards a command: an unexpected failure is reported and exits 1.
func run(argv []string, io Io) (code int) {
	defer func() {
		if failure := recover(); failure != nil {
			io.Err(fmt.Sprintf("shallowlint: %v\n", failure))
			code = 1
		}
	}()
	return mainCommand(argv, io)
}

var formats = []string{"text", "json", "sarif", "github"}
var commands = []string{"check", "model", "explain", "agents-md", "init", "hook", "copies"}

func mainCommand(argv []string, io Io) int {
	parsed, err := parseArgs(argv)
	if err != nil {
		return misused(err.Error(), io)
	}
	if parsed.flags["version"] {
		io.Out(version + "\n")
		return 0
	}
	if parsed.flags["help"] {
		io.Out(helpText())
		return 0
	}
	command, rest := "check", parsed.positionals
	if len(rest) > 0 && slices.Contains(commands, rest[0]) {
		command, rest = rest[0], rest[1:]
	}
	switch command {
	case "agents-md":
		io.Out(agentsBlock)
		return 0
	case "explain":
		return explainCommand(rest, io)
	case "hook":
		return hook(at(rest, 0), at(rest, 1), io)
	case "copies":
		return copiesCommand(rest, parsed, io)
	}
	if len(rest) > 1 {
		return misused("unexpected arguments: "+strings.Join(rest[1:], " "), io)
	}
	folder := at(rest, 0)
	if folder == nil {
		here := "."
		folder = &here
	}
	root := resolvePath(*folder)
	if _, err := os.Stat(root); err != nil {
		return misused("no such folder or command: "+*folder, io)
	}
	if command == "check" {
		return atRevision(root, parsed, io, func(folder string) int { return withConfig(folder, command, parsed, io) })
	}
	return withConfig(root, command, parsed, io)
}

// withConfig runs a command that works by the config of the folder.
func withConfig(root, command string, parsed parsedArgs, io Io) int {
	cfg, ok := loadConfig(root, parsed.text("config"), io)
	switch {
	case !ok:
		return 2
	case command == "init":
		return initCommand(root, parsed, io)
	case command == "model":
		return modelCommand(root, cfg, parsed, io)
	}
	return checkCommand(root, cfg, parsed, io)
}

// atRevision checks the folder as it is at the revision that --at or its variable names, or as its files are. A
// repository without the revision the variable names is not the one the hook that set it is about.
func atRevision(root string, parsed parsedArgs, io Io, check func(folder string) int) int {
	writes := parsed.flags["update-baseline"] || parsed.flags["shrink"]
	rev := parsed.text("at")
	switch asked := os.Getenv(ratchet.AtVariable); {
	case rev != nil && writes:
		io.Err("--at checks a revision, and a baseline is written for the files as they are\n")
		return 2
	case rev == nil && (asked == "" || writes || !ratchet.Has(root, asked)):
		return check(root)
	case rev == nil:
		rev = &asked
	}
	code := 0
	err := ratchet.At(root, *rev, build.OutsideBefore(root), func(folder string) error {
		code = check(folder)
		return nil
	})
	var wrong *ratchet.RatchetError
	switch {
	case errors.As(err, &wrong):
		io.Err(wrong.Message + "\n")
		return 2
	case err != nil:
		panic(err)
	}
	return code
}

// misused tells what is wrong with the command line, and how it is written.
func misused(problem string, io Io) int {
	io.Err(problem + "\n\n" + helpText())
	return 2
}

// at is an argument, nil when there are not as many.
func at(arguments []string, index int) *string {
	if index < len(arguments) {
		return &arguments[index]
	}
	return nil
}

// loadConfig reads the config of root, or the file that takes its place; false when it is wrong.
func loadConfig(root string, file *string, io Io) (config.Config, bool) {
	var loaded config.LoadedConfig
	var err error
	if file != nil {
		loaded, err = config.LoadFile(resolvePath(*file))
	} else {
		loaded, err = config.Load(root)
	}
	var wrong *config.ConfigError
	switch {
	case errors.As(err, &wrong):
		io.Err("config error: " + wrong.Message + "\n")
		return config.Config{}, false
	case err != nil:
		panic(err)
	}
	return loaded.Config, true
}

// modelCommand prints what the rules read of the code.
func modelCommand(root string, cfg config.Config, parsed parsedArgs, io Io) int {
	started := time.Now()
	workspace := discoverOrFail(root, cfg, io)
	if workspace == nil {
		return 2
	}
	loaded := loadModel(workspace, cfg, !parsed.flags["no-cache"])
	if parsed.flags["json"] {
		if err := report.WriteJSON(os.Stdout, loaded.Model); err != nil {
			panic(err)
		}
		io.Out("\n")
	} else {
		io.Out(describeModel(loaded.Model, time.Since(started).Seconds(), loaded.FromCache, loaded.Resolved))
	}
	return 0
}

// checkCommand runs the rules and reports what they find that is not known yet.
func checkCommand(root string, cfg config.Config, parsed parsedArgs, io Io) int {
	format := "text"
	if value := parsed.text("format"); value != nil {
		format = *value
	} else if parsed.flags["json"] {
		format = "json"
	}
	if !slices.Contains(formats, format) {
		io.Err("unknown format: " + format + " (text, json, sarif or github)\n")
		return 2
	}
	if parsed.flags["update-baseline"] && parsed.flags["shrink"] {
		io.Err("--update-baseline and --shrink do not go together: the first records everything, the second only removes\n")
		return 2
	}
	action := ratchet.Check
	if parsed.flags["update-baseline"] {
		action = ratchet.Update
	} else if parsed.flags["shrink"] {
		action = ratchet.ShrinkAction
	}
	result, code := checkFolder(root, cfg, io, checkOptions{
		cache: !parsed.flags["no-cache"], file: parsed.text("baseline"), base: parsed.text("base"), action: action,
	})
	if result == nil {
		return code
	}
	if result.Notice != "" {
		io.Err("shallowlint: " + result.Notice + "\n")
	}
	switch format {
	case "json":
		io.Out(report.FormatJSON(*result, version))
	case "sarif":
		io.Out(report.FormatSarif(*result, version))
	case "github":
		io.Out(report.FormatGithub(*result))
	default:
		io.Out(report.FormatText(*result, parsed.flags["all"]))
	}
	if result.Failed {
		return 1
	}
	return 0
}

// resolvePath is path.resolve: absolute and clean, symlinks kept.
func resolvePath(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return filepath.Join(cwd, p)
}

type checkOptions struct {
	cache  bool
	file   *string
	base   *string
	action ratchet.Action
	// now is a commit of the folder's files as they are, "" when nobody made one: their findings may be remembered.
	now string
}

func discoverOptions(cfg config.Config) discover.Options {
	return discover.Options{Exclude: config.GlobMatcher(cfg.Exclude), Generated: config.GlobMatcher(cfg.Generated)}
}

func discoverOrFail(root string, cfg config.Config, io Io) *discover.Workspace {
	workspace, err := discover.Discover(root, discoverOptions(cfg))
	if err != nil {
		panic(err)
	}
	if len(workspace.Projects) > 0 || frontend.Found(frontendOptions(workspace, cfg, false)) {
		return workspace
	}
	io.Err("no TypeScript, Kotlin, Swift, Rust, C#, Go or Python projects found under " + workspace.Root + "\n")
	for _, diagnostic := range workspace.Diagnostics {
		io.Err("warning: " + diagnostic + "\n")
	}
	return nil
}

// checkFolder runs the rules on root and compares them with the baseline or a revision; an exit code when it cannot.
func checkFolder(root string, cfg config.Config, io Io, options checkOptions) (*ratchet.Result, int) {
	settings := version + edition()
	analyse := func() (ratchet.Found, error) { return analyseFolder(root, cfg, options, &io) }
	var found ratchet.Found
	var err error
	if options.now != "" {
		found, err = ratchet.FindingsNow(root, options.now, cfg, settings, analyse)
	} else {
		found, err = analyse()
	}
	var result ratchet.Result
	if err == nil {
		workspace, realErr := filepath.EvalSymlinks(root)
		if realErr != nil {
			panic(realErr)
		}
		result, err = ratchet.Run(found, ratchet.Options{
			Root: root, WorkspaceRoot: workspace, File: options.file, Base: options.base, Action: options.action,
			Settings: cfg, Version: settings,
			AnalyseAt: func(folder string) (ratchet.Found, error) { return analyseFolder(folder, cfg, checkOptions{}, nil) },
		})
	}
	if err == nil {
		return &result, 0
	}
	var unread *unreadError
	var configError *config.ConfigError
	var ratchetError *ratchet.RatchetError
	switch {
	case errors.Is(err, errNoProjects):
	case errors.As(err, &unread):
		io.Err(unread.Error() + "\n")
	case errors.As(err, &configError):
		io.Err("config error: " + configError.Message + "\n")
	case errors.As(err, &ratchetError):
		io.Err(ratchetError.Message + "\n")
	default:
		panic(err)
	}
	return nil, 2
}

// errNoProjects: there is nothing to check, and the person was told so.
var errNoProjects = errors.New("no projects")

// analyseFolder runs the rules on a folder. told is for the folder the person asked about: it takes the notes on what
// could not be read, and a folder with nothing to check is an error; nil for the same folder at another revision.
func analyseFolder(folder string, cfg config.Config, options checkOptions, told *Io) (ratchet.Found, error) {
	var workspace *discover.Workspace
	if told != nil {
		if workspace = discoverOrFail(folder, cfg, *told); workspace == nil {
			return ratchet.Found{}, errNoProjects
		}
	} else {
		var err error
		if workspace, err = discover.Discover(folder, discoverOptions(cfg)); err != nil {
			return ratchet.Found{}, err
		}
	}
	loaded := loadModel(workspace, cfg, options.cache)
	if told != nil {
		for _, note := range slices.Concat(loaded.Notes, unparsedNotes(loaded.Model)) {
			told.Err("warning: " + note + "\n")
		}
		for _, warning := range rules.GlobWarnings(loaded.Model, cfg, workspace.Files.Files) {
			told.Err("config warning: " + warning + "\n")
		}
	}
	if len(loaded.Failures) > 0 {
		return ratchet.Found{}, &unreadError{loaded.Failures}
	}
	writes := options.action == ratchet.Update || options.action == ratchet.ShrinkAction
	if writes && len(loaded.Model.Unparsed) > 0 {
		return ratchet.Found{}, &unreadError{[]string{"the baseline stays as it is: written now, it would lose the findings in the files that do not parse. " +
			"List one that is not meant to in \"exclude\""}}
	}
	if err := rules.CheckLayers(loaded.Model, cfg); err != nil {
		return ratchet.Found{}, err
	}
	found := ratchet.Found{Findings: rules.Run(loaded.Model, cfg), Outside: loaded.Outside, Unread: loaded.Unread}
	for _, file := range loaded.Model.Unparsed {
		file.Names = nil
		found.Unparsed = append(found.Unparsed, file)
	}
	return found, nil
}

// maxUnparsed is how many files that do not parse are named: the one being edited, not every file of a folder that holds
// another language or a template.
const maxUnparsed = 10

func unparsedNotes(m *model.Model) []string {
	var notes []string
	for i, file := range m.Unparsed {
		if i == maxUnparsed {
			notes = append(notes, fmt.Sprintf("… and %d more files that do not parse", len(m.Unparsed)-maxUnparsed))
			break
		}
		notes = append(notes, file.String())
	}
	return notes
}

// unreadError is code an installed frontend could not read, or a file that does not parse when a baseline is asked for:
// with the findings there missing the check would pass, and a baseline written then would lose them.
type unreadError struct{ failures []string }

func (e *unreadError) Error() string { return "error: " + strings.Join(e.failures, "\nerror: ") }

// loaded is a model with notes on what is not installed, and the failures of the frontends that are.
type loaded struct {
	build.Cached
	Notes, Failures []string
	// Unread are the source files both are about: not read, or read without the packages they import.
	Unread []string
}

// loadModel builds the TypeScript model, when the repository has TypeScript, and adds what the other languages'
// frontends read.
func loadModel(workspace *discover.Workspace, cfg config.Config, cache bool) loaded {
	var result build.Cached
	if len(workspace.Projects) > 0 {
		result = build.Load(workspace, version, edition(), cache)
	} else {
		result = build.Cached{Model: model.Empty(version, workspace.Root, slices.Clone(workspace.Diagnostics))}
	}
	extended := frontend.Extend(result.Model, frontendOptions(workspace, cfg, cache))
	result.Model.AddTests(config.GlobMatcher(cfg.Tests))
	result.Model.Entries = entries.Scan(workspace.Files.Root, workspace.Files.Files, result.Model.Projects)
	result.Model.Scanned = clones.Scan(workspace.Files.Root, result.Model, extended.Unread...)
	result.Model.PackageRoots = workspace.PackageRoots(result.Model.Imports)
	result.Model.Manifests = workspace.Manifests
	result.Model.Docs = docs.Scan(docs.Repository{
		Root: workspace.Files.Root, Files: workspace.Files.Files, Skip: config.GlobMatcher(cfg.Exclude), Baseline: ratchet.BaselineFile,
	})
	if len(workspace.Projects) == 0 {
		// With no TypeScript, the model comes from the cache only when every frontend's output did.
		result.FromCache = !extended.Fresh
	}
	found := loaded{Cached: result, Notes: extended.Notes, Failures: extended.Failures, Unread: slices.Concat(extended.Unread, extended.Partial)}
	if note, files := workspace.Missing(result.Model.Imports); note != "" {
		found.Notes, found.Unread = append(found.Notes, note), append(found.Unread, files...)
	}
	return found
}

func frontendOptions(workspace *discover.Workspace, cfg config.Config, cache bool) frontend.Options {
	options := frontend.Options{Root: workspace.Root, Files: workspace.Files.Files, Excluded: config.GlobMatcher(cfg.Exclude)}
	options.Generated = generatedReason(workspace, cfg)
	if cache {
		options.CacheDir = build.CacheDir(workspace.Root)
		if options.CacheDir == "" {
			// A repository with no node_modules, as Gradle ones are: the user's cache, a folder per repository.
			if dir, err := os.UserCacheDir(); err == nil {
				sum := sha256.Sum256([]byte(workspace.Root))
				options.CacheDir = filepath.Join(dir, "shallowlint", hex.EncodeToString(sum[:8]))
			}
		}
	}
	return options
}

// generatedReason tells why a file of a language shallowlint reads itself is generated: its path, the config's globs,
// .gitattributes (asked of git once, on first use), then a generator's comment in its first lines.
func generatedReason(workspace *discover.Workspace, cfg config.Config) func(string) string {
	byConfig := config.GlobMatcher(cfg.Generated)
	marked := sync.OnceValue(func() map[string]bool {
		var sources []string
		for _, file := range workspace.Files.Files {
			for _, d := range frontend.All {
				if slices.Contains(d.Sources, path.Ext(file)) {
					sources = append(sources, file)
					break
				}
			}
		}
		return discover.MarkedGenerated(workspace.Files, sources)
	})
	return func(file string) string {
		if reason := discover.GeneratedByPath(file); reason != "" {
			return reason
		}
		if byConfig(file) {
			return "config"
		}
		if marked()[file] {
			return "linguist-generated"
		}
		if generatedHeader(filepath.Join(workspace.Root, filepath.FromSlash(file))) {
			return "generated header"
		}
		return ""
	}
}

// generatedHeader reads the head of a file for a generator's comment.
func generatedHeader(file string) bool {
	handle, err := os.Open(file)
	if err != nil {
		return false
	}
	defer handle.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(handle, head)
	return genheader.Has(head[:n])
}

func describeModel(m *model.Model, seconds float64, fromCache bool, resolved int) string {
	var lines []string
	source := "from cache"
	switch {
	case !fromCache && m.Backend == "":
		// No TypeScript: the other languages' frontends read the code.
		source = "read afresh"
	case !fromCache:
		word := "files"
		if resolved == 1 {
			word = "file"
		}
		source = fmt.Sprintf("%s · %d %s resolved", m.Backend, resolved, word)
	}
	lines = append(lines, fmt.Sprintf("shallowlint %s · %s · %.2fs", m.Version, source, seconds))
	type count struct{ items, references, imports int }
	counts := map[string]*count{}
	for _, module := range m.Modules {
		counts[module.ID] = &count{}
	}
	for _, item := range m.Items {
		if c := counts[item.Module]; c != nil {
			c.items++
		}
	}
	for _, reference := range m.References {
		if c := counts[reference.Module]; c != nil {
			c.references++
		}
	}
	for _, edge := range m.Imports {
		if c := counts[edge.From]; c != nil {
			c.imports++
		}
	}
	for _, project := range m.Projects {
		traits := slices.Clone(project.Presets)
		for _, platform := range project.Platforms {
			if platform != "" {
				traits = append(traits, string(platform))
			}
		}
		lines = append(lines, "")
		line := project.Config
		if project.Package != nil && *project.Package != "" {
			line += "  " + *project.Package
		}
		if len(traits) > 0 {
			line += "  (" + strings.Join(traits, ", ") + ")"
		}
		lines = append(lines, line)
		var roots []model.Module
		byParent := map[string][]model.Module{}
		for _, module := range m.Modules {
			if module.Project != project.Config {
				continue
			}
			if module.Parent == nil {
				roots = append(roots, module)
			} else {
				byParent[*module.Parent] = append(byParent[*module.Parent], module)
			}
		}
		var print func(id string, depth int)
		print = func(id string, depth int) {
			name := path.Base(id)
			if depth == 0 {
				name = id
				if name == "" {
					name = "."
				}
			}
			detail := ""
			if c := counts[id]; c != nil && (c.items > 0 || c.references > 0 || c.imports > 0) {
				detail = fmt.Sprintf("  %d items · %d refs · %d imports", c.items, c.references, c.imports)
			}
			lines = append(lines, strings.Repeat("  ", depth+1)+name+detail)
			for _, child := range byParent[id] {
				print(child.ID, depth+1)
			}
		}
		for _, root := range roots {
			print(root.ID, 0)
		}
	}
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("%d projects · %d modules · %d items · %d references · %d imports",
		len(m.Projects), len(m.Modules), len(m.Items), len(m.References), len(m.Imports)))
	if generated := len(m.Generated); generated > 0 {
		lines = append(lines, fmt.Sprintf("%d generated files skipped", generated))
	}
	if len(m.UnresolvedImports) > 0 {
		lines = append(lines, fmt.Sprintf("%d imports not resolved:", len(m.UnresolvedImports)))
		for _, where := range m.UnresolvedImports[:min(10, len(m.UnresolvedImports))] {
			lines = append(lines, "  "+where)
		}
		if len(m.UnresolvedImports) > 10 {
			lines = append(lines, fmt.Sprintf("  … and %d more (--json lists all)", len(m.UnresolvedImports)-10))
		}
	}
	for _, diagnostic := range slices.Concat(m.Diagnostics, unparsedNotes(m)) {
		lines = append(lines, "warning: "+diagnostic)
	}
	return strings.Join(lines, "\n") + "\n"
}
