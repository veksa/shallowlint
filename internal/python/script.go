package python

import (
	"strings"

	"github.com/veksa/shallowlint/internal/python/parser"
)

// setup are the functions module-level code calls to set the process up for the code beside it — logging, warnings,
// the environment, a random seed — besides those named `set…`. A file whose top level calls nothing else does no
// work of its own.
var setup = map[string]bool{"basicConfig": true, "dictConfig": true, "fileConfig": true, "addHandler": true,
	"captureWarnings": true, "filterwarnings": true, "simplefilter": true, "warn": true, "load_dotenv": true,
	"seed": true, "manual_seed": true}

// works tells whether running the file does something by itself: a call that stands alone at its top level
// (`print(total)`, `sys.exit(late)`, `Path(out).write_text(page)`), in a loop, a condition, a with or a try too, or
// `raise SystemExit(…)`. A file that only declares names, fills its tables (`NAMES.append(…)`) or sets the process up
// (`logging.basicConfig()`) does not: it is a module for others to import.
func (f *file) works(list []parser.Stmt) bool {
	for _, stmt := range list {
		switch n := stmt.(type) {
		case *parser.ExprStmt:
			value := n.Value
			if await, ok := value.(*parser.Await); ok {
				value = await.Value
			}
			if call, ok := value.(*parser.Call); ok && !f.prepares(call) {
				return true
			}
		case *parser.Raise:
			exc := n.Exc
			if call, ok := exc.(*parser.Call); ok {
				exc = call.Func
			}
			if name, ok := exc.(*parser.Name); ok && name.ID == "SystemExit" {
				return true
			}
		case *parser.If:
			if !typeChecking(n.Test) && f.works(n.Body) || f.works(n.Else) {
				return true
			}
		case *parser.For:
			if f.works(n.Body) || f.works(n.Else) {
				return true
			}
		case *parser.While:
			if f.works(n.Body) || f.works(n.Else) {
				return true
			}
		case *parser.With:
			if f.works(n.Body) {
				return true
			}
		case *parser.Try:
			// A handler answers a failure (`except ImportError: print(…)`): it is not what the file is for.
			if f.works(n.Body) || f.works(n.Else) || f.works(n.Finally) {
				return true
			}
		case *parser.Match:
			for _, mc := range n.Cases {
				if f.works(mc.Body) {
					return true
				}
			}
		}
	}
	return false
}

// prepares: a call that fills a container (`TABLE.update(…)`, `sys.path.insert(0, lib)`) or sets the process up.
func (f *file) prepares(call *parser.Call) bool {
	name := shortName(call.Func)
	if setup[name] || strings.HasPrefix(name, "set") {
		return true
	}
	attribute, ok := call.Func.(*parser.Attribute)
	if !ok || !mutators[name] {
		return false
	}
	// `os.remove(path)` is a module's function, not a container's method.
	receiver, ok := attribute.Value.(*parser.Name)
	return !ok || f.top[receiver.ID] == nil || f.top[receiver.ID].kind != bImport
}
