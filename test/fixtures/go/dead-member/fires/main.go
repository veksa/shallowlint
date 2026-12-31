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
	out, err := json.Marshal(money.Sum("1.50"))
	fmt.Println(string(out), err, calc.Serve(), page.Write(os.Stdout))
}
