package draw

import "demo/shapes"

func Scene(a int) int {
	return shapes.Circle(a) + shapes.Square(a) + shapes.Triangle(a) + shapes.Hexagon(a) +
		shapes.Outline(a) + shapes.Fill(a) + shapes.Shade(a) + shapes.Stroke(a, 2)
}
