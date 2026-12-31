package door

type State int

const (
	Open State = iota
	// Paused is used by nothing, but Closed has its value by standing after it.
	Paused
	Closed
	// Locked is used by nothing, and nothing stands after it.
	Locked
)

const (
	// Width is used by nothing and counts from nothing, but Near is 1 because of its line.
	Width = 90
	Near  = iota
	Far
)

const (
	Knock = "knock"
	Ring  = "ring"
)
