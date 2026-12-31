package ring

type Ring struct{ items []int }

func (r *Ring) Add(item int) { r.items = append(r.items, item) }
