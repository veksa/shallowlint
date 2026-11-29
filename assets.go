// Package shallowlint holds what the Go binary ships from the repository root: the version and the rule docs.
package shallowlint

import (
	"embed"
	"encoding/json"
)

//go:embed package.json
var manifest []byte

//go:embed docs/rules
var docs embed.FS

// Version is the package version from package.json, as the Node build reads it.
var Version = func() string {
	var parsed struct{ Version string }
	if json.Unmarshal(manifest, &parsed) != nil {
		return "0.0.0"
	}
	return parsed.Version
}()

// RuleDocs is a rule's docs page, or false when there is none.
func RuleDocs(rule string) (string, bool) {
	data, err := docs.ReadFile("docs/rules/" + rule + ".md")
	if err != nil {
		return "", false
	}
	return string(data), true
}
