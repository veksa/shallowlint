package memory

import "sort"

// Shelf keeps entries in a map, up to a limit.
type Shelf struct {
	entries map[string]map[string]string
	order   []string
	limit   int
}

func (s *Shelf) ReadEntry(key string) (map[string]string, bool) {
	entry, ok := s.entries[key]
	if ok && len(s.order) > 0 && s.order[len(s.order)-1] != key {
		s.touch(key)
	}
	return entry, ok
}

func (s *Shelf) WriteEntry(key string, entry map[string]string) error {
	if s.entries == nil {
		s.entries = map[string]map[string]string{}
	}
	s.entries[key] = entry
	s.touch(key)
	for len(s.order) > s.limit {
		delete(s.entries, s.order[0])
		s.order = s.order[1:]
	}
	return nil
}

func (s *Shelf) ListEntries(prefix string) []string {
	var keys []string
	for key := range s.entries {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func (s *Shelf) DropEntry(key string) bool {
	_, ok := s.entries[key]
	delete(s.entries, key)
	if ok && len(s.entries) == 0 {
		s.order = nil
	}
	return ok
}

func (s *Shelf) touch(key string) {
	for i, known := range s.order {
		if known == key {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	s.order = append(s.order, key)
}
