package graph

import (
	"reflect"
	"strconv"
	"testing"
)

func TestStronglyConnectedInAStableOrder(t *testing.T) {
	edges := NewEdges()
	edges.Add("a", "b")
	edges.Add("b", "c")
	edges.Add("c", "a")
	edges.Add("c", "d")
	got := StronglyConnected([]string{"d", "c", "b", "a"}, edges)
	want := [][]string{{"a", "b", "c"}, {"d"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDeepChainDoesNotOverflow(t *testing.T) {
	edges := NewEdges()
	nodes := make([]string, 0, 200000)
	for i := 0; i < 200000; i++ {
		nodes = append(nodes, "n"+strconv.Itoa(i))
	}
	for i := 1; i < len(nodes); i++ {
		edges.Add(nodes[i-1], nodes[i])
	}
	edges.Add(nodes[len(nodes)-1], nodes[0])
	got := StronglyConnected(nodes[:1], edges)
	if len(got) != 1 || len(got[0]) != len(nodes) {
		t.Errorf("got %d components", len(got))
	}
}

func TestEdgesKeepInsertionOrder(t *testing.T) {
	edges := NewEdges()
	edges.Add("x", "b")
	edges.Add("x", "a")
	edges.Add("x", "b")
	edges.Add("y", "x")
	if got := edges.Targets("x"); !reflect.DeepEqual(got, []string{"b", "a"}) {
		t.Errorf("targets %v", got)
	}
	if got := edges.Sources(); !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Errorf("sources %v", got)
	}
}
