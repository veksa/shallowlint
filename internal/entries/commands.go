package entries

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// Commands that name Python code by its import path and not by a file: `python -m app.worker`,
// `uvicorn app.server:api`, `celery -A app.tasks worker`.

var (
	// pythonModule is a module run by its name, after the interpreter's own flags. A Makefile or a shell script may
	// hold the interpreter in a variable: `$(PYTHON) -m app.worker`.
	pythonModule = regexp.MustCompile(`(?:\bpy(?:thon|py)[\d.]*|\$[({]?\w*(?:PY|py)\w*[)}]?|\b(?:uv|coverage)\s+run|\btorchrun)` +
		`(?:\s+-(?:[XW]\s+\S+|\S+))*?\s+-m\s+([A-Za-z_][\w.]*)`)
	// objectLoader is a program that imports a module by its name and takes an object of it — a WSGI or ASGI server, a
	// task queue — and the rest of its command.
	objectLoader = regexp.MustCompile(`\b(uvicorn|gunicorn|hypercorn|daphne|granian|waitress-serve|uwsgi|flask|litestar|` +
		`celery|faust|taskiq|dramatiq|arq|huey_consumer(?:\.py)?)\b([^\n;&|]*)`)
	// moduleObject is `app.server:api`, `app.server:create_app()` or a module alone.
	moduleObject = regexp.MustCompile(`^([A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*)(?::([A-Za-z_]\w*).*)?$`)
	// appOptions are the options whose value is the module, dotted or not: `celery -A worker`.
	appOptions = map[string]bool{"-A": true, "--app": true, "--module": true}
	// defaultObjects are the names a loader looks for in a module given without an object.
	defaultObjects = []string{"app", "application", "celery", "create_app", "make_app"}

	composeFile   = regexp.MustCompile(`^(?:docker-)?compose(?:[.-][\w.-]+)?\.ya?ml$`)
	commentLine   = regexp.MustCompile(`(?m)^[ \t]*#.*$`)
	commandBreaks = strings.NewReplacer("\\\r\n", " ", "\\\n", " ", `"`, " ", "'", " ", "`", " ", "[", " ", "]", " ", ",", " ")
	// listItem is the start of a YAML list's next item: a command may be written one word an item.
	listItem = regexp.MustCompile(`\n[ \t]*-[ \t]+`)
)

// commandFile tells the files besides shellLike ones whose text runs commands: compose files, GitHub workflows, a
// pyproject.toml with its task runners' tables.
func commandFile(file string) bool {
	return composeFile.MatchString(path.Base(file)) || path.Base(file) == "pyproject.toml" ||
		strings.HasPrefix(file, ".github/workflows/")
}

// commandsOf reads a file's text as commands and keeps the Python modules they name.
func (s *scanner) commandsOf(file string) {
	text := commentLine.ReplaceAllString(string(s.read(file)), "")
	if composeFile.MatchString(path.Base(file)) {
		text = listItem.ReplaceAllString(text, " ")
	}
	s.pythonCommands(path.Dir(file), text)
}

// pythonCommands keeps the modules, and the objects in them, that a command text names by their import path. A module
// run with -m is a program, as one run by its file is; of a package so named, `__main__.py` is one by its name and
// `__init__.py` is only loaded.
func (s *scanner) pythonCommands(dir, text string) {
	text = commandBreaks.Replace(text)
	for _, match := range pythonModule.FindAllStringSubmatch(text, -1) {
		for _, file := range s.pythonFiles(dir, match[1]) {
			if path.Base(file) == "__init__.py" {
				s.objects = append(s.objects, file+"#")
			} else {
				s.entryFiles = append(s.entryFiles, file)
			}
		}
	}
	for _, match := range objectLoader.FindAllStringSubmatch(text, -1) {
		option := ""
		for _, word := range strings.Fields(match[2]) {
			if strings.HasPrefix(word, "-") {
				var given bool
				if option, word, given = strings.Cut(word, "="); !given {
					continue
				}
			}
			named := moduleObject.FindStringSubmatch(word)
			// A bare word is the module only as an app option's value: elsewhere it is a subcommand or another option's.
			if named != nil && (named[2] != "" || strings.Contains(named[1], ".") || appOptions[option]) {
				s.loadedObject(dir, match[1], named[1], named[2])
			}
			option = ""
		}
	}
}

// loadedObject keeps the object a loader takes from a module: the one named, else those of the names loaders look for.
func (s *scanner) loadedObject(dir, loader, module, object string) {
	files := s.pythonFiles(dir, module)
	if at := strings.LastIndexByte(module, '.'); len(files) == 0 && object == "" && at > 0 {
		// `arq app.worker.Settings` names the object as one more part of the path.
		files, object = s.pythonFiles(dir, module[:at]), module[at+1:]
	}
	if loader == "celery" && object == "" {
		// Celery takes a package's app from its celery.py.
		files = append(files, s.pythonFiles(dir, module+".celery")...)
	}
	for _, file := range files {
		s.objects = append(s.objects, file+"#"+object)
		if object == "" {
			for _, name := range defaultObjects {
				s.objects = append(s.objects, file+"#"+name)
			}
		}
	}
}

// pythonFiles are the files a module's import path may name in a command: from the command text's folder or the
// nearest folder above it that has the module, with `src` beside each; else from the folders Python code is run from
// (pythonRoots), as a compose file at the root names a service's module.
func (s *scanner) pythonFiles(dir, module string) []string {
	inner := strings.ReplaceAll(module, ".", "/")
	at := func(base string) string {
		for _, stem := range []string{joinDir(base, inner), joinDir(joinDir(base, "src"), inner)} {
			for _, file := range []string{stem + "/__init__.py", stem + ".py"} {
				if s.have[file] {
					return file
				}
			}
		}
		return ""
	}
	for base := dir; ; base = path.Dir(base) {
		if file := at(base); file != "" {
			return []string{file}
		}
		if base == "." || base == "" || base == "/" {
			break
		}
	}
	var files []string
	for _, root := range s.pythonRoots {
		if file := at(root); file != "" {
			files = append(files, file)
		}
	}
	return files
}

// pythonRoots are the folders Python code is run from: each Python project's, and each with an image or a list of
// requirements of its own.
func pythonRoots(files []string, projects []model.ProjectSummary) []string {
	var roots []string
	for _, project := range projects {
		if project.Language == "python" {
			roots = append(roots, project.Dir)
		}
	}
	for _, file := range files {
		if base := path.Base(file); base == "requirements.txt" || base == "Dockerfile" {
			roots = append(roots, joinDir(path.Dir(file), ""))
		}
	}
	slices.Sort(roots)
	return slices.Compact(roots)
}
