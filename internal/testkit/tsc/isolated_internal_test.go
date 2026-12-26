package tsc

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// leak is a right program that reaches past its own files, and a program beside it that is wrong alone and right in one
// program with the first; victim's want is empty for two right programs that fail together.
type leak struct{ neighbour, victim shareCase }

// one is a program of the file p/a.ts alone.
func one(name, text string, want ...string) shareCase {
	return shareCase{name: name, given: []string{"p/a.ts"}, files: map[string]string{"p/a.ts": text}, want: want}
}

// leaks are the ways a program reaches another's that a glance at its lines misses.
var leaks = []leak{
	{one("a script with an import call", "var canonA = 1;\nimport(\"node:fs\");\n"),
		one("its variable", "export const a: number = canonA;\n", "a.ts(1,26): error TS2304")},
	{one("a script with an export in a comment", "/*\nexport const x = 1;\n*/\nvar canonB = 1;\n"),
		one("its variable", "export const a: number = canonB;\n", "a.ts(1,26): error TS2304")},
	{one("a script with an import in a template", "var canonC = `\nimport x from \"x\";\n`;\n"),
		one("its variable", "export const a: string = canonC;\n", "a.ts(1,26): error TS2304")},
	{one("a script that names a namespace's member", "namespace N { export const b = 1; }\nimport canonD = N.b;\n"),
		one("its variable", "export const a: number = canonD;\n", "a.ts(1,26): error TS2304")},
	{one("a global among comments", "export {};\ndeclare /* c */ global // c\n{\n  var canonE: number;\n}\n"),
		one("its variable", "export const a: number = canonE;\n", "a.ts(1,26): error TS2304")},
	{one("a global with an escaped letter", "export {};\ndeclare glob\\u{61}l {\n  var canonF: number;\n}\n"),
		one("its variable", "export const a: number = canonF;\n", "a.ts(1,26): error TS2304")},
	{one("another module's member", "import \"node:fs\";\ndeclare /* c */ module \"node:fs\" {\n  const canonG: number;\n}\n"),
		one("that member", "import { canonG } from \"node:fs\";\nexport const a: number = canonG;\n", "a.ts(1,10): error TS2305")},
	{shareCase{name: "a global name of an imported module", given: []string{"p/b.ts"}, files: map[string]string{
		"p/b.ts": "import type { X } from \"./u.js\";\nexport const b: X = 1;\n", "p/u.d.ts": "export type X = number;\nexport as namespace CanonH;\n"}},
		one("that name", "export const a: CanonH.X = 1;\n", "a.ts(1,17): error TS2503")},
	{one("a library after a comment", "/* c */ /// <reference lib=\"esnext\" />\nexport {};\n"), lastOf},
	{one("a library after a byte order mark", "\xef\xbb\xbf/// <reference lib=\"esnext\" />\nexport {};\n"), lastOf},
	{one("a library after a carriage return", "// c\r/// <reference lib=\"esnext\" />\nexport {};\n"), lastOf},
	{one("a script with a constant", "const shared: number = 1;\nconsole.log(shared);\nimport(\"node:fs\");\n"),
		one("a script with the same", "const shared: string = \"\";\nconsole.log(shared);\nimport(\"node:fs\");\n")},
}

// lastOf calls a method no library of ES2020 has.
var lastOf = one("a newer library's method", "export const a = [1].findLast((n: number) => n > 0);\n", "a.ts(1,22): error TS2550")

// CODEGEN.md §9: a program that reaches past its own files is compiled alone, so that a wrong one beside it still fails, and a right one does not.
func TestLeaksCompileAlone(t *testing.T) {
	t.Parallel()
	tc := Find(t)
	for _, c := range tc.Compilers {
		each.Row(t, leaks, func(l leak) string { return c.Name + " " + l.neighbour.name }, func(t *testing.T, _ int, l leak) {
			defer cxx.Hold()()
			jobs := []*job{jobOf(t, l.neighbour, false), jobOf(t, l.victim, false)}
			command{tc: tc, script: c.Script, flags: []string{flagNoEmit}}.compile(jobs)
			verdicts(t, c.Name, []shareCase{l.neighbour, l.victim}, jobs)
		})
	}
}

