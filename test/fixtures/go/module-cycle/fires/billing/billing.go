package billing

import "demo/orders"

// Minimum is built when the package loads: the cycle is not only inside functions.
var Minimum = orders.Order{Total: 1}

func Charge(total int) int { return max(total, Minimum.Total) }

func Refund(o orders.Order) int { return -o.Total }
