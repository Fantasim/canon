package tsc

import (
	"os"
	"path/filepath"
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
