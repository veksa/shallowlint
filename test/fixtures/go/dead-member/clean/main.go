package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"demo/calc"
	"demo/money"
	"demo/page"
)

func main() {
	sum := money.Sum("1.50")
	out, err := json.Marshal(sum)
	if err == nil {
		err = json.Unmarshal(out, &sum)
	}
	fmt.Println(sum, err, money.Text(0.2), calc.Serve())
	page.New(page.Row{}).Write(os.Stdout)
}
