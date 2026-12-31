// Package box is used by nothing but the methods a tool adds to its type.
package box

type Box struct{ Side int }

func Pack(b *Box) string { return string(rune(b.Side)) }
