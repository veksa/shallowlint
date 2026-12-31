package shell

// Command is written by each platform's own file.
func Command(name string) string { return command(name) }

// Quote is used on Windows alone.
func Quote(name string) string { return "\"" + name + "\"" }
