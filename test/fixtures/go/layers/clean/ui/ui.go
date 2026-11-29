package ui

import (
	"strconv"

	"demo/domain"
)

func Render() string { return strconv.Itoa(domain.Total()) }
