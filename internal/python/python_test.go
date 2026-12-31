package python

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

// build reads files given as path → text, all in one project at the root.
func build(t *testing.T, files map[string]string) *Result {
	t.Helper()
	return buildProjects(t, files, "")
}

// buildProjects reads the files as the projects of the folders given: a file is of the longest one that holds it.
func buildProjects(t *testing.T, files map[string]string, dirs ...string) *Result {
	t.Helper()
	root := t.TempDir()
	var list []string
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, ".py") {
			list = append(list, name)
		}
	}
	sort.Strings(list)
	projects := make([]Project, len(dirs))
	for i, dir := range dirs {
		projects[i] = Project{Config: join(dir, "pyproject.toml"), Dir: dir}
	}
	for _, name := range list {
		best := 0
		for i, dir := range dirs {
			if (dir == "" || strings.HasPrefix(name, dir+"/")) && len(dir) >= len(dirs[best]) {
				best = i
			}
		}
		projects[best].Files = append(projects[best].Files, name)
	}
	return Build(root, projects, nil)
}

func itemNamed(t *testing.T, r *Result, name string) model.Item {
	t.Helper()
	for _, it := range r.Items {
		if qualified(r, it) == name {
			return it
		}
	}
	t.Fatalf("no item %s", name)
	return model.Item{}
}

// qualified is an item's name with its parents': Engine.speed.
func qualified(r *Result, it model.Item) string {
	name := it.Name
	for it.Parent != nil {
		for _, parent := range r.Items {
			if parent.Key == *it.Parent {
				it = parent
				name = parent.Name + "." + name
				break
			}
		}
	}
	return name
}

// refs lists the references to an item as `file:line access`.
func refs(r *Result, target model.Item) []string {
	var out []string
	for _, ref := range r.References {
		if ref.Target == target.Key {
			out = append(out, fmt.Sprintf("%s:%d %s", ref.File, ref.Line, ref.Access))
		}
	}
	return out
}

func edges(r *Result) []string {
	var out []string
	for _, edge := range r.Imports {
		line := edge.From + " -> " + edge.To + " " + edge.Kind
		if edge.Reexport {
			line += " reexport"
		}
		out = append(out, line)
	}
	return out
}

func TestKindsFollowWhatTheClassDeclares(t *testing.T) {
	r := build(t, map[string]string{"demo/kinds.py": `
from abc import ABC, abstractmethod
from dataclasses import dataclass
from enum import Enum
from typing import NamedTuple, Protocol, TypedDict


class Store(Protocol):
    def get(self) -> int: ...


class Sink(ABC):
    @abstractmethod
    def put(self) -> None: ...


@dataclass(frozen=True)
class Shape:
    width: int


class Pair(NamedTuple):
    left: int


class Wire(TypedDict):
    id: int


class Level(Enum):
    LOW = 1


class Engine:
    limit = 3

    def __init__(self) -> None:
        self.speed = 0
        self._load = 0
        self.__ticks = 0

    @property
    def ticks(self) -> int:
        return self.__ticks
`})
	for name, want := range map[string]string{
		"Store": "interface", "Store.get": "method", "Sink": "class", "Shape": "class", "Pair": "class",
		"Wire": "interface", "Level": "enum", "Level.LOW": "enum-member", "Engine.speed": "field",
		"Engine.ticks": "accessor", "Engine.limit": "field",
	} {
		if got := itemNamed(t, r, name).Kind; got != want {
			t.Errorf("%s: kind %s, want %s", name, got, want)
		}
	}
	for _, name := range []string{"Shape", "Pair", "Wire"} {
		if !itemNamed(t, r, name).DataShape {
			t.Errorf("%s is no data shape", name)
		}
	}
	if !itemNamed(t, r, "Sink").Abstract || !itemNamed(t, r, "Store").Abstract {
		t.Error("contracts are not abstract")
	}
	if !itemNamed(t, r, "Shape.width").Readonly {
		t.Error("a frozen dataclass's field is not readonly")
	}
	for name, want := range map[string]string{"Engine.speed": "public", "Engine._load": "private", "Engine.__ticks": "#private"} {
		if got := itemNamed(t, r, name).Visibility; got != want {
			t.Errorf("%s: visibility %s, want %s", name, got, want)
		}
	}
}

