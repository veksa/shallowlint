package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/graph"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// link is every import from one module to another, merged.
type link struct {
	from, to string
	eager    bool
	// edge is the first import that makes the link, for the location.
	edge       *model.ImportEdge
	used       *orderedSet
	references *orderedSet
	// behind holds the modules behind the target's re-exports that the used names live in.
	behind *orderedSet
}

// weight is the references a link carries; a link with none still costs one import to remove.
func (l *link) weight() int { return max(1, l.references.len()) }

// moduleCycle is `module-cycle`: modules that import each other at load time. Type imports are erased and do not
// count; a cycle closed only by lazy imports — dynamic `import()` or names used only inside functions — is a warning,
// except in Go, whose compiler rejects any cycle.
func moduleCycle(c *context) []Finding { return c.importCycles().findings }

// noImports are the languages whose files see each other without an import: a cycle there is told as one of uses.
var noImports = map[string]bool{"kotlin": true, "swift": true, "rust": true, "csharp": true}

// importCycles are the cycles of a model: what module-cycle says of them, and the number of the cycle at load time each
// module is in.
type importCycles struct {
	findings []Finding
	of       map[string]int
}

// importCycles works the cycles out once.
func (c *context) importCycles() *importCycles {
	if c.cycles == nil {
		findings, loops := findCycles(c)
		of := map[string]int{}
		for index, modules := range loops {
			for _, module := range modules {
				of[module] = index
			}
		}
		c.cycles = &importCycles{findings, of}
	}
	return c.cycles
}

// cyclic tells whether two modules sit in one import cycle: the finding about it already covers them.
func (c *context) cyclic(a, b string) bool {
	of := c.importCycles().of
	one, ok := of[a]
	if !ok {
		return false
	}
	other, ok := of[b]
	return ok && one == other
}

