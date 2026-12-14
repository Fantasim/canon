package fnsize

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
)

// Reader is a foreign reader of generated code: its target, its name and the lines of its body.
type Reader struct {
	Target, Fn string
	Lines      int
}

// Row is the line the release logs for r.
func (r Reader) Row() string { return fmt.Sprintf(triggerRowFormat, r.Target, r.Lines, r.Fn) }

// readerKind is what a generated file of one extension holds: its measurer, its target and the
// patterns of its foreign readers' names.
type readerKind struct {
	measure  func(string) ([]Func, error)
	target   string
	patterns []*regexp.Regexp
}

// readerKinds are the generated file kinds, keyed by extension.
func readerKinds() map[string]readerKind {
	goKind := readerKind{Go, check.TargetGo, compileAll(patternGoDecode, patternGoBin)}
	cppKind := readerKind{Cpp, check.TargetCpp, compileAll(patternCppRead)}
	return map[string]readerKind{extGo: goKind, extCppSource: cppKind}
}

func compileAll(patterns ...string) []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, p := range patterns {
		out = append(out, regexp.MustCompile(p))
	}
	return out
}

// ForeignReaders finds the foreign readers of every generated Go and C++ source file under root, in path order.
func ForeignReaders(root string) ([]Reader, error) {
	var found []Reader
	kinds := readerKinds()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(d.Name(), genInfix) {
			return err
		}
		kind, ok := kinds[filepath.Ext(path)]
		if !ok {
			return nil
		}
		rs, err := kind.readers(path)
		found = append(found, rs...)
		return err
	})
	if err != nil {
		return found, fmt.Errorf("measure %s: %w", root, err)
	}
	return found, nil
}

// readers measures one generated file and keeps the functions whose names are foreign readers.
func (k readerKind) readers(path string) ([]Reader, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	funcs, err := k.measure(string(src))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var found []Reader
	for _, f := range funcs {
		if k.matches(f.Name) {
			found = append(found, Reader{k.target, f.Name, f.Body})
		}
	}
	return found, nil
}

func (k readerKind) matches(name string) bool {
	for _, p := range k.patterns {
		if p.MatchString(name) {
			return true
		}
	}
	return false
}

// Largest is the largest foreign reader of each target, Go then C++; the first of equals wins.
func Largest(found []Reader) []Reader {
	var rows []Reader
	for _, target := range []string{check.TargetGo, check.TargetCpp} {
		var best *Reader
		for i := range found {
			if found[i].Target == target && (best == nil || found[i].Lines > best.Lines) {
				best = &found[i]
			}
		}
		if best != nil {
			rows = append(rows, *best)
		}
	}
	return rows
}
