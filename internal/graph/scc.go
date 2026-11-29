// Package graph finds strongly connected components of a directed graph of string nodes.
package graph

import (
	"slices"

	"github.com/veksa/shallowlint/internal/textorder"
)

// Edges is an adjacency map whose targets keep the order they were added in, as a JavaScript Set does.
type Edges struct {
	targets map[string][]string
	seen    map[string]map[string]struct{}
	order   []string
}

// NewEdges returns an empty adjacency map.
func NewEdges() *Edges {
	return &Edges{targets: map[string][]string{}, seen: map[string]map[string]struct{}{}}
}

// Add adds an edge to an adjacency map.
func (e *Edges) Add(from, to string) {
	seen, ok := e.seen[from]
	if !ok {
		seen = map[string]struct{}{}
		e.seen[from] = seen
		e.order = append(e.order, from)
	}
	if _, ok := seen[to]; ok {
		return
	}
	seen[to] = struct{}{}
	e.targets[from] = append(e.targets[from], to)
}

// Targets are the nodes an edge leads to from node, in insertion order.
func (e *Edges) Targets(node string) []string { return e.targets[node] }

// Sources are the nodes with outgoing edges, in the order they first got one.
func (e *Edges) Sources() []string { return slices.Clone(e.order) }

// StronglyConnected finds the strongly connected components (Tarjan), iteratively so deep graphs do not overflow the
// stack. Components come out in a stable order: by their smallest node, and the nodes in each are sorted.
func StronglyConnected(nodes []string, edges *Edges) [][]string {
	index := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	components := [][]string{}
	counter := 0

	type frame struct {
		node string
		next int
	}
	for _, start := range nodes {
		if _, ok := index[start]; ok {
			continue
		}
		var work []frame
		enter := func(node string) {
			index[node] = counter
			low[node] = counter
			counter++
			stack = append(stack, node)
			onStack[node] = true
			work = append(work, frame{node: node})
		}
		enter(start)
		for len(work) > 0 {
			top := &work[len(work)-1]
			targets := edges.Targets(top.node)
			if top.next < len(targets) {
				target := targets[top.next]
				top.next++
				if _, ok := index[target]; !ok {
					enter(target)
				} else if onStack[target] {
					low[top.node] = min(low[top.node], index[target])
				}
				continue
			}
			done := *top
			work = work[:len(work)-1]
			if len(work) > 0 {
				parent := work[len(work)-1].node
				low[parent] = min(low[parent], low[done.node])
			}
			if low[done.node] == index[done.node] {
				var component []string
				for len(stack) > 0 {
					member := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					delete(onStack, member)
					component = append(component, member)
					if member == done.node {
						break
					}
				}
				slices.SortStableFunc(component, textorder.CodeUnits)
				components = append(components, component)
			}
		}
	}
	slices.SortStableFunc(components, func(a, b []string) int { return textorder.Compare(first(a), first(b)) })
	return components
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}
