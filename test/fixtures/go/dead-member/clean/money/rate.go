package money

import (
	"encoding/json"
	"strconv"
)

// Rate meets the interfaces of the first version of encoding/json.
type Rate float64

func (r Rate) MarshalJSON() ([]byte, error) {
	return strconv.AppendFloat(nil, float64(r), 'f', 2, 64), nil
}

func (r *Rate) UnmarshalJSON(data []byte) error {
	value, err := strconv.ParseFloat(string(data), 64)
	*r = Rate(value)
	return err
}

// Text is the rate as JSON.
func Text(r Rate) string {
	data, _ := json.Marshal(r)
	return string(data)
}
