package ratchet

import (
	"path/filepath"
	"slices"

	"github.com/veksa/shallowlint/internal/rules"
)

// Options say what to compare the findings with — the baseline file or a git revision — and what to do with the
// file: only read it, record the findings (`update`) or drop what no longer fires (`shrink`).
type Options struct {
	// Root is the folder that was checked.
	Root string
	// WorkspaceRoot is the repository root of the check: the baseline file sits here by default.
	WorkspaceRoot string
	// File is another baseline file; nil for the default.
	File *string
	// Base is a git revision to compare with instead of the file; nil for none.
	Base   *string
	Action Action
	// Settings is what else the findings depend on (the config): part of the cache key of a revision's findings.
	Settings any
	// Version is the shallowlint version, also part of that cache key.
	Version string
	// AnalyseAt returns the findings of the same folder in another checkout.
	AnalyseAt Analyse
}

// Result is the outcome of the ratchet.
type Result struct {
	Comparison Comparison
	// Baselined: there was something to compare with.
	Baselined bool
	// Against is what the findings were compared with, for JSON: the file relative to the root, or `rev:<rev>`; nil
	// for nothing.
	Against *string
	// Notice is what happened to the file, for the person running it; "" for nothing.
	Notice string
	// Failed: there is a finding the check fails on.
	Failed bool
}

// Fails tells whether the check fails on a finding: an error or a warning that is new or worse than what the findings
// were compared with, and only an error when there was nothing to compare with.
func (r Result) Fails(finding Judged) bool {
	return Changed(finding) && (r.Baselined || finding.Severity == "error")
}

// Run is the ratchet in one call.
func Run(findings []rules.Finding, options Options) (Result, error) {
	if options.Base != nil && (options.Action != Check || options.File != nil) {
		return Result{}, fail("--base compares with a revision: it does not read or write a baseline file")
	}
	file := filepath.Join(options.WorkspaceRoot, BaselineFile)
	if options.File != nil {
		file = resolve(*options.File)
	}

	var baseline *Baseline
	notice := ""
	if options.Base != nil {
		at, err := FindingsAt(options.Root, *options.Base, options.Settings, options.Version, options.AnalyseAt)
		if err != nil {
			return Result{}, err
		}
		baseline = BaselineOf(at)
	} else {
		var err error
		baseline, notice, err = UseBaseline(file, options.Action, findings)
		if err != nil {
			return Result{}, err
		}
	}

	comparison := Compare(findings, baseline)
	var against *string
	if options.Base != nil {
		rev := "rev:" + *options.Base
		against = &rev
	} else if baseline != nil {
		rel := relative(options.WorkspaceRoot, file)
		against = &rel
	}
	result := Result{Comparison: comparison, Baselined: baseline != nil, Against: against, Notice: notice}
	result.Failed = slices.ContainsFunc(comparison.Findings, result.Fails)
	return result, nil
}
