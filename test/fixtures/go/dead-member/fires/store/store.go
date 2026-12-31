package store

type Finder[T any] interface {
	Find(id string) (T, bool)
}

type User struct{ ID string }

// Users finds by a number, so it meets Finder for no value of its parameter.
type Users struct{ byID map[int]User }

func (u *Users) Find(id int) (User, bool) {
	user, ok := u.byID[id]
	return user, ok
}

type Names struct{ list []string }

func (n Names) Find(id string) (string, bool) { return id, len(n.list) > 0 }

func Has[T any](from Finder[T], id string) bool {
	_, ok := from.Find(id)
	return ok
}