// beside is a clean program with one file more, name holding text.
func beside(name, file, text string) shareCase {
	c := one(name, "export const a = 1;\n")
	c.files[file] = text
	return c
}

// CODEGEN.md §9: each reason to compile a program alone keeps it out of a shared run without help from the others.
func TestClosed(t *testing.T) {
	linked := one("a link", "export const a = 1;\n")
	linked.links = map[string]string{"p/l": "."}
	type row struct {
		shareCase
		closed bool
	}
	rows := []row{
		{one("a module", "export const a = 1;\n"), true},
		{one("node's own module", "import \"node:fs\";\n"), true},
		{beside("a file of its own", "p/b.ts", "export {};\n"), true},
		{one("a script", "const a = 1;\n"), false},
		{one("a file outside its root", "import \"../o.js\";\n"), false},
		{one("a package by its name", "import \"m\";\n"), false},
		{beside("a node_modules", "p/node_modules/m/index.d.ts", "export {};\n"), false},
		{linked, false},
		{beside("a package.json that names no file", "p/q/package.json", "{\"name\": \"q\", \"version\": \"1.0.0\"}\n"), true},
		{beside("a package.json it cannot read", "p/q/package.json/x.ts", "export {};\n"), false},
		{beside("a package.json that is no JSON", "p/q/package.json", "{\"name\": \n"), false},
	}
	for _, field := range []string{"types", "typings", "typesVersions", "main", "module", "exports", "imports"} {
		rows = append(rows, row{beside("a package.json's "+field, "p/q/package.json", "{\"name\": \"q\", \""+field+"\": \"./x\"}\n"), false})
	}
	for _, r := range rows {
		if got := jobOf(t, r.shareCase, false).closed(); got != r.closed {
			t.Errorf("%s: closed %v, want %v", r.name, got, r.closed)
		}
	}
}

// A tree of maxTreeEntries, its root among them, is searched whole; one entry more, and it is not told closed.
func TestClosedTreeCap(t *testing.T) {
	root := t.TempDir()
	add := func(i int) {
		if err := os.WriteFile(filepath.Join(root, strconv.Itoa(i)), nil, filePerm); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i < maxTreeEntries; i++ {
		add(i)
	}
	if !closedTree(root) {
		t.Errorf("%d entries: not closed", maxTreeEntries)
	}
	if add(maxTreeEntries); closedTree(root) {
		t.Errorf("%d entries: closed", maxTreeEntries+1)
	}
}

// CODEGEN.md §9: a tree with a directory that cannot be read is not told closed: what it holds is not known.
func TestClosedTreeUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every directory")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "sub")
	if err := os.Mkdir(dir, dirPerm); err != nil {
		t.Fatal(err)
	}
	if !closedTree(root) {
		t.Error("an empty directory: not closed")
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, dirPerm) })
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("this file system takes no mode")
	}
	if closedTree(root) {
		t.Error("a directory it cannot read: closed")
	}
}

// CODEGEN.md §9: a shared run reads the toolchain's files and modules under a job's root that name nothing outside it.
func TestOwnFiles(t *testing.T) {
	jobs := []*job{jobOf(t, one("one", "export const a = 1;\n"), false), jobOf(t, one("two", "export const a = 2;\n"), false)}
	tools := t.TempDir()
	cmd := command{tc: Toolchain{Typings: filepath.Join(tools, typingsDir)}}
	write := func(dir, text string) string {
		path := filepath.Join(dir, "f.ts")
		if err := os.WriteFile(path, []byte(text), filePerm); err != nil {
			t.Fatal(err)
		}
		return realPath(path)
	}
	for _, j := range jobs {
		j.resolve()
	}
	for _, tt := range []struct {
		name, dir, text string
		want            bool
	}{
		{"a module", jobs[1].root, "export {};\n", true},
		{"the toolchain's script", tools, "var a = 1;\n", true},
		{"a script", jobs[1].root, "var a = 1;\n", false},
		{"a module under no root", t.TempDir(), "export {};\n", false},
		{"a module that names one outside", jobs[1].root, "import \"../o.js\";\n", false},
		{"a module that names the other job's", jobs[1].root, "import \"" + filepath.ToSlash(jobs[0].files[0]) + "\";\n", false},
	} {
		files := []string{jobs[0].files[0], write(tt.dir, tt.text)}
		if got := cmd.ownFiles(files, jobs); got != tt.want {
			t.Errorf("%s: own %v, want %v", tt.name, got, tt.want)
		}
	}
}

