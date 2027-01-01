package orders

// Reason is why money moved.
type Reason string

const (
	ForOrder  Reason = "order"
	ForRefund Reason = "paid_back"
)

func Move(reason Reason, amount int) (string, int) {
	return string(reason), amount
}
