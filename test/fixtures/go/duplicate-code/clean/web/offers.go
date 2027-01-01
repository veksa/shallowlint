package web

// offers are the same texts in another language.
var offers = map[string]func(cost string, left string) string{
	"reading": func(cost string, left string) string {
		return "Möchtest du einen Text zum Lesen? Das kostet " + cost + " (du hast " + left + ")."
	},
	"writing": func(cost string, left string) string {
		return "Möchtest du ein Thema zum Schreiben? Das kostet " + cost + " (du hast " + left + ")."
	},
	"speaking": func(cost string, left string) string {
		return "Möchtest du eine Sprachnachricht? Das kostet " + cost + " (du hast " + left + ")."
	},
	"picture": func(cost string, left string) string {
		return "Möchtest du ein Bild zum Beschreiben? Das kostet " + cost + " (du hast " + left + ")."
	},
}

// Offer is what the reader is asked.
func Offer(kind, cost, left string) string { return offers[kind](cost, left) }
