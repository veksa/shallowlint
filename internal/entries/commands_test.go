package entries

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

// scanText scans a repository of files with text and of empty ones, given by name.
func scanText(t *testing.T, texts map[string]string, empty []string, projects []model.ProjectSummary) *model.Entries {
	t.Helper()
	root := t.TempDir()
	files := slices.Clone(empty)
	for name, text := range texts {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, name)
	}
	slices.Sort(files)
	return Scan(root, files, projects)
}

func TestCommandsNamePythonModulesByTheirImportPath(t *testing.T) {
	sources := []string{"app/__init__.py", "app/server.py", "app/tasks.py", "app/worker.py", "app/jobs/__init__.py",
		"app/jobs/celery.py", "worker.py", "http/server.py"}
	for _, c := range []struct {
		file, text string
		// want are the objects taken from modules, and the files run as programs, by their names.
		want []string
	}{
		{"Dockerfile", "CMD [\"uvicorn\", \"app.server:api\", \"--host\", \"0.0.0.0\"]\n", []string{"app/server.py#api"}},
		{"Dockerfile", "CMD exec gunicorn -w 4 -k uvicorn.workers.UvicornWorker \\\n  app.server:create_api()\n", []string{"app/server.py#create_api"}},
		{"Dockerfile", "# CMD uvicorn app.server:api\nRUN chown app:app /data\n", nil},
		{"Procfile", "web: gunicorn app.server:api.wsgi --log-file -\nworker: python -u -m app.worker\n", []string{"app/server.py#api", "app/worker.py"}},
		{"Makefile", "work:\n\t$(PYTHON) -m app.worker\ncheck:\n\tpytest -m app\n\tpython run.py -m app\n", []string{"app/worker.py"}},
		{"run.sh", "coverage run -m worker\nuv run python -X dev -m app.tasks && arq app.worker.Settings\n", []string{"app/worker.py#Settings", "app/tasks.py", "worker.py"}},
		{"compose.yaml", "services:\n  api:\n    image: redis:7\n    command:\n      - uvicorn\n      - app.server:api\n    ports:\n      - \"8000:8000\"\n", []string{"app/server.py#api"}},
		{"docker-compose.prod.yml", "services:\n  api:\n    command: bash -c \"python -m app.worker && uvicorn --app=app.server:api\"\n", []string{"app/server.py#api", "app/worker.py"}},
		{".github/workflows/seed.yml", "steps:\n  - run: python -m app.worker\n  - run: pytest -m app\n", []string{"app/worker.py"}},
		{"package.json", `{"scripts": {"api": "uvicorn app.server:api --reload"}}`, []string{"app/server.py#api"}},
		{"pyproject.toml", "[tool.poe.tasks]\nserve = \"uvicorn app.server:api\"\n", []string{"app/server.py#api"}},
		// A queue's bare words are its subcommands and queues, but the value of -A is a module.
		{"run.sh", "celery -A app.jobs worker -Q app,worker\n", []string{
			"app/jobs/__init__.py#", "app/jobs/__init__.py#app", "app/jobs/__init__.py#application", "app/jobs/__init__.py#celery",
			"app/jobs/__init__.py#create_app", "app/jobs/__init__.py#make_app",
			"app/jobs/celery.py#", "app/jobs/celery.py#app", "app/jobs/celery.py#application", "app/jobs/celery.py#celery",
			"app/jobs/celery.py#create_app", "app/jobs/celery.py#make_app"}},
		// `python -m` of a package runs its __main__.py and loads its __init__.py.
		{"run.sh", "python3.13 -m app.jobs\n", []string{"app/jobs/__init__.py#"}},
		{"notes.txt", "uvicorn app.server:api\n", nil},
	} {
		found := scanText(t, map[string]string{c.file: c.text}, sources, nil)
		if got := slices.Concat(found.Objects, found.Files); !slices.Equal(got, c.want) {
			t.Errorf("%s %q: objects and files %q, want %q", c.file, c.text, got, c.want)
		}
	}
}

// A command's module is looked up from its file's folder and those above it, src beside each, then from the folders
// Python code is run from: a compose file at the root names a service's module.
func TestACommandsModuleIsLookedUpWhereItRuns(t *testing.T) {
	texts := map[string]string{
		"compose.yaml":         "command: uvicorn app.server:api\n",
		"billing/ops/start.sh": "uvicorn app.server:billing\n",
		"mail/Dockerfile":      "CMD uvicorn app.server:mail\n",
	}
	sources := []string{"billing/src/app/server.py", "mail/app/server.py", "old/app/server.py", "shop/app/server.py"}
	got := scanText(t, texts, sources, []model.ProjectSummary{{Dir: "shop", Language: "python"}, {Dir: "old", Language: "go"}}).Objects
	want := []string{"billing/src/app/server.py#billing", "mail/app/server.py#api", "mail/app/server.py#mail", "shop/app/server.py#api"}
	if !slices.Equal(got, want) {
		t.Errorf("objects %q, want %q", got, want)
	}
}
