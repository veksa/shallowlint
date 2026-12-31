package ratchet

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// mergeAttribute tells git to merge the baselines of two branches by keeping the lines of both. ReadBaseline mends what
// that leaves.
const mergeAttribute = BaselineFile + " merge=union"

// SetMerge writes the attribute in the folder's .gitattributes, unless something is said about the baseline there. It
// tells whether it did.
func SetMerge(root string) (bool, error) {
	file := filepath.Join(root, ".gitattributes")
	data, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if bytes.Contains(data, []byte(BaselineFile)) {
		return false, nil
	}
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		data = append(data, '\n')
	}
	return true, os.WriteFile(file, append(data, mergeAttribute+"\n"...), 0o666)
}

// recordLine is a line of the baseline file with one finding: its indent, its key and its metric.
var recordLine = regexp.MustCompile(`^(\s*)("(?:[^"\\]|\\.)*"): (-?[0-9][0-9.eE+-]*),?\s*$`)

// mended makes the lines of two merged baselines one again: they lack a comma or have one too many where the two meet,
// and give a key twice when both changed its metric. The higher one stands then: what was fixed on one branch may still
// be there on the other. Any other text comes back as it is.
func mended(data []byte) []byte {
	// On Windows git may check the file out with a carriage return on every line.
	head, findings, ok := strings.Cut(strings.ReplaceAll(string(data), "\r\n", "\n"), "\"findings\": {\n")
	if !ok {
		return data
	}
	var kept []string
	last := -1
	at := map[string]int{}
	metrics := map[string]float64{}
	for _, line := range strings.Split(findings, "\n") {
		record := recordLine.FindStringSubmatch(line)
		if record == nil {
			if last >= 0 && last == len(kept)-1 && strings.TrimSpace(line) != "" {
				kept[last] = strings.TrimSuffix(kept[last], ",")
			}
			kept = append(kept, line)
			continue
		}
		indent, key, number := record[1], record[2], record[3]
		metric, err := strconv.ParseFloat(number, 64)
		if err != nil {
			return data
		}
		if index, twice := at[key]; twice {
			if metric > metrics[key] {
				metrics[key] = metric
				kept[index] = indent + key + ": " + number + ","
			}
			continue
		}
		last = len(kept)
		at[key], metrics[key] = last, metric
		kept = append(kept, indent+key+": "+number+",")
	}
	return []byte(head + "\"findings\": {\n" + strings.Join(kept, "\n"))
}
