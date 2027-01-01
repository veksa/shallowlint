package app

// offers are texts in one language: a table whose values are short functions, not a function with a long body.
var offers = map[string]func(cost string, left string) string{
	"reading": func(cost string, left string) string {
		return "Would you like a text to read? It costs " + cost + " (you have " + left + ")."
	},
	"writing": func(cost string, left string) string {
		return "Would you like a theme to write about? It costs " + cost + " (you have " + left + ")."
	},
	"speaking": func(cost string, left string) string {
		return "Would you like a voice message? It costs " + cost + " (you have " + left + ")."
	},
	"picture": func(cost string, left string) string {
		return "Would you like a picture to describe? It costs " + cost + " (you have " + left + ")."
	},
}

// Offer is what the reader is asked.
func Offer(kind, cost, left string) string { return offers[kind](cost, left) }
