package index

import "strconv"

// Keyed bounds a type parameter: no value is held by it.
type Keyed interface {
	comparable
	Key() string
}

func Of[T Keyed](list ...T) map[string]T {
	index := map[string]T{}
	for _, item := range list {
		index[item.Key()] = item
	}
	return index
}

// Loader is the pointer to its parameter, with a method.
type Loader[T any] interface {
	*T
	Load(text string)
}

func Load[T any, P Loader[T]](text string) (value T) {
	P(&value).Load(text)
	return value
}

type ID int

func (i ID) Key() string { return strconv.Itoa(int(i)) }

type Name struct{ text string }

func (n *Name) Load(text string) { n.text = text }

// Code is no Keyed: its key is a number.
type Code int

func (c Code) Key() int { return int(c) }
