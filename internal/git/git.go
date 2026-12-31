// Package git runs git on a folder.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/jsjson"
)

// Call is git with more than a folder: variables for its environment and what it reads on stdin.
type Call struct {
	Folder string
	Env    []string
	Input  []byte
}

// inherited are the variables that tell git which repository and which index to work on, whatever the folder. A git hook
// gets them from the git that started it: with the index of the commit being made, checking out another revision would
// write over what is about to be committed.
var inherited = []string{"GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_PREFIX", "GIT_INDEX_FILE",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES"}

// Run returns what git prints. The hooks of the repository stay out of it: what shallowlint does in git is not the
// person's work. Nor does it fetch the large files that Git LFS keeps elsewhere: no code is among them.
func (c Call) Run(args ...string) ([]byte, error) {
	command := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null"}, args...)...)
	command.Dir = c.Folder
	command.Env = append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return slices.Contains(inherited, name)
	}), "GIT_LFS_SKIP_SMUDGE=1")
	command.Env = append(command.Env, c.Env...)
	command.Stdin = bytes.NewReader(c.Input)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		message := jsjson.Trim(stderr.String())
		if message == "" {
			if errors.Is(err, exec.ErrNotFound) {
				message = "spawnSync git ENOENT"
			} else {
				message = "Command failed: git " + strings.Join(args, " ")
			}
		}
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), message)
	}
	return stdout.Bytes(), nil
}

// Line is what git prints in a folder, without the space around it.
func Line(folder string, args ...string) (string, error) {
	output, err := Call{Folder: folder}.Run(args...)
	return jsjson.Trim(string(output)), err
}
