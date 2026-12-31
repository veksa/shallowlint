package driver

type Driver interface {
	Name() string
	Query(text string) string
}

// base has the part of a driver that is the same for all: it is one only inside another type.
type base struct{ name string }

func (b *base) Name() string { return b.name }

type File struct{ base }

func Open() *File { return &File{base{"file"}} }

func (f *File) Query(text string) string { return f.name + text }

func Show(d Driver) string { return d.Name() + d.Query("x") }

// Loose embeds the base, but what it adds makes no driver of it.
type Loose struct{ spare }

type spare struct{ name string }

func (s *spare) Query(text string) string { return s.name + text }

func (l *Loose) Named() string { return l.name }
