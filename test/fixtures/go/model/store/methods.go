package store

// The methods of Store live in another file: their parent is still Store.

func (s *Store) Put(id ID, value int) {
	s.Lock()
	defer s.Unlock()
	s.values[id] = value
}

func (s *Store) Get(id ID) int {
	s.stats.hits++
	if value, ok := s.values[id]; ok {
		return value
	}
	if s.Backend != nil {
		value, _ := s.Backend.Load(id)
		return value
	}
	return 0
}
