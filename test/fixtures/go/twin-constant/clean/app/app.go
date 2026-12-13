package app

func Respond(write func(string, string)) {
	write("application/json", "password")
}
