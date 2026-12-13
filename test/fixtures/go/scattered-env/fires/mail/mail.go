package mail

import "os"

func Sandbox() bool { return os.Getenv("APP_STAGE") == "staging" }