func TestAllNamesTheExportsAndStarImportsFollowIt(t *testing.T) {
	r := build(t, map[string]string{
		"demo/__init__.py": "from .show import *\n",
		"demo/show.py":     "__all__ = ['show']\n__all__ += ['_shown']\n\ndef show(): ...\n\ndef _shown(): ...\n\ndef hidden(): ...\n",
		"app.py":           "from demo import show, hidden, _shown\n\nshow()\nhidden()\n_shown()\n",
	})
	for name, want := range map[string]bool{"show": true, "_shown": true, "hidden": false} {
		if got := itemNamed(t, r, name).Exported; got != want {
			t.Errorf("%s: exported %v, want %v", name, got, want)
		}
	}
	if got := refs(r, itemNamed(t, r, "show")); !reflect.DeepEqual(got, []string{"app.py:1 read", "app.py:3 call"}) {
		t.Errorf("show: %q", got)
	}
	if got := refs(r, itemNamed(t, r, "hidden")); len(got) != 0 {
		t.Errorf("a name outside __all__ came through the star: %q", got)
	}
}

func TestImportsAreValueTypeOrDynamic(t *testing.T) {
	r := build(t, map[string]string{
		"demo/__init__.py": "",
		"demo/a.py": `from typing import TYPE_CHECKING
import demo.b.c
import requests

if TYPE_CHECKING:
    from demo.d import D


def later() -> None:
    from . import d
`,
		"demo/b/__init__.py": "",
		"demo/b/c.py":        "",
		"demo/d.py":          "class D: ...\n",
	})
	want := []string{
		"demo/a -> package:typing value", "demo/a -> demo/b/c value", "demo/a -> package:requests value",
		"demo/a -> demo/d type", "demo/a -> demo/d dynamic",
	}
	if got := edges(r); !reflect.DeepEqual(got, want) {
		t.Errorf("edges %q\nwant %q", got, want)
	}
}

func TestAttributesResolveThroughTheTypesTheCodeStates(t *testing.T) {
	r := build(t, map[string]string{
		"demo/__init__.py": "",
		"demo/engine.py": `from typing import Optional


class Gauge:
    def read(self) -> int:
        return 1


class Engine:
    def __init__(self) -> None:
        self.gauge = Gauge()

    def __enter__(self) -> "Engine":
        return self

    def __exit__(self, *args: object) -> None: ...


def make() -> Optional[Engine]:
    return Engine()
`,
		"demo/use.py": `from demo.engine import Engine, make


def run(engine: Engine) -> None:
    engine.gauge.read()
    made = make()
    if made:
        made.gauge.read()
    with Engine() as opened:
        opened.gauge.read()
    for each in [Engine()]:
        each.gauge.read()
`,
	})
	if got := refs(r, itemNamed(t, r, "Gauge.read")); !reflect.DeepEqual(got,
		[]string{"demo/use.py:5 call", "demo/use.py:8 call", "demo/use.py:10 call", "demo/use.py:12 call"}) {
		t.Errorf("read: %q", got)
	}
}

func TestASubclassAssigningABaseFieldWritesTheBaseOne(t *testing.T) {
	r := build(t, map[string]string{"demo/model.py": `
class Base:
    name: str

    def __init__(self) -> None:
        self.name = ""


class Child(Base):
    def __init__(self) -> None:
        super().__init__()
        self.name = "child"
        self.extra = 1
`})
	for _, it := range r.Items {
		if qualified(r, it) == "Child.name" {
			t.Error("the subclass declared the base's field again")
		}
	}
	if got := refs(r, itemNamed(t, r, "Base.name")); !slices.Contains(got, "demo/model.py:12 write") {
		t.Errorf("Base.name: %q", got)
	}
	itemNamed(t, r, "Child.extra")
}

func TestAClassFieldAssignedOnlyThroughValuesIsNotStatic(t *testing.T) {
	r := build(t, map[string]string{
		"demo/items.py": `
class Items(list):
    complete = True
    made = 0
    shared = []


def stamp(rows, done):
    out = Items(rows)
    out.complete = done
    out.made = 1
    Items.made = 2
    return out
`,
		"demo/use.py": `
from demo.items import Items


def failed(rows):
    out = Items(rows)
    out.complete = False
    out.shared.append(1)
    return out
`,
	})
	for name, static := range map[string]bool{"Items.complete": false, "Items.made": true, "Items.shared": true} {
		if got := itemNamed(t, r, name).Static; got != static {
			t.Errorf("%s: static %v, want %v", name, got, static)
		}
	}
}

