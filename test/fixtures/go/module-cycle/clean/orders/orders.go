// Package orders depends on billing; billing knows nothing of orders.
package orders

import "demo/billing"

type Order struct{ Total int }

func Place(o Order) int { return billing.Charge(o.Total) }

func Refund(o Order) int { return billing.Charge(-o.Total) }
