package domain

import (
	"demo/data"
	"demo/ui"
)

func Total() int { return len(data.Load()) + len(ui.Accent) }
