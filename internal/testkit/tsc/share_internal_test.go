package tsc

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// shareCase is one test's program: its files and links by name, the first ones given to the compiler, and where each error of it is.
type shareCase struct {
	name  string
	given []string
	files map[string]string
	links map[string]string
	want  []string
}

// shareCases are a clean program, one wrong in a file it imports, two scripts of the same names, one that adds a global, one
// that reads it and must not find it, and one with two errors told on several lines.
var shareCases = []shareCase{
	{name: "clean", given: []string{"p/a.ts", "p/b.ts"}, files: map[string]string{"p/a.ts": "export const a: number = 1;\n", "p/b.ts": "import { a } from \"./a.js\";\nexport const b = a + 1;\n"}},
	{name: "imported file is wrong", given: []string{"p/b.ts"}, want: []string{"a.ts(1,14): error TS2322"},
		files: map[string]string{"p/a.ts": "export const a: number = \"x\";\n", "p/b.ts": "import { a } from \"./a.js\";\nexport const b = a;\n"}},
	{name: "a script", given: []string{"p/a.ts"}, files: map[string]string{"p/a.ts": "const shared: number = 1;\nconsole.log(shared);\n"}},
	{name: "a script of the same names", given: []string{"p/a.ts"}, files: map[string]string{"p/a.ts": "const shared: string = \"\";\nconsole.log(shared);\n"}},
	{name: "a global", given: []string{"p/a.ts"}, files: map[string]string{"p/a.ts": "export {};\ndeclare global {\n  var canonOnly: number;\n}\n"}},
	{name: "a global nobody declares", given: []string{"p/a.ts"}, want: []string{"a.ts(1,26): error TS2304"}, files: map[string]string{"p/a.ts": "export const a: number = canonOnly;\n"}},
	{name: "a syntax error", given: []string{"p/a.ts"}, want: []string{"a.ts(1,25): error TS1109"}, files: map[string]string{"p/a.ts": "export const a: number =;\n"}},
	{name: "a global behind an import", given: []string{"p/b.ts"}, files: map[string]string{"p/a.ts": "export {};\ndeclare global {\n  var canonDeep: number;\n}\n", "p/b.ts": "import \"./a.js\";\nexport const b = 1;\n"}},
	{name: "that global, not imported", given: []string{"p/a.ts"}, want: []string{"a.ts(1,26): error TS2304"}, files: map[string]string{"p/a.ts": "export const a: number = canonDeep;\n"}},
	{name: "two errors", given: []string{"p/a.ts"}, want: []string{"a.ts(1,47): error TS2322", "a.ts(2,14): error TS2322"},
		files: map[string]string{"p/a.ts": "export const a: { b: { c: number } } = { b: { c: \"x\" } };\nexport const f: (n: number) => { c: number } = (n: number): { c: string } => ({ c: String(n) });\n"}},
}

// emitCases are two clean programs, and one that a compile alone refuses for a source outside its --rootDir.
var emitCases = []shareCase{
	shareCases[0],
	{name: "clean too", given: []string{"p/a.ts"}, files: map[string]string{"p/a.ts": "export const a: number = 2;\n"}},
	{name: "out of its root", given: []string{"p/a.ts"}, want: []string{"a.ts(1,19): error TS6059"},
		files: map[string]string{"p/a.ts": "import { o } from \"../o.js\";\nexport const a = o;\n", "o.ts": "export const o = 1;\n"}},
}

