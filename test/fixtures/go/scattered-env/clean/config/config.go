package config

import "os"

// Stage is the one place that reads APP_STAGE.
var Stage = os.Getenv("APP_STAGE")

var Home = os.Getenv("HOME")
