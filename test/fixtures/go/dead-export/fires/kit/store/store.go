package store

// Store keeps names.
type Store struct{ names []string }

func Open(names ...string) *Store { return &Store{names: names} }

func (s *Store) Len() int { return len(s.names) }
