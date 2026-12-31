package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"demo/calc"
	"demo/disk"
	"demo/driver"
	"demo/index"
	"demo/money"
	"demo/outbox"
	"demo/page"
	"demo/queue"
	"demo/sink"
	"demo/store"
)

func main() {
	out, err := json.Marshal(money.Sum("1.50"))
	fmt.Println(string(out), err, calc.Serve(), page.Write(os.Stdout))
	fmt.Println(sink.Empty(&sink.Sink{}), sink.Flush(nil), index.Of(index.ID(1)), index.Load[index.Name]("a"), index.Code(1))
	disk.Close(&disk.Disk{})
	jobs := queue.New(func(a, b int) bool { return a < b }, 2, 1)
	fmt.Println(jobs.Len(), store.Users{}, store.Has[string](store.Names{}, "a"), driver.Show(driver.Open()))
	fmt.Println(new(driver.Loose).Named())
	new(outbox.Outbox).Send("hello", func(note string) { fmt.Println(note) })
}
