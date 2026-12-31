// Package calc is served by net/rpc, which finds its methods by reflection.
package calc

import "net/rpc"

type Pair struct{ A, B int }

type Calc struct{}

func (*Calc) Multiply(pair Pair, reply *int) error {
	*reply = pair.A * pair.B
	return nil
}

func Serve() error { return rpc.Register(new(Calc)) }
