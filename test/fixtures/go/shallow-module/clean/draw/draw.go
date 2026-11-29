package draw

import "demo/shapes"

func Scene(a int) int {
	a = min(max(a, shapes.MinSide), shapes.MaxSide) + shapes.Pad + shapes.Margin + shapes.Border + shapes.Grid +
		shapes.Snap + shapes.Zoom
	return shapes.Area("circle", a) + shapes.Draw(a)
}
