package tables

func Rows() int { return len(rows) }

var rows = []string{"a", "b"}

// Dump is used by the generator beside it alone.
func Dump() []string { return rows }