// libraryLeaks are programs that bring one of the compiler's own libraries, in lib, into the program they share.
func libraryLeaks(lib string) []shareCase {
	const text = "export const a = 1;\n"
	newer := filepath.ToSlash(filepath.Join(lib, "lib.es2023.array"))
	linked := one("through a link", "import \"./l/lib.es2023.array\";\n"+text)
	linked.links = map[string]string{"p/l": lib}
	modules := one("from its node_modules", "import \"l/lib.es2023.array\";\n"+text)
	modules.files["p/node_modules/m/index.d.ts"] = "export {};\n"
	modules.links = map[string]string{"p/node_modules/l": lib}
	typed := one("through a package.json", "import \"./q\";\n"+text)
	typed.files["p/q/package.json"] = "{\"types\": \"" + newer + ".d.ts\"}\n"
	return []shareCase{one("by its path", "import \""+newer+"\";\n"+text), linked, modules, typed}
}

// libraryOf is the directory of c's own libraries: its own lib, or that of the package holding its program for this host.
func libraryOf(t *testing.T, c Compiler) string {
	t.Helper()
	modules := filepath.Dir(filepath.Dir(filepath.Dir(c.Script)))
	for _, dir := range []string{c.Name, filepath.Join("@typescript", "*")} {
		if found, err := filepath.Glob(filepath.Join(modules, dir, "lib", "lib.es2023.array.d.ts")); err == nil && len(found) > 0 {
			return filepath.Dir(found[0])
		}
	}
	t.Fatalf("no library of %s under %s", c.Name, modules)
	return ""
}

// CODEGEN.md §9: a program that names a library of the compiler, whatever way, checked or emitted, is compiled alone: beside it, a call no library of ES2020 has still fails.
func TestLibraryLeaksCompileAlone(t *testing.T) {
	t.Parallel()
	tc := Find(t)
	for _, c := range tc.Compilers {
		lib := libraryOf(t, c)
		each.Row(t, libraryLeaks(lib), func(l shareCase) string { return c.Name + " " + l.name }, func(t *testing.T, _ int, l shareCase) {
			defer cxx.Hold()()
			jobs := []*job{jobOf(t, l, false), jobOf(t, lastOf, false)}
			for _, j := range jobs {
				j.resolve()
			}
			command{tc: tc, script: c.Script, flags: []string{flagNoEmit}}.compile(jobs)
			verdicts(t, c.Name, []shareCase{l, lastOf}, jobs)
		})
	}
}

// CODEGEN.md §9: --rootDir refuses a program that imports a file under another's root, compiled beside that one too.
func TestEmitRefusesAnotherRoot(t *testing.T) {
	t.Parallel()
	tc := Find(t)
	for _, c := range tc.Compilers {
		other := jobOf(t, one("the other", "export const o: number = 1;\n"), true)
		into := one("into the other", "", "a.ts(1,19): error TS6059")
		j := jobOf(t, into, true)
		dir, err := filepath.Rel(j.root, other.root)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(j.files[0], []byte("import { o } from \""+filepath.ToSlash(dir)+"/a.js\";\nexport const a = o;\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		command{tc: tc, script: c.Script}.compile([]*job{other, j})
		verdicts(t, c.Name, []shareCase{one("the other", ""), into}, []*job{other, j})
	}
}
