// Package ratchet holds the ratchet: `.shallowlint-baseline.json` records the findings a repository already has, each
// with its metric. A check fails only on a finding that is new or worse than its record; one that no longer fires is
// stale. The file is sorted and stable, so it diffs well in review.
package ratchet

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/rules"
	"github.com/veksa/shallowlint/internal/textorder"
)

// BaselineFile is the baseline's name at the repository root.
const BaselineFile = ".shallowlint-baseline.json"

const format = 1

// Baseline maps a finding key to its metric, in insertion order, as a JavaScript Map does.
type Baseline struct {
	keys    []string
	metrics map[string]float64
}

// NewBaseline returns an empty baseline.
func NewBaseline() *Baseline { return &Baseline{metrics: map[string]float64{}} }

// Get returns the metric of a key and whether the baseline holds it.
func (b *Baseline) Get(key string) (float64, bool) {
	metric, ok := b.metrics[key]
	return metric, ok
}

// Set records a metric; a key set again keeps its place.
func (b *Baseline) Set(key string, metric float64) {
	if _, ok := b.metrics[key]; !ok {
		b.keys = append(b.keys, key)
	}
	b.metrics[key] = metric
}

// Keys are the keys in insertion order.
func (b *Baseline) Keys() []string { return slices.Clone(b.keys) }

// Len is the number of keys.
func (b *Baseline) Len() int { return len(b.keys) }

// RatchetError is a baseline that cannot be read, a revision that cannot be checked out, options that clash.
type RatchetError struct{ Message string }

func (e *RatchetError) Error() string { return e.Message }

func fail(format string, args ...any) error { return &RatchetError{fmt.Sprintf(format, args...)} }

// Status is how a finding stands against the baseline:
//   - `new`: not in the baseline;
//   - `worse`: in it with a smaller metric;
//   - `known`: in it, as bad as recorded;
//   - `better`: in it, but better than recorded (`--shrink` lowers the record).
type Status string

const (
	New    Status = "new"
	Worse  Status = "worse"
	Known  Status = "known"
	Better Status = "better"
)

// Judged is a finding with its standing; its JSON is the finding's fields, then status and was.
type Judged struct {
	rules.Finding
	Status Status `json:"status"`
	// Was is the metric the baseline holds for this key, nil when it holds none.
	Was *float64 `json:"was"`
}

// Stale is a baseline key that no longer fires.
type Stale struct {
	Key    string  `json:"key"`
	Metric float64 `json:"metric"`
}

// Comparison is the findings judged against a baseline.
type Comparison struct {
	Findings []Judged
	// Stale holds the keys of the baseline that no longer fire.
	Stale []Stale
}

// ReadBaseline reads a baseline file; nil when there is none.
func ReadBaseline(file string) (*Baseline, error) {
	if _, err := os.Stat(file); err != nil {
		return nil, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fail("%s: %s", file, config.NodeErrorMessage(err, file))
	}
	if bytes.Contains(data, []byte("\n<<<<<<< ")) {
		return nil, fail("%s has merge conflicts: keep the lines of both sides, then run shallowlint --shrink. \"%s\" in .gitattributes has git do the first",
			file, mergeAttribute)
	}
	value, err := jsjson.Parse(mended(data))
	if err != nil {
		return nil, fail("%s: %s", file, err.Error())
	}
	record, _ := value.(*jsjson.Object)
	if record == nil {
		return nil, fail(`%s: not a shallowlint baseline (expected "shallowlint": %d)`, file, format)
	}
	if version, ok := record.Get("shallowlint"); !ok || version != float64(format) {
		return nil, fail(`%s: not a shallowlint baseline (expected "shallowlint": %d)`, file, format)
	}
	findingsValue, _ := record.Get("findings")
	findings, ok := findingsValue.(*jsjson.Object)
	if !ok {
		return nil, fail(`%s: "findings" must be an object of key → metric`, file)
	}
	baseline := NewBaseline()
	for _, key := range findings.Keys() {
		value, _ := findings.Get(key)
		metric, ok := value.(float64)
		if !ok || math.IsInf(metric, 0) || math.IsNaN(metric) {
			return nil, fail(`%s: "%s" needs a number`, file, key)
		}
		// -0 is 0 in every place a JavaScript number is written or compared here.
		baseline.Set(key, metric+0)
	}
	return baseline, nil
}

// Covers tells whether the baseline lets in a finding: its key, with a metric no smaller.
func (b *Baseline) Covers(key string, metric int) bool {
	recorded, ok := b.metrics[key]
	return ok && float64(metric) <= recorded
}

