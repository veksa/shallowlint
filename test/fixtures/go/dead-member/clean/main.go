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
	sum := money.Sum("1.50")
	out, err := json.Marshal(sum)
	if err == nil {
		err = json.Unmarshal(out, &sum)
	}
	fmt.Println(sum, err, money.Text(0.2), calc.Serve(), money.Total(sum))
	page.New(page.Row{}).Write(os.Stdout)
	fmt.Println(sink.Empty(&sink.Sink{}), sink.Flush(nil), index.Of(index.ID(1)), index.Load[index.Name]("a"))
	disk.Close(&disk.Disk{})
	jobs := queue.New(func(a, b int) bool { return a < b }, 2, 1)
	fmt.Println(jobs.Len(), store.Has[store.User](&store.Users{}, "a"), driver.Show(driver.Open()))
	greet(new(outbox.Outbox), func(note string) { fmt.Println(note) })
}

func greet(box *outbox.Outbox, to func(string)) { box.Send("hello", to) }