// findCycles gives the findings, and the modules of every cycle at load time.
func findCycles(c *context) ([]Finding, [][]string) {
	m, facts := c.model, c.facts
	reexports := graph.NewEdges()
	for i := range m.Imports {
		edge := &m.Imports[i]
		if edge.Reexport && edge.Kind != "type" && !strings.HasPrefix(edge.To, "package:") {
			reexports.Add(edge.From, edge.To)
		}
	}
	closures := map[string]map[string]bool{}
	closureOf := func(module string) map[string]bool {
		if closure, ok := closures[module]; ok {
			return closure
		}
		closure := map[string]bool{module: true}
		queue := []string{module}
		for len(queue) > 0 {
			next := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			for _, target := range reexports.Targets(next) {
				if !closure[target] {
					closure[target] = true
					queue = append(queue, target)
				}
			}
		}
		closures[module] = closure
		return closure
	}

	valueReferences := map[string][]*model.Reference{}
	for _, reference := range facts.references {
		if reference.Access == "type" || reference.InDecorator {
			continue
		}
		valueReferences[reference.File] = append(valueReferences[reference.File], reference)
	}

	links := map[string]*link{}
	var order []*link
	for i := range m.Imports {
		edge := &m.Imports[i]
		if edge.Kind == "type" || strings.HasPrefix(edge.To, "package:") || facts.isTest(edge.File) {
			continue
		}
		closure := closureOf(edge.To)
		var uses []*model.Reference
		for _, reference := range valueReferences[edge.File] {
			target := facts.items[reference.Target]
			if target != nil && target.Module != edge.From && closure[target.Module] {
				uses = append(uses, reference)
			}
		}
		allInFunction := true
		for _, use := range uses {
			if !use.InFunction {
				allInFunction = false
				break
			}
		}
		// The go command rejects every import cycle, so in Go none is lazy.
		lazy := facts.languageOf(edge.From) != "go" &&
			(edge.Kind == "dynamic" || (!edge.Reexport && len(uses) > 0 && allInFunction))
		id := edge.From + "\x00" + edge.To
		l, ok := links[id]
		if !ok {
			l = &link{from: edge.From, to: edge.To, edge: edge, used: newOrderedSet(), references: newOrderedSet(), behind: newOrderedSet()}
			links[id] = l
			order = append(order, l)
		}
		if !lazy {
			l.eager = true
		}
		for _, use := range uses {
			if top := facts.topOf(use.Target); top != nil {
				l.used.add(top.Name)
				l.behind.add(top.Module)
			}
			l.references.add(fmt.Sprintf("%s:%d:%d", use.File, use.Line, use.Column))
		}
	}

	graphOf := func(eagerOnly bool) *graph.Edges {
		edges := graph.NewEdges()
		for _, l := range order {
			if l.eager || !eagerOnly {
				edges.Add(l.from, l.to)
			}
		}
		return edges
	}
	nodeSet := newOrderedSet()
	for _, l := range order {
		nodeSet.add(l.from)
		nodeSet.add(l.to)
	}
	nodes := slices.Clone(nodeSet.list)
	slices.SortStableFunc(nodes, textorder.CodeUnits)
	eager := cyclesOnly(graph.StronglyConnected(nodes, graphOf(true)))
	all := cyclesOnly(graph.StronglyConnected(nodes, graphOf(false)))

	// upward is a link from a module up to a folder that holds it.
	upward := func(l *link) bool { return l.from != l.to && facts.within(l.from, l.to) }
	findings := []Finding{}
	report := func(component []string, hidden bool) {
		members := map[string]bool{}
		for _, module := range component {
			members[module] = true
		}
		var inside []*link
		for _, l := range order {
			if members[l.from] && members[l.to] {
				inside = append(inside, l)
			}
		}
		slices.SortStableFunc(inside, func(a, b *link) int {
			if c := textorder.Compare(a.from, b.from); c != 0 {
				return c
			}
			return textorder.Compare(a.to, b.to)
		})
		candidates := inside
		if !hidden {
			candidates = nil
			for _, l := range inside {
				if l.eager {
					candidates = append(candidates, l)
				}
			}
		}
		// A barrel's re-export holds no references of its own; the imports through it are the ones to cut.
		sorted := slices.Clone(candidates)
		slices.SortStableFunc(sorted, func(a, b *link) int {
			if c := number(a.edge.Reexport) - number(b.edge.Reexport); c != 0 {
				return c
			}
			if c := a.weight() - b.weight(); c != 0 {
				return c
			}
			return number(upward(b)) - number(upward(a))
		})
		if len(sorted) == 0 {
			return
		}
		cut := sorted[0]
		notes := make([]Note, 0, len(inside)+2)
		for _, l := range inside {
			used := slices.Clone(l.used.list)
			slices.SortStableFunc(used, textorder.CodeUnits)
			how := ""
			if !l.eager {
				how = " (lazy)"
			}
			uses := ""
			if len(used) > 0 {
				uses = " uses " + strings.Join(used, ", ")
			}
			notes = append(notes, note(fmt.Sprintf("%s -> %s%s at %s:%d%s", Show(l.from), Show(l.to), how, l.edge.File, l.edge.Line, uses)))
		}
		count := cut.weight()
		notes = append(notes, help(fmt.Sprintf("cut %s -> %s: %d %s", Show(cut.from), Show(cut.to), count, pluralWord(count, "reference", "references"))))
		var barrel *link
		for _, l := range inside {
			if !upward(l) {
				continue
			}
			if slices.ContainsFunc(l.behind.list, func(module string) bool { return module != l.to }) {
				barrel = l
				break
			}
		}
		if barrel != nil {
			var files []string
			for _, module := range barrel.behind.list {
				if module != barrel.to && module != barrel.from {
					files = append(files, module)
				}
			}
			slices.SortStableFunc(files, textorder.CodeUnits)
			notes = append(notes, help(fmt.Sprintf("%s imports its own folder's index; import the file directly: %s", Show(barrel.from), strings.Join(showAll(files), ", "))))
		}
		shown := strings.Join(showAll(component), ", ")
		message := fmt.Sprintf("%d modules import each other: %s", len(component), shown)
		severity := "error"
		if hidden {
			message = fmt.Sprintf("a lazy import hides a cycle between %d modules: %s", len(component), shown)
			severity = "warning"
		}
		if noImports[c.facts.languageOf(component[0])] {
			message = fmt.Sprintf("%d modules use each other: %s", len(component), shown)
		}
		findings = append(findings, Finding{
			Rule:     ModuleCycle,
			Key:      "module-cycle:" + strings.Join(showAll(component), "+"),
			Severity: severity,
			Message:  message,
			File:     cut.edge.File,
			Line:     cut.edge.Line,
			Column:   1,
			Notes:    notes,
			Metric:   len(component),
		})
	}

	eagerSets := map[string]bool{}
	for _, component := range eager {
		report(component, false)
		eagerSets[strings.Join(component, "\x00")] = true
	}
	for _, component := range all {
		if eagerSets[strings.Join(component, "\x00")] {
			continue
		}
		report(component, true)
	}
	return findings, eager
}

func cyclesOnly(components [][]string) [][]string {
	var result [][]string
	for _, component := range components {
		if len(component) > 1 {
			result = append(result, component)
		}
	}
	return result
}

func number(flag bool) int {
	if flag {
		return 1
	}
	return 0
}

func pluralWord(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

func showAll(modules []string) []string {
	shown := make([]string, len(modules))
	for i, module := range modules {
		shown[i] = Show(module)
	}
	return shown
}

// orderedSet is a set of strings that remembers insertion order, as a JavaScript Set does.
type orderedSet struct {
	seen map[string]struct{}
	list []string
}

func newOrderedSet() *orderedSet { return &orderedSet{seen: map[string]struct{}{}} }

func (s *orderedSet) add(value string) {
	if _, ok := s.seen[value]; ok {
		return
	}
	s.seen[value] = struct{}{}
	s.list = append(s.list, value)
}

func (s *orderedSet) has(value string) bool {
	_, ok := s.seen[value]
	return ok
}

func (s *orderedSet) len() int { return len(s.list) }
