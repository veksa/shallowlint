package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/copies"
	"github.com/veksa/shallowlint/internal/jsjson"
)

// What the text report lists without --all: the folders that save the most lines, and the files of each that do.
const (
	shownGroups = 30
	shownFiles  = 8
)

// copiesCommand reports the code that stands in several of the repositories the folders hold.
func copiesCommand(folders []string, parsed parsedArgs, io Io) int {
	if len(folders) == 0 {
		return misused("copies takes the folders of the repositories, or one that holds them", io)
	}
	var roots []string
	for _, folder := range folders {
		found := copies.Folders(resolvePath(folder))
		if len(found) == 0 {
			io.Err("no git repository at " + folder + "\n")
			return 2
		}
		roots = append(roots, found...)
	}
	slices.Sort(roots)
	roots = slices.Compact(roots)
	repositories, err := openAll(roots)
	var wrong *config.ConfigError
	switch {
	case errors.As(err, &wrong):
		io.Err("config error: " + err.Error() + "\n")
		return 2
	case err != nil:
		panic(err)
	case len(repositories) < 2:
		io.Err("one repository has no copies in another: name two or more\n")
		return 2
	}
	groups := copies.Find(repositories)
	if parsed.flags["json"] {
		out, err := jsjson.Marshal(groups)
		if err != nil {
			panic(err)
		}
		io.Out(string(out) + "\n")
		return 0
	}
	io.Out(describeGroups(groups, len(repositories), parsed.flags["all"]))
	return 0
}

func openAll(roots []string) ([]copies.Repository, error) {
	repositories := make([]copies.Repository, len(roots))
	failures := make([]error, len(roots))
	var wait sync.WaitGroup
	for i, root := range roots {
		wait.Go(func() {
			if repositories[i], failures[i] = copies.Open(root); failures[i] != nil {
				failures[i] = fmt.Errorf("%s: %w", filepath.Base(root), failures[i])
			}
		})
	}
	wait.Wait()
	return repositories, errors.Join(failures...)
}

func describeGroups(groups []copies.Group, repositories int, all bool) string {
	var b strings.Builder
	files, saved, hidden := 0, 0, 0
	for i, group := range groups {
		files += len(group.Families)
		saved += group.Saved
		if i >= shownGroups && !all {
			hidden++
			continue
		}
		fmt.Fprintf(&b, "%s: %s in %s, %s to save\n", group.Folder, counted(len(group.Families), "file"),
			counted(len(group.Repositories), "repository"), counted(group.Saved, "line"))
		rest := 0
		for at, family := range group.Families {
			if at >= shownFiles && !all {
				rest += family.Saved
				continue
			}
			fmt.Fprintf(&b, "  %6d  %s: %s\n", family.Saved, family.Name, strings.Join(placesOf(family, all), ", "))
		}
		if rest > 0 {
			fmt.Fprintf(&b, "  %6d  in %d more\n", rest, len(group.Families)-shownFiles)
		}
		b.WriteString("\n")
	}
	if hidden > 0 {
		fmt.Fprintf(&b, "… and %s more: --all lists them, with every place\n\n", counted(hidden, "folder"))
	}
	fmt.Fprintf(&b, "shallowlint: %s in %d repositories, %s to save\n", counted(files, "copied file"), repositories, counted(saved, "line"))
	return b.String()
}

// placesOf are the repositories a family stands in, or its places there.
func placesOf(family copies.Family, all bool) []string {
	var places []string
	for _, copied := range family.Copies {
		where := copied.Repository
		if all {
			where += "/" + copied.File
			if copied.Line > 0 {
				where += fmt.Sprintf(":%d", copied.Line)
			}
		}
		if !slices.Contains(places, where) {
			places = append(places, where)
		}
	}
	return places
}

func counted(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	if stem, ok := strings.CutSuffix(noun, "y"); ok {
		return fmt.Sprintf("%d %sies", count, stem)
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
