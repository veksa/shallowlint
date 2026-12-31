package level

type Level int

const (
	Low Level = iota
	High
	// Off is named by the generated file, which only checks its value.
	Off
)