func TestScriptsImportTheirNeighbours(t *testing.T) {
	r := build(t, map[string]string{
		"scripts/tool.py":     "from helpers import twice\n\ntwice()\n",
		"scripts/helpers.py":  "def twice(): ...\n",
		"json.py":             "def dumps(): ...\n",
		"scripts/json_use.py": "import json\n\njson.dumps()\n",
	})
	if got := refs(r, itemNamed(t, r, "twice")); len(got) != 2 {
		t.Errorf("twice: %q", got)
	}
	// A folder only guessed to be on the path does not hide the standard library.
	if got := refs(r, itemNamed(t, r, "dumps")); len(got) != 0 {
		t.Errorf("dumps: %q", got)
	}
}

func TestAScriptImportsFromTheFolderItPutsOnThePath(t *testing.T) {
	r := build(t, map[string]string{
		"assets/stage/source/stage.py": "import os\nimport sys\n\n" +
			"sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', '_pipeline'))\n\n" +
			"import common\n\ncommon.export()\n",
		"assets/_pipeline/common.py": "def export(): ...\n",
	})
	if got := refs(r, itemNamed(t, r, "export")); len(got) != 1 {
		t.Errorf("export: %q", got)
	}
}

func TestTheModelIsTheSameOnEveryRun(t *testing.T) {
	files := map[string]string{
		"demo/__init__.py": "from .a import A\nfrom .b import B\n",
		"demo/a.py":        "from .b import B\n\nclass A:\n    def __init__(self):\n        self.b = B()\n",
		"demo/b.py":        "class B:\n    x = 1\n\n    def f(self):\n        return self.x\n",
	}
	first, second := build(t, files), build(t, files)
	if !reflect.DeepEqual(first, second) {
		t.Error("two runs differ")
	}
}

func TestGeneratedFilesAreListedAndNotInTheModel(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"demo/api_pb2.py":  "X = 1\n",
		"demo/schema.py":   "# -*- coding: utf-8 -*-\n# Code generated by a tool. DO NOT EDIT.\nY = 2\n",
		"demo/vendored.py": "Z = 3\n",
		"demo/hand.py":     "# A module written by hand.\nW = 4\n",
	}
	var list []string
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
		list = append(list, name)
	}
	sort.Strings(list)
	byConfig := func(file string) string {
		if file == "demo/vendored.py" {
			return "config"
		}
		return ""
	}
	r := Build(root, []Project{{Config: "pyproject.toml", Dir: "", Files: list}}, byConfig)
	want := []model.Pair{
		{Key: "demo/api_pb2.py", Value: "generated path"}, {Key: "demo/schema.py", Value: "generated header"},
		{Key: "demo/vendored.py", Value: "config"},
	}
	if !reflect.DeepEqual(r.Generated, want) {
		t.Errorf("generated %+v", r.Generated)
	}
	if len(r.Items) != 1 || r.Items[0].Name != "W" || r.Projects[0].Files != 1 {
		t.Errorf("items %+v, projects %+v", r.Items, r.Projects)
	}
}

// A program runs the generated files, as Alembic runs its revisions: what they use of the code is in use.
func TestWhatAGeneratedFileUsesStaysInTheModel(t *testing.T) {
	r := build(t, map[string]string{
		"app/__init__.py":              "",
		"app/columns.py":               "class Money:\n    def unit(self): ...\n\n\ndef spare(): ...\n",
		"app/setup.py":                 "print('ready')\n",
		"alembic/versions/1_orders.py": "import app.setup\nfrom app.columns import Money\nfrom alembic import op\n\nLIMIT = 3\n\n\ndef upgrade():\n    op.add(Money().unit(), LIMIT)\n",
		"alembic/versions/2_test.py":   "import pytest\nfrom app.columns import spare\n\nspare()\n",
	})
	want := []model.LeftOutUse{
		{Target: itemNamed(t, r, "Money").Key}, {Target: itemNamed(t, r, "Money.unit").Key}, {Import: "app/setup"}, {Import: "app/columns"},
	}
	if !reflect.DeepEqual(r.LeftOutUses, want) {
		t.Errorf("uses %+v, want %+v", r.LeftOutUses, want)
	}
	if len(r.References) != 0 || len(r.Items) != 3 || len(r.Imports) != 0 {
		t.Errorf("references %+v, items %+v, imports %+v", r.References, r.Items, r.Imports)
	}
}

