package cgen_test

import (
	"fmt"
	"os/exec"
	"slices"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// ownerUsers are the packages naming types, an id and constants of single, a data emit's package with coded tables: a data emit's, a baked one's, a types one's.
var ownerUsers = []string{"users", "usersbaked", "userstypes"}

// CODEGEN.md §8a.5 CS-15, CS-16 (the review of FIX-C-EMPTY, finding 1): a package of any C mode names an enum, an id, a record, a variant and constants of a package whose emit c is in data mode and has a coded table: canon build writes it, its source compiles without a warning on every hosted row, its constants are the owner's, and a baked one's row reads back.
func TestCDataOwner(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for _, name := range ownerUsers {
		for _, row := range cc.Rows(t) {
			if !row.Hosted {
				continue
			}
			t.Run(row.Name+" "+name, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				writeInto(t, dir, b.c)
				reads := ""
				if name == "usersbaked" {
					reads = "-DREADS"
				}
				writeInto(t, dir, map[string][]byte{"main.c": []byte(driver(t, "data_owner.c", name))})
				objs := []string{
					cc.Object(t, dir, row, "main.c", slices.DeleteFunc([]string{"-O1", reads}, func(s string) bool { return s == "" })...),
					cc.Object(t, dir, row, name+"/"+name+".gen.c", "-O1"), cc.Object(t, dir, row, "single/single.gen.c", "-O1"),
					cc.Object(t, dir, row, "single/"+binRuntime+"c", "-O1"),
				}
				if out, err := exec.Command(row.Compiler, append(objs, "-o", dir+"/prog")...).CombinedOutput(); err != nil {
					t.Fatalf("link: %v\n%s", err, out)
				}
				if out, err := runProgram(dir + "/prog"); err != nil || out != "right\n" {
					t.Errorf("%v\n%s", err, out)
				}
			})
		}
	}
}

// CODEGEN.md §8a.1 (the review of FIX-C-EMPTY, finding 1): every map a generation writes is made where it is made, so that no gen, an import's among them, holds a nil one.
func TestNewGenMaps(t *testing.T) {
	t.Parallel()
	p := dataProject(t).pkg(t, dataNames[0])
	if nils := cgen.NilMaps(p, cEmit(p)); len(nils) > 0 {
		t.Errorf("newGen leaves %v nil", nils)
	}
}

// recurring are packages of a recursive record in each C mode, and packages of each mode whose rows hold the three.
func recurring() map[string][]byte {
	files := map[string][]byte{"project.canon": []byte(fmt.Sprintf(oneProject, "recurring"))}
	modes := []string{"baked", "types", "data"}
	imports, fields, row := "", "", ""
	for _, m := range modes {
		name := "of" + m
		files[name+"/"+name+".canon"] = fmt.Appendf(nil, "/// D.\npackage %[1]s\n\n/// A root.\nrecord R%[2]s {\n  /// Its number.\n  n: Int\n  /// The one below.\n  down: R%[2]s?\n}\n\nemit c { out: \"@out/c/%[1]s\", mode: %[2]s }\n", name, m)
		imports += "import " + name + "\n"
		fields += fmt.Sprintf("  /// One.\n  %[1]s: %[2]s.R%[1]s\n  /// Some.\n  some%[1]s: [%[2]s.R%[1]s]\n", m, name)
		row += fmt.Sprintf("    %[1]s: { n: 1, down: { n: 2, down: { n: 3 } } }\n    some%[1]s: [{ n: 4 }]\n", m)
	}
	for _, m := range modes {
		name, emits := "in"+m, ""
		if m == "data" {
			emits = "emit bin { out: \"@out/bin/" + name + "\" }\n"
		}
		files[name+"/"+name+".canon"] = fmt.Appendf(nil, "/// D.\npackage %[1]s\n\n%[2]s\n/// A holder.\nrecord Holder {\n%[3]s}\n\n/// Holders.\nlet holders: table Holder = {\n  h {\n%[4]s  }\n}\n\nemit c { out: \"@out/c/%[1]s\", mode: %[5]s }\n%[6]s", name, imports, fields, row, m, emits)
	}
	return files
}

// CODEGEN.md §8a.5 CS-16, CS-17, §8a.2 CL-02: a row of a package of any C mode holds by value a recursive record of a package of any C mode: canon build writes it, the cut below laid out as its owner's view declares it, its source compiles without a warning, and a baked row reads back through ReadRec.
func TestForeignRecursive(t *testing.T) {
	t.Parallel()
	src, dir := t.TempDir(), t.TempDir()
	writeInto(t, src, recurring())
	writeInto(t, dir, built(t, src).c)
	writeInto(t, dir, map[string][]byte{"main.c": []byte(driver(t, "foreign_recursive.c"))})
	for _, row := range cc.Rows(t) {
		if !row.Hosted || row.Optional {
			continue
		}
		cc.Object(t, dir, row, "intypes/intypes.gen.c", "-O1")
		cc.Object(t, dir, row, "indata/indata.gen.c", "-O1")
		objs := []string{cc.Object(t, dir, row, "main.c", "-O1"), cc.Object(t, dir, row, "inbaked/inbaked.gen.c", "-O1")}
		for _, m := range []string{"baked", "types", "data"} {
			objs = append(objs, cc.Object(t, dir, row, "of"+m+"/of"+m+".gen.c", "-O1"))
		}
		if out, err := exec.Command(row.Compiler, append(objs, "-o", dir+"/prog")...).CombinedOutput(); err != nil {
			t.Fatalf("link: %v\n%s", err, out)
		}
		if out, err := runProgram(dir + "/prog"); err != nil || out != "right\n" {
			t.Errorf("%s: %v\n%s", row.Name, err, out)
		}
	}
}
