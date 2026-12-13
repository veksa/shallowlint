package jobs

import "os"

func Cache() string { return os.Getenv("HOME") + "/.cache" }
