package disk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Shelf keeps one JSON file per entry.
type Shelf struct{ Folder string }

func (s Shelf) ReadEntry(key string) (map[string]string, bool) {
	data, err := os.ReadFile(filepath.Join(s.Folder, key+".json"))
	if err != nil {
		return nil, false
	}
	var entry map[string]string
	return entry, json.Unmarshal(data, &entry) == nil
}

func (s Shelf) WriteEntry(key string, entry map[string]string) error {
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.Folder, key+".json"), data, 0o644)
}

func (s Shelf) ListEntries(prefix string) []string {
	names, _ := filepath.Glob(filepath.Join(s.Folder, prefix+"*.json"))
	keys := make([]string, 0, len(names))
	for _, name := range names {
		keys = append(keys, strings.TrimSuffix(filepath.Base(name), ".json"))
	}
	sort.Strings(keys)
	return keys
}

func (s Shelf) DropEntry(key string) bool {
	if _, ok := s.ReadEntry(key); !ok {
		return false
	}
	return os.Remove(filepath.Join(s.Folder, key+".json")) == nil
}