// Beyond is what the baseline lets in that an earlier one, nil for none, did not.
func (b *Baseline) Beyond(earlier *Baseline) *Baseline {
	if earlier == nil {
		return b
	}
	beyond := NewBaseline()
	left := restOf(earlier, b)
	for _, key := range b.keys {
		metric := b.metrics[key]
		was, ok := earlier.metrics[key]
		if !ok {
			_, ok = left.of(key, metric)
			was = metric
		}
		if !ok || metric > was {
			beyond.Set(key, metric)
		}
	}
	return beyond
}

// keep takes over the keys of an earlier baseline (nil for none) that holds tells, none with a smaller metric than it had,
// and returns how many the baseline did not have.
func (b *Baseline) keep(earlier *Baseline, holds func(key string) bool) int {
	if earlier == nil {
		return 0
	}
	count := 0
	for _, key := range earlier.keys {
		if holds(key) {
			metric, ok := b.Get(key)
			if !ok {
				count++
			}
			b.Set(key, math.Max(metric, earlier.metrics[key]))
		}
	}
	return count
}

// BaselineOf is the baseline of a set of findings; two findings under one key keep the worse metric.
func BaselineOf(findings []rules.Finding) *Baseline {
	baseline := NewBaseline()
	for _, finding := range findings {
		metric := float64(finding.Metric)
		if was, ok := baseline.Get(finding.Key); ok && was > metric {
			metric = was
		}
		baseline.Set(finding.Key, metric)
	}
	return baseline
}

// Compare judges findings against a baseline; a nil baseline makes every finding new.
func Compare(findings []rules.Finding, baseline *Baseline) Comparison {
	judged := make([]Judged, 0, len(findings))
	stale := []Stale{}
	if baseline == nil {
		for _, finding := range findings {
			judged = append(judged, Judged{Finding: finding, Status: New})
		}
		return Comparison{Findings: judged, Stale: stale}
	}
	now := BaselineOf(findings)
	left := restOf(baseline, now)
	for _, finding := range findings {
		metric := float64(finding.Metric)
		was, ok := baseline.Get(finding.Key)
		if !ok {
			larger, cut := left.of(finding.Key, metric)
			if !cut {
				judged = append(judged, Judged{Finding: finding, Status: New})
				continue
			}
			was = baseline.metrics[larger]
		}
		status := Known
		if metric > was {
			status = Worse
		} else if metric < was || !ok {
			status = Better
		}
		judged = append(judged, Judged{Finding: finding, Status: status, Was: &was})
	}
	for _, key := range baseline.keys {
		if _, fires := now.Get(key); !fires {
			stale = append(stale, Stale{Key: key, Metric: baseline.metrics[key]})
		}
	}
	slices.SortStableFunc(stale, func(a, b Stale) int { return textorder.Compare(a.Key, b.Key) })
	return Comparison{Findings: judged, Stale: stale}
}

// rest tells which findings about a set — the modules of a cycle, the files that share a copy — are what is left of a
// larger one on record: a cycle of four cut down to three has another key, but it is no new cycle, and a copy in two
// files is not new when it was in three.
type rest struct {
	before *Baseline
	// room is how much smaller each finding on record has got, less what was told to be left of it.
	room map[string]float64
}

func restOf(before, now *Baseline) rest {
	room := map[string]float64{}
	for key, was := range before.metrics {
		room[key] = was - now.metrics[key]
	}
	return rest{before, room}
}

// of finds the larger set a finding that is not on record is left of: the smallest one that has room for it.
func (r rest) of(key string, metric float64) (string, bool) {
	rule, set := members(key)
	if len(set) < 2 {
		return "", false
	}
	found, size := "", 0
	for _, larger := range r.before.keys {
		if !strings.HasPrefix(larger, rule+":") || r.room[larger] < metric {
			continue
		}
		_, whole := members(larger)
		if len(whole) <= len(set) || found != "" && len(whole) >= size {
			continue
		}
		if !slices.ContainsFunc(set, func(member string) bool { return !slices.Contains(whole, member) }) {
			found, size = larger, len(whole)
		}
	}
	if found == "" {
		return "", false
	}
	r.room[found] -= metric
	return found, true
}

// members takes the key of a finding apart: its rule, and the set it is about. The members of a set are joined with a
// plus; one that starts a file's name, as in `routes/+page.ts`, belongs to the name.
func members(key string) (string, []string) {
	rule, rest, _ := strings.Cut(key, ":")
	var set []string
	start := 0
	for i := 1; i < len(rest); i++ {
		if rest[i] == '+' && rest[i-1] != '/' && i > start {
			set = append(set, rest[start:i])
			start = i + 1
		}
	}
	return rule, append(set, rest[start:])
}

// Changed is a finding the baseline does not cover: new, or worse than recorded.
func Changed(finding Judged) bool { return finding.Status == New || finding.Status == Worse }

