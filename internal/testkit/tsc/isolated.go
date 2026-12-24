package tsc

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	moduleText = regexp.MustCompile(modulePattern)
	globalText = regexp.MustCompile(globalPattern)
	importText = regexp.MustCompile(importPattern)
)

// closed reports whether j's program is its own files alone, whatever is compiled beside it: isolated modules that name
// no file outside its root, in a tree with nothing that sends a name elsewhere.
func (j *job) closed() bool {
	return filepath.IsAbs(j.root) && allIsolated(j.files) && importsStay(j.files, []string{j.root}) && closedTree(j.root)
}

// closedTree reports whether no name of a file under root leads out of it: root holds no node_modules, no link and no
// package.json that tells where a directory's types are. One it cannot read, or a large one, is not told closed.
func closedTree(root string) bool {
	held, leads := 0, false
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		held++
		leads = held > maxTreeEntries || d.Name() == modulesDir || d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 ||
			d.Name() == packageFile && leadsElsewhere(path)
		if leads {
			return fs.SkipAll
		}
		return nil
	})
	return err == nil && !leads
}

// leadsElsewhere reports whether the package.json at path may name the file an import of its directory means.
func leadsElsewhere(path string) bool {
	text, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(text, &fields); err != nil {
		return true
	}
	return slices.ContainsFunc(placeFields, func(name string) bool { return fields[name] != nil })
}

// allIsolated reports whether each of files is a module that declares nothing outside itself: no other job's program
// can then see it, or change what it means. A text it cannot tell is not isolated.
func allIsolated(files []string) bool {
	return len(files) > 0 && !slices.ContainsFunc(files, func(f string) bool {
		text, err := os.ReadFile(f)
		return err != nil || !moduleText.Match(text) || globalText.Match(text)
	})
}

// allUnder reports whether each of files lies under one of roots.
func allUnder(files, roots []string) bool {
	return !slices.ContainsFunc(files, func(f string) bool { return rootOf(f, roots) == "" })
}

// rootOf is the one of roots file lies under, "" for none.
func rootOf(file string, roots []string) string {
	if i := slices.IndexFunc(roots, func(root string) bool { return under(file, root) }); i >= 0 {
		return roots[i]
	}
	return ""
}

// importsStay reports whether each of files names only node's own modules and files under its own root, one of roots.
func importsStay(files, roots []string) bool {
	return !slices.ContainsFunc(files, func(f string) bool {
		text, err := os.ReadFile(f)
		return err != nil || slices.ContainsFunc(importText.FindAllSubmatch(text, -1), func(m [][]byte) bool {
			parts := m[1:]
			open, name, end := string(parts[0]), string(parts[1]), string(parts[len(parts)-1])
			return open != end || !strings.HasPrefix(name, nodePrefix) && !stays(f, name, rootOf(f, roots))
		})
	})
}

// stays reports whether the file that file imports by name, a relative one, lies under root.
func stays(file, name, root string) bool {
	return strings.HasPrefix(name, dot) && under(filepath.Join(filepath.Dir(file), filepath.FromSlash(name)), root)
}
