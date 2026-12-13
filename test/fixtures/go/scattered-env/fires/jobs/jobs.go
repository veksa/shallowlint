package jobs

import "os"

func Live() bool { return os.Getenv("APP_STAGE") != "dev" }
