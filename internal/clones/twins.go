package clones

import (
	"cmp"
	"hash/fnv"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

const (
	// twinFloor is the fewest tokens a function needs to be compared with its namesakes: shorter ones, a getter or a
	// call passed on, are alike in every module.
	twinFloor = 25
	// minShared is the fewest distinctive names two modules must both declare before their functions are compared.
	minShared = 4
	// maxCompared caps the tokens of a body the comparison reads: past it, the bodies are told apart by length.
	maxCompared = 3000
)

// function is a named function body of a file: its tokens as shapeOf makes them.
type function struct {
	file, unit, language, name string
	line                       int
	hash, literals             string
	shape                      []uint32
}

// commonNames are names many unrelated modules declare for a framework or a language to call: constructors, hooks,
// protocol methods. Their bodies are alike by the framework's design, so they are not compared at all.
var commonNames = map[string]bool{}

// genericNames say little about what a function does: two modules that both have them are compared on them, but they
// never make two modules a pair.
var genericNames = map[string]bool{}

func init() {
	for _, name := range strings.Fields(`new default fmt constructor render main init deinit equals hashCode toString
		String Error describe test ngOnInit ngOnDestroy ngOnChanges componentDidMount componentWillUnmount
		componentDidUpdate shouldComponentUpdate getDerivedStateFromProps onCreate onDestroy onStart onStop onResume
		onPause onCreateView onViewCreated onDestroyView viewDidLoad viewWillAppear viewDidAppear viewWillDisappear
		layoutSubviews encode decode toJSON fromJSON toJson fromJson ServeHTTP Len Less Swap Unwrap MarshalJSON
		UnmarshalJSON drop eq hash clone deref deref_mut setUp tearDown setup_method teardown_method`) {
		commonNames[name] = true
	}
	for _, name := range strings.Fields(`run execute handle call invoke apply get set put update delete remove create
		build make from into open close start stop setup dispose destroy reset clear load save parse validate
		serialize deserialize to_dict from_dict as_dict dict json next index len is_empty Read Write Close Is As
		forward body handler middleware reducer selector process format convert transform`) {
		genericNames[name] = true
	}
}

// common: a name the comparison leaves out — one in commonNames, or a Python dunder method.
func common(name string) bool {
	return commonNames[name] || strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__")
}

// shapeOf is a body's tokens as the comparison reads them: every name that is not a keyword or a member made one, and
// each token hashed to a number. Literals stay as written: two shapes drawn by other numbers are not near copies.
func shapeOf(tokens []token) []uint32 {
	shape := make([]uint32, len(tokens))
	for i, t := range tokens {
		value := t.value
		if t.kind == name {
			member := i > 0 && tokens[i-1].kind == punct && (tokens[i-1].value == "." || tokens[i-1].value == "?.")
			if !member && !keywords[t.value] {
				value = "\x00$"
			}
		}
		h := fnv.New32a()
		h.Write([]byte(value))
		shape[i] = h.Sum32()
	}
	return shape
}

// twins pairs the modules of one language that declare at least minShared distinctive names in common, and compares
// the bodies of every name they share. A distinctive name is not a generic one and is declared by few modules: at
// most 8, or one in a hundred. elsewhere are the declarations of a name in files that are not compared.
func twins(functions []function, elsewhere map[string]int) []model.Twin {
	type key struct{ unit, name string }
	byUnit := map[key][]*function{}
	language := map[string]string{}
	unitsOf := map[string][]string{}
	for i := range functions {
		f := &functions[i]
		if common(f.name) {
			continue
		}
		k := key{f.unit, f.name}
		if byUnit[k] == nil {
			unitsOf[f.name] = append(unitsOf[f.name], f.unit)
		}
		byUnit[k] = append(byUnit[k], f)
		language[f.unit] = f.language
	}
	maxUnits := max(8, len(language)/100)
	type pair struct{ a, b string }
	sharedNames := map[pair][]string{}
	distinctive := map[pair]int{}
	for name, units := range unitsOf {
		if len(units) < 2 {
			continue
		}
		slices.Sort(units)
		for i, a := range units {
			for _, b := range units[i+1:] {
				if language[a] != language[b] {
					continue
				}
				p := pair{a, b}
				sharedNames[p] = append(sharedNames[p], name)
				if len(units)+elsewhere[name] <= maxUnits && !genericNames[name] {
					distinctive[p]++
				}
			}
		}
	}
	var found []model.Twin
	for p, count := range distinctive {
		if count < minShared {
			continue
		}
		for _, name := range sharedNames[p] {
			found = append(found, bestTwin(name, byUnit[key{p.a, name}], byUnit[key{p.b, name}]))
		}
	}
	slices.SortFunc(found, func(x, y model.Twin) int {
		return cmp.Or(strings.Compare(x.A.File, y.A.File), x.A.Line-y.A.Line, strings.Compare(x.B.File, y.B.File),
			x.B.Line-y.B.Line)
	})
	return found
}

// bestTwin compares the functions of one name in two modules, a few of each, and keeps the most alike pair.
func bestTwin(name string, as, bs []*function) model.Twin {
	var best model.Twin
	best.Similarity = -1
	for _, a := range as[:min(len(as), 3)] {
		for _, b := range bs[:min(len(bs), 3)] {
			similarity := similarity(a.shape, b.shape)
			if similarity <= best.Similarity {
				continue
			}
			best = model.Twin{Name: name, Similarity: similarity, Exact: a.hash == b.hash && Copies(a.literals, b.literals),
				A: model.TwinSide{Module: a.unit, File: a.file, Line: a.line, Tokens: len(a.shape)},
				B: model.TwinSide{Module: b.unit, File: b.file, Line: b.line, Tokens: len(b.shape)}}
		}
	}
	return best
}

// similarity is twice the longest common subsequence of two shapes over their total length, in percent. Bodies whose
// lengths alone keep them under half alike, or that are too long to compare, get that bound instead.
func similarity(a, b []uint32) int {
	if len(a) > len(b) {
		a, b = b, a
	}
	bound := 200 * len(a) / (len(a) + len(b))
	if bound < 50 || len(b) > maxCompared {
		return min(bound, 49)
	}
	row := make([]int, len(b)+1)
	for _, x := range a {
		diagonal := 0
		for j, y := range b {
			above := row[j+1]
			if x == y {
				row[j+1] = diagonal + 1
			} else if row[j] > above {
				row[j+1] = row[j]
			}
			diagonal = above
		}
	}
	return 200 * row[len(b)] / (len(a) + len(b))
}