func TestAFileThatImportsATestFrameworkIsATest(t *testing.T) {
	r := build(t, map[string]string{
		"pyproject.toml":   "",
		"app/core.py":      "def run():\n    return 1\n",
		"app/checks.py":    "from unittest.mock import patch\nfrom app.core import run\n",
		"app/fixtures.py":  "import pytest\n",
		"app/late.py":      "def probe():\n    import unittest\n",
		"app/mentions.py":  "# import pytest\nTEXT = 'import unittest'\n",
		"app/pytesting.py": "import pytesting\n",
	})
	want := []string{"app/checks.py", "app/fixtures.py", "app/late.py"}
	if !reflect.DeepEqual(r.Tests, want) {
		t.Errorf("tests %v, want %v", r.Tests, want)
	}
	// Their code is still read: a test's uses of the code are references.
	found := false
	for _, ref := range r.References {
		found = found || ref.File == "app/checks.py"
	}
	if !found {
		t.Error("no reference from the test file")
	}
}

// A file whose top level does something by itself is a script; one that declares names, fills its tables, sets the
// process up or answers a missing import is a module.
func TestAFileThatDoesSomethingWhenRunIsAScript(t *testing.T) {
	r := build(t, map[string]string{
		"run/total.py":    "import sys\n\nlate = len(sys.argv)\nprint(late)\n",
		"run/clean.py":    "import os\n\nfor name in os.listdir('.'):\n    if name.endswith('.tmp'):\n        os.remove(name)\n",
		"run/page.py":     "from pathlib import Path\n\nwith open('in') as source:\n    Path('out').write_text(source.read())\n",
		"run/exit.py":     "def main(): ...\n\nraise SystemExit(main())\n",
		"run/try.py":      "import shutil\n\ntry:\n    shutil.rmtree('out')\nexcept OSError:\n    pass\n",
		"lib/names.py":    "import sys\n\nNAMES = []\nNAMES.append('a')\nsys.path.insert(0, 'lib')\n\ndef f(): print(1)\n",
		"lib/logs.py":     "import logging\n\nlogging.basicConfig(level='INFO')\nlog = logging.getLogger(__name__)\nlog.setLevel('DEBUG')\n",
		"lib/optional.py": "try:\n    import fast\nexcept ImportError:\n    print('no fast')\n\ndef f(): ...\n",
		"lib/guarded.py":  "if VERSION < 3:\n    raise RuntimeError('too old')\n\ndef f(): ...\n",
		"lib/typed.py":    "from typing import TYPE_CHECKING\n\nif TYPE_CHECKING:\n    reveal_type(1)\n",
		"pkg/__init__.py": "print('loaded')\n",
		"test_it.py":      "import pytest\n\npytest.main()\n",
	})
	want := []string{"run/clean.py", "run/exit.py", "run/page.py", "run/total.py", "run/try.py"}
	if !reflect.DeepEqual(r.Scripts, want) {
		t.Errorf("scripts %v, want %v", r.Scripts, want)
	}
}

// `uvicorn.run("app.server:api")` imports app/server.py when it runs and takes its api.
func TestAStringThatNamesAModulesObjectUsesIt(t *testing.T) {
	r := build(t, map[string]string{
		"app/__init__.py": "",
		"app/server.py":   "from app.routes import routes\n\napi = dict(routes())\nold = {}\n",
		"app/routes.py":   "def routes(): ...\n",
		"run.py": "import uvicorn\n\n\"\"\"app.server:old\"\"\"\nuvicorn.run('app.server:api', port=8000)\nuvicorn.run('app.server:routes')\n" +
			"KEYS = ['app.server:gone', 'app:server', 'cache:api', 'app.server']\n",
	})
	if got, want := refs(r, itemNamed(t, r, "api")), []string{"run.py:4 read"}; !reflect.DeepEqual(got, want) {
		t.Errorf("api: %q, want %q", got, want)
	}
	if got, want := refs(r, itemNamed(t, r, "routes")), []string{"app/server.py:1 read", "app/server.py:3 call", "run.py:5 read"}; !reflect.DeepEqual(got, want) {
		t.Errorf("routes: %q, want %q", got, want)
	}
	if got := refs(r, itemNamed(t, r, "old")); len(got) != 0 {
		t.Errorf("old: %q", got)
	}
	if got, want := edges(r), []string{"app/server -> app/routes value", "run -> package:uvicorn value",
		"run -> app/server dynamic", "run -> app/server dynamic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("edges %q, want %q", got, want)
	}
}

