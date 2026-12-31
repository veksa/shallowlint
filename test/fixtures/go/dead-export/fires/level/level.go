package level

type Level int

const (
	Low Level = iota
	High
	// Loudest is made of another value: it is none of the set's own.
	Loudest = High
)

const (
	Quiet = 10 * iota
	// Middle counts in a group of plain numbers.
	Middle
	Noisy
)

// Mood is named by the generated file, which only checks its values.
type Mood int

const (
	Calm Mood = iota
	Angry
)
