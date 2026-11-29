// Package store shows how Go maps onto the model: structs, interfaces, methods across files, embedding, generics.
package store

import "sync"

// ID is an alias: a type item.
type ID = string

// Kind is a named type: a type item; its constants are variables marked constant.
type Kind int

const (
	Small Kind = iota
	Large
)

// Default is a package variable.
var Default = Small

// Backend is an interface: abstract, and so are its methods.
type Backend interface {
	Load(id ID) (int, bool)
}

// Store is a struct: a class. The embedded Mutex is a field named after its type; the struct written in place
// holds fields of its own.
type Store struct {
	sync.Mutex
	values map[ID]int
	stats  struct {
		hits int
	}
	Backend Backend
}

// Row is stored: its tags make it a data shape.
type Row struct {
	ID    ID  `json:"id"`
	Count int `json:"count"`
}

// Cache is generic: its type parameters are not items.
type Cache[K comparable, V any] struct {
	items map[K]V
}

func (c *Cache[K, V]) Set(key K, value V) {
	if c.items == nil {
		c.items = map[K]V{}
	}
	c.items[key] = value
}

func New() *Store { return &Store{values: map[ID]int{}} }

func init() { Default = Small }
