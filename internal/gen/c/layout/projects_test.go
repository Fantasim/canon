package clayout_test

import (
	"flag"
	"strings"
	"testing"
)

// projectDirs are generated projects TestLayoutReadBackProjects reads, comma separated: progen's TestCDump gives them.
var projectDirs = flag.String("clayout.projects", "", "projects whose values the layout read-back reads, comma separated")

// CODEGEN.md §8a.11 CT-12 (owed 11): every value of each given project reads back; with none given it reads nothing.
func TestLayoutReadBackProjects(t *testing.T) {
	values := 0
	for _, dir := range strings.FieldsFunc(*projectDirs, func(r rune) bool { return r == ',' }) {
		for _, p := range fixtureIR(t, dir) {
			n, err := readBack(t, p)
			if err != nil {
				t.Errorf("%s: %s: %v", dir, p.Name, err)
			}
			values += n
		}
	}
	if *projectDirs != "" && values == 0 {
		t.Fatal("the projects gave no value to lay out")
	}
	t.Logf("%d values read back from the given projects", values)
}
