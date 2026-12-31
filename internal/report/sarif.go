package report

import (
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/rules"
)

// Findings as SARIF 2.1.0, for code scanning: one result per finding, its key as the fingerprint.

var ruleDescriptions = map[rules.RuleID]string{
	rules.ModuleCycle:          "Modules import each other in a cycle.",
	rules.Tangle:               "A folder and a module inside it need each other.",
	rules.FieldLeak:            "State of one module is changed, or read, from others.",
	rules.ShallowModule:        "A caller has to know more of a module than the module hides.",
	rules.SharedMutableState:   "A global changed at runtime is shared by several modules.",
	rules.Layers:               "A layer uses a layer above it.",
	rules.DeadExport:           "An exported item nothing alive reaches.",
	rules.DeadMember:           "A method of a live class that nothing but tests calls.",
	rules.DuplicateCode:        "A function body is copied into other files.",
	rules.ClonedModule:         "Modules are near copies of each other.",
	rules.TwinConstant:         "A constant's value is written again in another module.",
	rules.ScatteredEnv:         "An environment variable is read in several modules.",
	rules.DeadHandler:          "A message is handled but never sent.",
	rules.WriteOnlyState:       "State is written and never read.",
	rules.UnusedOption:         "An optional parameter that no call passes.",
	rules.UndeclaredDependency: "A package is imported that no package.json declares.",
}

const docs = "https://github.com/veksa/shallowlint/blob/main/docs/rules"

var baselineState = map[ratchet.Status]string{
	ratchet.New: "new", ratchet.Worse: "updated", ratchet.Known: "unchanged", ratchet.Better: "unchanged",
}

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifRule struct {
	ID               string    `json:"id"`
	ShortDescription sarifText `json:"shortDescription"`
	HelpURI          string    `json:"helpUri"`
}

type sarifResult struct {
	RuleID              string            `json:"ruleId"`
	RuleIndex           int               `json:"ruleIndex"`
	Level               string            `json:"level"`
	Message             sarifText         `json:"message"`
	Locations           []sarifLocation   `json:"locations"`
	PartialFingerprints sarifFingerprints `json:"partialFingerprints"`
	Properties          sarifProperties   `json:"properties"`
	BaselineState       string            `json:"baselineState,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysical `json:"physicalLocation"`
}

type sarifPhysical struct {
	ArtifactLocation sarifArtifact `json:"artifactLocation"`
	Region           sarifRegion   `json:"region"`
}

type sarifArtifact struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
}

type sarifFingerprints struct {
	ShallowlintKey string `json:"shallowlintKey"`
}

type sarifProperties struct {
	Metric int `json:"metric"`
}

// FormatSarif writes judged findings as a SARIF log; version is the shallowlint version.
func FormatSarif(compared ratchet.Result, version string) string {
	driverRules := make([]sarifRule, 0, len(rules.RULES))
	for _, id := range rules.RULES {
		driverRules = append(driverRules, sarifRule{
			ID:               string(id),
			ShortDescription: sarifText{ruleDescriptions[id]},
			HelpURI:          docs + "/" + string(id) + ".md",
		})
	}
	results := make([]sarifResult, 0, len(compared.Comparison.Findings))
	for _, finding := range compared.Comparison.Findings {
		text := []string{finding.Message}
		for _, note := range finding.Notes {
			text = append(text, note.Kind+": "+note.Text)
		}
		result := sarifResult{
			RuleID:    string(finding.Rule),
			RuleIndex: slices.Index(rules.RULES, finding.Rule),
			Level:     finding.Severity,
			Message:   sarifText{strings.Join(text, "\n")},
			Locations: []sarifLocation{{sarifPhysical{
				ArtifactLocation: sarifArtifact{finding.File},
				Region:           sarifRegion{finding.Line, finding.Column},
			}}},
			PartialFingerprints: sarifFingerprints{finding.Key},
			Properties:          sarifProperties{finding.Metric},
		}
		if compared.Baselined {
			result.BaselineState = baselineState[finding.Status]
		}
		results = append(results, result)
	}
	log := sarifLog{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           "shallowlint",
				Version:        version,
				InformationURI: "https://github.com/veksa/shallowlint",
				Rules:          driverRules,
			}},
			Results: results,
		}},
	}
	out, _ := jsjson.MarshalIndent(log, "")
	return string(out) + "\n"
}
