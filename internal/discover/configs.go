package discover

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/collections"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/tsoptions"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/microsoft/typescript-go/shim/vfs"
	"github.com/microsoft/typescript-go/shim/vfs/cachedvfs"
	"github.com/microsoft/typescript-go/shim/vfs/osvfs"
)

// readConfigs parses the repository's TypeScript configs and the ones they refer to, but for the bases others extend.
func readConfigs(repository RepositoryFiles, excluded func(file string) bool, host *configHost) []*parsedConfig {
	var queue []string
	for _, file := range repository.Files {
		if isConfigName(path.Base(file)) && !excluded(file) {
			queue = append(queue, filepath.Join(repository.Root, file))
		}
	}
	cache := &extendedCache{entries: map[tspath.Path]*tsoptions.ExtendedConfigCacheEntry{}}
	seen := map[string]bool{}
	var configs []*parsedConfig
	for len(queue) > 0 {
		configPath := resolve(queue[0])
		queue = queue[1:]
		if relative := RelativeTo(repository.Root, configPath); seen[configPath] || !isInside(relative) || excluded(relative) {
			continue
		}
		seen[configPath] = true
		config := parseConfig(configPath, host, cache)
		configs = append(configs, &config)
		if config.parsed != nil {
			queue = append(queue, config.parsed.ResolvedProjectReferencePaths()...)
		}
	}
	// A config others extend is a base, not a program: tsconfig.base.json with no include would claim every file.
	bases := map[string]bool{}
	for _, config := range configs {
		for _, base := range config.extends() {
			bases[base] = !configNames[filepath.Base(base)]
		}
	}
	return slices.DeleteFunc(configs, func(config *parsedConfig) bool { return bases[config.configPath] })
}

// extends are the configs of the repository a config takes its settings from.
func (c *parsedConfig) extends() []string {
	if c.parsed == nil {
		return nil
	}
	raw, ok := c.parsed.Raw.(*collections.OrderedMap[string, any])
	if !ok {
		return nil
	}
	extended, _ := raw.Get("extends")
	entries, isList := extended.([]any)
	if !isList {
		entries = []any{extended}
	}
	var bases []string
	for _, entry := range entries {
		text, ok := entry.(string)
		if !ok || !strings.HasPrefix(text, ".") {
			continue
		}
		target := filepath.Join(filepath.Dir(c.configPath), text)
		if !strings.HasSuffix(target, ".json") {
			target += ".json"
		}
		bases = append(bases, target)
	}
	return bases
}

type parsedConfig struct {
	configPath  string
	parsed      *tsoptions.ParsedCommandLine
	diagnostics []string
}

type configHost struct {
	fs  vfs.FS
	cwd string
}

func newConfigHost() *configHost {
	cwd, _ := os.Getwd()
	return &configHost{fs: cachedvfs.From(osvfs.FS()), cwd: tspath.NormalizePath(cwd)}
}

func (h *configHost) FS() vfs.FS                  { return h.fs }
func (h *configHost) GetCurrentDirectory() string { return h.cwd }

type extendedCache struct {
	entries map[tspath.Path]*tsoptions.ExtendedConfigCacheEntry
}

func (c *extendedCache) GetExtendedConfig(fileName string, p tspath.Path, stack []tspath.Path, host tsoptions.ParseConfigHost) *tsoptions.ExtendedConfigCacheEntry {
	if entry, ok := c.entries[p]; ok {
		return entry
	}
	entry := tsoptions.ParseExtendedConfig(fileName, p, stack, host, c)
	c.entries[p] = entry
	return entry
}

func parseConfig(configPath string, host *configHost, cache *extendedCache) parsedConfig {
	var diagnostics []string
	parsed, errors := tsoptions.GetParsedCommandLineOfConfigFile(configPath, &core.CompilerOptions{}, nil, host, cache)
	for _, diagnostic := range errors {
		diagnostics = append(diagnostics, DiagnosticText(diagnostic))
	}
	if parsed != nil {
		for _, diagnostic := range parsed.Errors {
			// A config that matches no files is a solution config, not a problem.
			if diagnostic.Code() != 18003 {
				diagnostics = append(diagnostics, DiagnosticText(diagnostic))
			}
		}
	}
	return parsedConfig{configPath: configPath, parsed: parsed, diagnostics: diagnostics}
}

// includes: the config's include patterns match the file, whatever its exclude says.
func includes(parsed *tsoptions.ParsedCommandLine, file string) (matched bool) {
	defer func() {
		if recover() != nil {
			matched = false
		}
	}()
	spec, _ := parsed.GetMatchedIncludeSpec(file)
	return spec != ""
}

func resolve(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	absolute, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return absolute
}
