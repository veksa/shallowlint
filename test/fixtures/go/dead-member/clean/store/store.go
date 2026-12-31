package store

// Finder is a generic interface: Users meets it for one value of its parameter.
type Finder[T any] interface {
	Find(id string) (T, bool)
}

type User struct{ ID string }

type Users struct{ byID map[string]User }

func (u *Users) Find(id string) (User, bool) {
	user, ok := u.byID[id]
	return user, ok
}

// Has asks whoever finds.
func Has[T any](from Finder[T], id string) bool {
	_, ok := from.Find(id)
	return ok
}
