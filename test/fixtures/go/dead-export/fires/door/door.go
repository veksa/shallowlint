package door

// State is used, and with it all its values: Paused and Locked, which nothing names, too.
type State int

const (
	Open State = iota
	Paused
	Closed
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