// Shrink is `--shrink`: drop stale keys and lower the metrics that got better. It never adds a finding or raises one, so
// it is safe to run unattended: only a person, with `--update-baseline`, lets a finding in. A set that got smaller is
// recorded as what is left of it.
func Shrink(baseline *Baseline, findings []rules.Finding) *Baseline {
	current := BaselineOf(findings)
	shrunk := NewBaseline()
	for _, key := range baseline.keys {
		if now, ok := current.Get(key); ok {
			shrunk.Set(key, math.Min(baseline.metrics[key], now))
		}
	}
	left := restOf(baseline, current)
	for _, key := range current.keys {
		if _, recorded := baseline.Get(key); recorded {
			continue
		}
		if _, cut := left.of(key, current.metrics[key]); cut {
			shrunk.Set(key, current.metrics[key])
		}
	}
	return shrunk
}

// FormatBaseline is the baseline file's text: keys sorted by UTF-16 code units, one on a line, a final newline.
func FormatBaseline(baseline *Baseline, indent string) []byte {
	keys := baseline.Keys()
	slices.SortStableFunc(keys, textorder.CodeUnits)
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n%s\"shallowlint\": %d,\n%s\"findings\": ", indent, format, indent)
	if len(keys) == 0 {
		b.WriteString("{}")
	} else {
		b.WriteString("{")
		for i, key := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			quoted, _ := jsjson.Marshal(key)
			fmt.Fprintf(&b, "\n%s%s%s: %s", indent, indent, quoted, jsjson.FormatNumber(baseline.metrics[key]))
		}
		b.WriteString("\n" + indent + "}")
	}
	b.WriteString("\n}\n")
	return b.Bytes()
}

// writeBaseline keeps the indent the file has. A new one takes that of the package.json beside it, so that the
// repository's formatter leaves it alone.
func writeBaseline(file string, baseline *Baseline) error {
	like, err := os.ReadFile(file)
	if err != nil {
		like, _ = os.ReadFile(filepath.Join(filepath.Dir(file), "package.json"))
	}
	return os.WriteFile(file, FormatBaseline(baseline, jsjson.IndentOf(like)), 0o666)
}

// Action is what to do with the baseline file.
type Action string

const (
	// Check only reads the file.
	Check Action = "check"
	// Update records the findings.
	Update Action = "update"
	// ShrinkAction drops what no longer fires and lowers what got better.
	ShrinkAction Action = "shrink"
)

// UseBaseline returns the baseline in file after action: `check` reads it (nil when there is none), `update` records
// what was found, `shrink` drops what no longer fires. Both keep what the file has on code that was not read. The notice
// tells what happened to the file ("" for none).
func UseBaseline(file string, action Action, found Found) (*Baseline, string, error) {
	shown := relative(physicalCwd(), file)
	if shown == "" {
		shown = file
	}
	if action == Update {
		recorded, kept := BaselineOf(found.Findings), ""
		if len(found.Unread) > 0 {
			before, err := ReadBaseline(file)
			if err != nil {
				return nil, "", err
			}
			if count := recorded.keep(before, found.skipped()); count > 0 {
				kept = fmt.Sprintf(", %d of them as they were: what their code needs is not installed", count)
			}
		}
		if err := writeBaseline(file, recorded); err != nil {
			return nil, "", err
		}
		return recorded, fmt.Sprintf("recorded %d %s in %s%s", recorded.Len(), plural(recorded.Len(), "key", "keys"), shown, kept), nil
	}
	baseline, err := ReadBaseline(file)
	if err != nil {
		return nil, "", err
	}
	if action == Check {
		return baseline, "", nil
	}
	if baseline == nil {
		return nil, "", fail("no baseline to shrink at %s: record one with --update-baseline", shown)
	}
	shrunk := Shrink(baseline, found.Findings)
	shrunk.keep(baseline, found.skipped())
	dropped := baseline.Len() - shrunk.Len()
	lowered := 0
	for _, key := range shrunk.keys {
		if shrunk.metrics[key] < baseline.metrics[key] {
			lowered++
		}
	}
	if dropped > 0 || lowered > 0 {
		if err := writeBaseline(file, shrunk); err != nil {
			return nil, "", err
		}
	}
	return shrunk, fmt.Sprintf("baseline shrunk: %d stale %s dropped, %d lowered", dropped, plural(dropped, "key", "keys"), lowered), nil
}

func plural(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

// physicalCwd is process.cwd(): the working directory with symlinks resolved, not $PWD.
func physicalCwd() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	if real, err := filepath.EvalSymlinks(wd); err == nil {
		return real
	}
	return wd
}

// resolve is path.resolve(p): absolute against process.cwd(), cleaned.
func resolve(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(physicalCwd(), p)
}

// relative is path.relative(from, to): "" for the same path.
func relative(from, to string) string {
	rel, err := filepath.Rel(resolve(from), resolve(to))
	if err != nil || rel == "." {
		return ""
	}
	return rel
}
