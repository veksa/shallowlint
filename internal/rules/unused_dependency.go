package rules

import "fmt"

// unusedDependency reports the repository's own packages that a package.json names and nothing in its folder uses: lines
// that came along with a copied package.json, or stayed when the code moved. One finding per package.json.
func unusedDependency(c *context) []Finding {
	ignored := map[string]bool{}
	for _, name := range c.config.Rules.UnusedDependency.Ignore {
		ignored[name] = true
	}
	// What a file that does not parse imports is not known, so nothing its package installs is called unused.
	share, unread := newSharing(c.model.PackageRoots), map[string]bool{}
	for _, file := range c.model.Unparsed {
		unread[share.rootOf(file.File)] = true
	}
	var findings []Finding
	for _, root := range c.model.PackageRoots {
		if unread[root.Dir] {
			continue
		}
		var names []string
		var notes []Note
		first := 0
		for _, idle := range root.Idle {
			if ignored[idle.Name] {
				continue
			}
			if first == 0 {
				first = idle.Line
			}
			names = append(names, idle.Name)
			if len(names) <= maxPlaces {
				notes = append(notes, note(fmt.Sprintf("line %d: %s", idle.Line, idle.Name)))
			}
		}
		if len(names) == 0 {
			continue
		}
		manifest := manifestOf(root.Dir)
		message := fmt.Sprintf("%s names %d packages of the repository that nothing in its folder uses", manifest, len(names))
		if len(names) == 1 {
			message, notes = fmt.Sprintf("%s names %s, and nothing in its folder uses it", manifest, names[0]), nil
		}
		if len(names) > maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… %d more", len(names)-maxPlaces)))
		}
		what := "them"
		if len(names) == 1 {
			what = "it"
		}
		notes = append(notes, help("take "+what+" out, so that the list says what the code needs; one that is needed in a way no file shows goes in rules.unused-dependency.ignore"))
		findings = append(findings, Finding{
			Rule:     UnusedDependency,
			Key:      "unused-dependency:" + Show(root.Dir),
			Severity: "warning",
			Message:  message,
			File:     manifest,
			Line:     first,
			Column:   1,
			Notes:    notes,
			Metric:   len(names),
		})
	}
	return findings
}

// manifestOf is the package.json of a folder.
func manifestOf(dir string) string {
	if dir == "" {
		return "package.json"
	}
	return dir + "/package.json"
}
