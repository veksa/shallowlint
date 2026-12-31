package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"demo/calc"
	"demo/driver"
	"demo/money"
	"demo/page"
	"demo/queue"
	"demo/store"
)

func main() {
	out, err := json.Marshal(money.Sum("1.50"))
	fmt.Println(string(out), err, calc.Serve(), page.Write(os.Stdout))
	jobs := queue.New(func(a, b int) bool { return a < b }, 2, 1)
	fmt.Println(jobs.Len(), store.Users{}, store.Has[string](store.Names{}, "a"), driver.Show(driver.Open()))
	fmt.Println(new(driver.Loose).Named())
}
