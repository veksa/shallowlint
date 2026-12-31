package store

type Store struct{ last int }

func New() *Store { return &Store{} }

func (s *Store) Reopen() { s.last = 1 }

func (s *Store) Forget() { s.last = 2 }

func Named() string { return "written in a file that does not parse" }

func Nobody() string { return "written in no other file" }