// A name none of a project's own folders has is another project's when that one alone has the module; its own win.
// `import_module("app.late")` is an import put off until it is needed: what the code reads of its value is the module's.
func TestAModuleLoadedByItsNameIsTheValueOfTheCall(t *testing.T) {
	r := build(t, map[string]string{
		"app/__init__.py":  "import importlib\n\nimportlib.import_module('.near', __name__).ready()\n",
		"app/near.py":      "def ready(): ...\n",
		"app/late.py":      "def start(): ...\n\n\ndef spare(): ...\n",
		"app/sub/up.py":    "def climb(): ...\n",
		"app/sub/here.py":  "from importlib import import_module\n\nimport_module('..late', package='app.sub').start()\nup = import_module('.up', __package__)\nup.climb()\n",
		"app/heavy.py":     "def solve(): ...\n",
		"app/main.py":      "import importlib\n\n\ndef run():\n    heavy = importlib.import_module('app.heavy')\n    return heavy.solve()\n",
		"app/unknown.py":   "import importlib\n\nimportlib.import_module('.late', where()).spare()\nimportlib.import_module('json').loads('1')\nimportlib.import_module('.')\n",
		"app/somewhere.py": "from other import import_module\n\nimport_module('app.late').spare()\n",
	})
	for name, want := range map[string][]string{
		"ready": {"app/__init__.py:3 call"}, "start": {"app/sub/here.py:3 call"}, "climb": {"app/sub/here.py:5 call"},
		"solve": {"app/main.py:6 call"}, "spare": nil,
	} {
		if got := refs(r, itemNamed(t, r, name)); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	want := []string{"app -> package:importlib value", "app -> app/near dynamic", "app/main -> package:importlib value", "app/main -> app/heavy dynamic",
		"app/somewhere -> package:other value", "app/sub/here -> package:importlib value", "app/sub/here -> app/late dynamic",
		"app/sub/here -> app/sub/up dynamic", "app/unknown -> package:importlib value"}
	if got := edges(r); !reflect.DeepEqual(got, want) {
		t.Errorf("edges %q\nwant  %q", got, want)
	}
}

func TestAnImportMayNameAnotherProjectOfTheRepository(t *testing.T) {
	r := buildProjects(t, map[string]string{
		"api/api/__init__.py":         "",
		"api/api/run.py":              "import acme.core.text\nfrom kit import tidy\nfrom common import text\nfrom shared import near\nimport docker\nfrom kit.missing import x\nimport json\nfrom api.version import V\n",
		"api/shared.py":               "near = 1\n",
		"kit/src/kit/__init__.py":     "def tidy(): ...\n",
		"kit/shared.py":               "near = 2\n",
		"kit/json.py":                 "x = 1\n",
		"core/src/acme/core/text.py":  "",
		"one/common/__init__.py":      "text = 1\n",
		"two/common/__init__.py":      "text = 2\n",
		"two/docker/build.py":         "",
		"two/api/__init__.py":         "",
		"two/api/version.py":          "V = 1\n",
		"three/src/acme/http/text.py": "",
	}, "api", "kit", "core", "one", "two", "three")
	var got []string
	for _, edge := range edges(r) {
		if strings.HasPrefix(edge, "api/api/run -> ") {
			got = append(got, strings.TrimPrefix(edge, "api/api/run -> "))
		}
	}
	want := []string{
		"core/src/acme/core/text value", "kit/src/kit value", "package:common value", "api/shared value",
		"package:docker value", "package:json value",
	}
	if !slices.Equal(got, want) {
		t.Errorf("edges %q, want %q", got, want)
	}
}
