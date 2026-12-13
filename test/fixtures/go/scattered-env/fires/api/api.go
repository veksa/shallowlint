package api

import "os"

// Production unless told otherwise.
func Production() bool { return os.Getenv("APP_STAGE") == "prod" }
