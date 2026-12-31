package ratchet

import (
	"path/filepath"
	"slices"

	"github.com/veksa/shallowlint/internal/model"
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
	// AnalyseAt checks the same folder in another checkout.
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
	// Broken are the files that do not parse and did at the revision the findings were compared with.
	Broken []model.Unparsed
}

// Fails tells whether the check fails on a finding: an error or a warning that is new or worse than what the findings
// were compared with, and only an error when there was nothing to compare with.
func (r Result) Fails(finding Judged) bool {
	return Changed(finding) && (r.Baselined || finding.Severity == "error")
}

// Run is the ratchet in one call.
func Run(found Found, options Options) (Result, error) {
	if options.Base != nil && (options.Action != Check || options.File != nil) {
		return Result{}, fail("--base compares with a revision: it does not read or write a baseline file")
	}
	file := filepath.Join(options.WorkspaceRoot, BaselineFile)
	if options.File != nil {
		file = resolve(*options.File)
	}

	var baseline *Baseline
	var before Found
	notice := ""
	if options.Base != nil {
		var err error
		before, err = FindingsAt(options.Root, *options.Base, found.Outside, options.Settings, options.Version, options.AnalyseAt)
		if err != nil {
			return Result{}, err
		}
		baseline = BaselineOf(before.Findings)
	} else {
		var err error
		baseline, notice, err = UseBaseline(file, options.Action, found)
		if err != nil {
			return Result{}, err
		}
	}

	comparison := Compare(found.Findings, baseline)
	skipped := found.skipped()
	comparison.Stale = slices.DeleteFunc(comparison.Stale, func(stale Stale) bool { return skipped(stale.Key) })
	for i, finding := range comparison.Findings {
		// What the file had before it was mended is not known, so nothing says that this is new.
		if finding.Status == New && before.leftOut(finding.File) {
			comparison.Findings[i].Status = Known
		}
	}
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
	if options.Base != nil {
		result.Broken = slices.DeleteFunc(slices.Clone(found.Unparsed), func(file model.Unparsed) bool { return before.leftOut(file.File) })
	}
	return result, nil
}

// leftOut: the file did not parse, so nothing in it was checked.
func (f Found) leftOut(file string) bool {
	return slices.ContainsFunc(f.Unparsed, func(unparsed model.Unparsed) bool { return unparsed.File == file })
}
