package shapes

// Limits are one lookup table to a caller, however many it reads.
const (
	MinSide = 1
	MaxSide = 100
	Pad     = 2
	Margin  = 4
	Border  = 1
	Grid    = 8
	Snap    = 4
	Zoom    = 2
)

// Area hides how each shape is measured.
func Area(kind string, a int) int {
	switch kind {
	case "circle":
		return circle(a)
	case "square":
		return square(a)
	case "triangle":
		return triangle(a)
	}
	return hexagon(a)
}

// Draw hides the steps of drawing.
func Draw(a int) int { return stroke(shade(fill(outline(a))), 2) }

func circle(r int) int    { return 3 * r * r }
func square(a int) int    { return a * a }
func triangle(a int) int  { return a * a / 2 }
func hexagon(a int) int   { return 3 * a * a }
func outline(a int) int   { return 4 * a }
func fill(a int) int      { return a + 1 }
func shade(a int) int     { return a - 1 }
func stroke(a, w int) int { return a * w }
