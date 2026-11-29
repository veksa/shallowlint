package store

// #include <stdlib.h>
import "C"

// A cgo file is read with the C names unknown.
func cSize() int { return int(C.int(4)) }