// jobOf writes c under a new directory, by its real path as resolve gives one, and is its job, rooted at p; emit gives it an
// output directory.
func jobOf(t *testing.T, c shareCase, emit bool) *job {
	t.Helper()
	dir := realPath(t.TempDir())
	j := &job{root: filepath.Join(dir, "p")}
	if emit {
		j.out = filepath.Join(dir, "js")
	}
	for name, text := range c.files { //canon:unordered each file alone
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, to := range c.links { //canon:unordered each link alone
		if err := os.Symlink(to, filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	for _, g := range c.given {
		j.files = append(j.files, filepath.Join(dir, filepath.FromSlash(g)))
	}
	return j
}

// errorAt is the file, the position and the code of an error line.
var errorAt = regexp.MustCompile(`\w+\.ts\(\d+,\d+\): error TS\d+`)

// verdicts reports each case of cases whose job did not get exactly its own errors.
func verdicts(t *testing.T, name string, cases []shareCase, jobs []*job) {
	t.Helper()
	for i, c := range cases {
		if got := errorAt.FindAllString(jobs[i].printed, -1); !slices.Equal(got, c.want) || (jobs[i].err != nil) != (len(c.want) > 0) {
			t.Errorf("%s, %s: %v, errors %v, want %v\n%s", name, c.name, jobs[i].err, got, c.want, jobs[i].printed)
		}
	}
}

// CODEGEN.md §9: a program checked beside others gets the errors it gets alone, and no other: none hides behind a neighbour's, syntax errors included.
func TestCheckShared(t *testing.T) {
	t.Parallel()
	tc := Find(t)
	for _, c := range tc.Compilers {
		var jobs []*job
		for _, sc := range shareCases {
			jobs = append(jobs, jobOf(t, sc, false))
		}
		command{tc: tc, script: c.Script, flags: []string{flagNoEmit}}.compile(jobs)
		verdicts(t, c.Name, shareCases, jobs)
	}
}

// CODEGEN.md §9: programs compiled together write what each writes alone, and --rootDir still refuses the one with a source outside its root.
func TestEmitShared(t *testing.T) {
	t.Parallel()
	tc := Find(t)
	c := tc.Compilers[len(tc.Compilers)-1]
	for _, cases := range [][]shareCase{emitCases[:2], emitCases} {
		var jobs []*job
		for _, sc := range cases {
			jobs = append(jobs, jobOf(t, sc, true))
		}
		command{tc: tc, script: c.Script}.compile(jobs)
		verdicts(t, c.Name, cases, jobs)
		for i, want := range []string{"export const a = 1;\n", "export const a = 2;\n"} {
			if got, err := os.ReadFile(filepath.Join(jobs[i].out, "a.js")); err != nil || string(got) != want {
				t.Errorf("%s, %d programs: a.js holds %q, want %q: %v", cases[i].name, len(cases), got, want, err)
			}
		}
	}
}

// One run of two programs, one wrong, judges that one: the other passes only in a run without an error.
func TestTogether(t *testing.T) {
	t.Parallel()
	tc := Find(t)
	cmd := command{tc: tc, script: tc.Compilers[len(tc.Compilers)-1].Script, flags: []string{flagNoEmit}}
	jobs := []*job{jobOf(t, shareCases[0], false), jobOf(t, shareCases[1], false)}
	if !cmd.together(jobs) || jobs[0].done || !jobs[1].done || jobs[1].err == nil {
		t.Errorf("judged %v and %v, with %v, want the wrong program alone, with its error", jobs[0].done, jobs[1].done, jobs[1].err)
	}
}

// A line that names no job's file, or comes before any, settles nothing: every job is then compiled alone.
func TestSplit(t *testing.T) {
	jobs := []*job{{root: "/t/a"}, {root: "/t/ab"}}
	for _, tt := range []struct {
		name, printed string
		want          []string
		ok            bool
	}{
		{"nothing", "", []string{"", ""}, true},
		{"each its own", "t/a/x.ts(1,1): error\n  more\nt/ab/x.ts(1,1): error\n", []string{"t/a/x.ts(1,1): error\n  more\n", "t/ab/x.ts(1,1): error\n"}, true},
		{"no file", "error TS18003: No inputs\n", nil, false},
		{"another's file", "t/c/x.ts(1,1): error\n", nil, false},
		{"a detail first", "  more\n", nil, false},
	} {
		got, ok := split(tt.printed, jobs, "/")
		if ok != tt.ok || ok && !slices.Equal(got, tt.want) {
			t.Errorf("%s: %q, %v, want %q, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}
