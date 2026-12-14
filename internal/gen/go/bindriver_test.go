package gogen_test

import (
	"testing"
)

// ADR-0028 §9.6 Decision 1, CONFORMANCE §9.2; BINARY.md §6: the generated driver prints for every file of every value (the good file, the directed hostile set, 64 mutants) the text binwire.Verdict gives in strict mode with the reader's held set, byte for byte, dump and offsets included, but for the files of the two refusals TestBinDriverExempt names, every project and package (DECISIONS 688, 689): for each of those the text is the one the differential computes, and the driver gives it. These mutants and this hostile set, read through the driver, are the generated Go reader's fuzz (owed 130): the driver is the one mechanism that reads them.
func TestBinDriverVerdicts(t *testing.T) {
	t.Parallel()
	for _, pr := range bdProjects {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			b := bdBuild(t, pr)
			for _, pkg := range bdPackages(b.d) {
				t.Run(pkg, func(t *testing.T) {
					t.Parallel()
					files := bdFiles(t, b, pkg, bdMutants)
					if len(files) == 0 {
						return // TestBinDriverEmpty reads the package that holds no value
					}
					n := bdDifferential(t, b, pkg).compare(t, files)
					t.Logf("%d files, %d accepted", len(files), n)
					if n == 0 {
						t.Error("no file was accepted")
					}
				})
			}
		})
	}
}
