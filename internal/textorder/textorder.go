// Package textorder orders strings as JavaScript's String.prototype.localeCompare does with Node's default ICU
// locale: the reports and the model list paths and keys in that order, and the Go build must write them alike.
package textorder

import (
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

var pool = sync.Pool{New: func() any { return collate.New(language.English) }}

// Compare is a.localeCompare(b): negative, zero or positive.
func Compare(a, b string) int {
	if a == b {
		return 0
	}
	c := pool.Get().(*collate.Collator)
	result := c.CompareString(a, b)
	pool.Put(c)
	return result
}

// Less is Compare(a, b) < 0.
func Less(a, b string) bool { return Compare(a, b) < 0 }

// CodeUnits compares as JavaScript's default sort does: by UTF-16 code units.
func CodeUnits(a, b string) int {
	// UTF-8 byte order is code point order; it differs from UTF-16 order only for code points above U+FFFF.
	ra, rb := []rune(a), []rune(b)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] != rb[i] {
			return unit(ra[i]) - unit(rb[i])
		}
	}
	return len(ra) - len(rb)
}

func unit(r rune) int {
	if r >= 0x10000 {
		return 0xD800 + int((r-0x10000)>>10)
	}
	return int(r)
}
