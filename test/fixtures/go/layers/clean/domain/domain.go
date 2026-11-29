package domain

import "demo/data"

type Item struct{ ID string }

func Total() int { return len(data.Load()) }
