// Package orders and package billing import each other: the go command refuses the cycle, shallowlint shows it.
package orders

import "demo/billing"

type Order struct{ Total int }

func Place(o Order) int { return billing.Charge(o.Total) }
