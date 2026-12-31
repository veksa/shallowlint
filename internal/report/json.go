package report

import (
	"bufio"
	"encoding/json"
	"io"
	"reflect"
	"strings"

	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/ratchet"
)

// Large JSON written in pieces. The model of a big repository is hundreds of megabytes as text; built as one string,
// then copied into the output buffer, it would cost that twice at the end of a run that already peaks.

const chunk = 1 << 20

var marshaler = reflect.TypeFor[json.Marshaler]()

// WriteJSON writes the model exactly as `JSON.stringify(model, null, 2)` would, about a megabyte at a time, with no
// trailing newline. Nil slices are written as `[]`: the model has no null lists.
func WriteJSON(w io.Writer, m *model.Model) error {
	out := bufio.NewWriterSize(w, chunk)
	value := reflect.ValueOf(*m)
	kind := value.Type()
	if _, err := out.WriteString("{"); err != nil {
		return err
	}
	written := 0
	for _, part := range reflect.VisibleFields(kind) {
		if part.Anonymous {
			continue
		}
		name, options, _ := strings.Cut(part.Tag.Get("json"), ",")
		field := value.FieldByIndex(part.Index)
		empty := (field.Kind() == reflect.Slice && field.Len() == 0) || (field.Kind() == reflect.Pointer && field.IsNil())
		if options == "omitempty" && empty {
			continue
		}
		separator := ",\n  "
		if written == 0 {
			separator = "\n  "
		}
		written++
		key, _ := jsjson.Marshal(name)
		if _, err := out.WriteString(separator + string(key) + ": "); err != nil {
			return err
		}
		if field.Kind() == reflect.Slice && !field.Type().Implements(marshaler) {
			if field.Len() == 0 {
				if _, err := out.WriteString("[]"); err != nil {
					return err
				}
				continue
			}
			if _, err := out.WriteString("["); err != nil {
				return err
			}
			for row := 0; row < field.Len(); row++ {
				text, err := jsjson.MarshalIndent(field.Index(row).Interface(), "    ")
				if err != nil {
					return err
				}
				separator := ",\n    "
				if row == 0 {
					separator = "\n    "
				}
				if _, err := out.WriteString(separator); err != nil {
					return err
				}
				if _, err := out.Write(text); err != nil {
					return err
				}
			}
			if _, err := out.WriteString("\n  ]"); err != nil {
				return err
			}
			continue
		}
		text, err := jsjson.MarshalIndent(field.Interface(), "  ")
		if err != nil {
			return err
		}
		if _, err := out.Write(text); err != nil {
			return err
		}
	}
	if _, err := out.WriteString("\n}"); err != nil {
		return err
	}
	return out.Flush()
}

type checkJSON struct {
	Version  string           `json:"version"`
	Baseline *string          `json:"baseline"`
	Findings []ratchet.Judged `json:"findings"`
	Stale    []ratchet.Stale  `json:"stale"`
}

// FormatJSON is what `check --format json` prints: the version, what the findings were compared with, the judged
// findings and the stale keys, with a final newline.
func FormatJSON(result ratchet.Result, version string) string {
	findings := result.Comparison.Findings
	if findings == nil {
		findings = []ratchet.Judged{}
	}
	stale := result.Comparison.Stale
	if stale == nil {
		stale = []ratchet.Stale{}
	}
	out, _ := jsjson.MarshalIndent(checkJSON{version, result.Against, findings, stale}, "")
	return string(out) + "\n"
}
