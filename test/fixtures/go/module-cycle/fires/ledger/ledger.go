package ledger

import "demo/audit"

func Post(amount int) int { return amount }

func Reverse(amount int) int { return audit.Record(-amount) }
