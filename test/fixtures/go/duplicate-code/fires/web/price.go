package web

type Line struct {
	Price    float64
	Count    int
	Discount float64
}

// TotalOf is copied into app with other names: the same body.
func TotalOf(lines []Line, tax float64) float64 {
	total := 0.0
	for _, line := range lines {
		cost := line.Price * float64(line.Count)
		if line.Discount > 0 {
			cost = cost - cost*line.Discount
		}
		total += cost
	}
	if total > 1000 {
		total = total - 50
	}
	return total * (1 + tax)
}
