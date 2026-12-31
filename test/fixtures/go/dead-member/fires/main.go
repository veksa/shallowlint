package main

import (
	"encoding/json/v2"
	"fmt"

	"demo/money"
)

func main() {
	out, err := json.Marshal(money.Sum("1.50"))
	fmt.Println(string(out), err)
}
