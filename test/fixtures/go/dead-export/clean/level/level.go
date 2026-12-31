package level

type Level int

const (
	Low Level = iota
	High
	// Off is named by the generated file alone, but the set it is a value of is used.
	Off
)
