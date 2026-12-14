package cppgen_test

import "testing"

// uhDir holds the fixtures of records holding a table's rows that no selected value holds.
const uhDir = "testdata/bindriver/unheld/"

// uhProjects are those fixtures: ADR-0028 §10.4's one-package bench layout, the record in another package whose data emit reads bench, the rows held by a map and a case, and the record selected after all.
var uhProjects = []bdProject{
	{name: "unheld-one", src: uhDir + "one", pkg: "bench", values: []string{"items"}},
	{name: "unheld-foreign", src: uhDir + "foreign", pkg: "bench", values: []string{"items"}},
	{name: "unheld-map", src: uhDir + "map", pkg: "mapf", values: []string{"items"}},
	{name: "unheld-selected", src: uhDir + "selected", pkg: "sel", values: []string{"items", "file"}},
}

// CODEGEN.md §5.8, §5.9 R3-R4 and §7.6 with ADR-0028 §6 (a class no value holds has no Resolve), §7.2 (a Read<T> per class the package reads); BINARY.md §6: every C++ file of each fixture's data emits compiles with g++ and clang++ at C++17 with -Werror, though a record no value holds carries the rows of a table whose refs resolve, and the driver gives binwire.Verdict's verdict on every value's good, hostile and mutated files.
func TestBinDriverUnheld(t *testing.T) {
	t.Parallel()
	for _, pr := range uhProjects {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			b := bdProjectOf(t, pr)
			bins, dir := bdBinaries(t, pr, nil)
			files := bdFiles(t, b, pr.pkg, pr.values, bdMutants)
			if accepted, _ := bdCompare(t, bdRun(t, bins, dir, files), files); accepted < len(pr.values) {
				t.Errorf("%d files accepted: a good file was refused", accepted)
			}
		})
	}
}
