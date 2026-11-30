package app

type Line struct {
	Cost    float64
	Amount    int
	Rebate float64
}

// CartTotal has the shape of web.TotalOf but reads other fields: not a copy.
func CartTotal(rows []Line, rate float64) float64 {
	sum := 0.0
	for _, row := range rows {
		value := row.Cost * float64(row.Amount)
		if row.Rebate > 0 {
			value = value - value*row.Rebate
		}
		sum += value
	}
	if sum > 250 {
		sum = sum - 10
	}
	return sum * (1 + rate)
}
