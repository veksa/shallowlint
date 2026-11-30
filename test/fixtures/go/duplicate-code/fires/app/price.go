package app

type Line struct {
	Price    float64
	Count    int
	Discount float64
}

// CartTotal is the copy.
func CartTotal(rows []Line, rate float64) float64 {
	sum := 0.0
	for _, row := range rows {
		value := row.Price * float64(row.Count)
		if row.Discount > 0 {
			value = value - value*row.Discount
		}
		sum += value
	}
	if sum > 250 {
		sum = sum - 10
	}
	return sum * (1 + rate)
}
