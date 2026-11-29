package shapes

// Every function is exported and does one step: the caller has to know all of them, and nothing is hidden.
func Circle(r int) int    { return 3 * r * r }
func Square(a int) int    { return a * a }
func Triangle(a int) int  { return a * a / 2 }
func Hexagon(a int) int   { return 3 * a * a }
func Outline(a int) int   { return 4 * a }
func Fill(a int) int      { return a + 1 }
func Shade(a int) int     { return a - 1 }
func Stroke(a, w int) int { return a * w }
