package calc

import "net/rpc"

type Pair struct{ A, B int }

type Calc struct{}

func (*Calc) Multiply(pair Pair, reply *int) error {
	*reply = pair.A * pair.B
	return nil
}

// Divide is not of the shape net/rpc serves.
func (*Calc) Divide(pair Pair) (int, error) { return pair.A / pair.B, nil }

func Serve() error { return rpc.Register(new(Calc)) }
