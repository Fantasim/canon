package golden

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	idsPeerCases    = "testdata/idspeer/messages.txtar"
	idsPeerCasesDir = "cases/"
	idsPeerWantDir  = "want/"
	idsPeerRunDir   = "run/go"
	idsPeerWantExt  = ".txt"
	idsPeerGoMod    = "module example.com/features\n\ngo 1.25\n"
	idsPeerCppMain  = "run/cpp/main.cpp"
	idsPeerTSMain   = "run/ts/run.ts"
	idsPeerTSJS     = "run/ts/run.js"
	idsPeerIDsDir   = "ids"
	idsPeerExpected = "expected/ids"
)

var (
	// idsPeerCppSources are the generated C++ sources the runner links: the ids package and the peer package.
	idsPeerCppSources = []string{"ids/out/cpp/ids/ids.gen.cpp", "ids/peer/out/cpp/peer/peer.gen.cpp", idsPeerCppMain}
	// idsPeerTSFiles are the generated TypeScript the runner imports, and the runner.
	idsPeerTSFiles = []string{"ids/out/ts/ids.ts", "ids/peer/out/ts/peer.ts", idsPeerTSMain}
)

// idsPeerTree copies the goldens of features.ids and features.ids.peer into one temporary tree, in the layout their imports expect, adds the runners and the cases of messages.txtar, and returns it with the archive.
func idsPeerTree(t *testing.T) (string, *txtar.Archive) {
	t.Helper()
	archive, err := txtar.ParseFile(idsPeerCases)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	copyTree(t, filepath.Join(examplesDir, "features", "ids", "peer", filepath.FromSlash(idsPeerExpected)), filepath.Join(dir, idsPeerIDsDir))
	for _, f := range archive.Files {
		if !strings.HasPrefix(f.Name, idsPeerWantDir) {
			writeTestFile(t, filepath.Join(dir, filepath.FromSlash(f.Name)), f.Data)
		}
	}
	return dir, archive
}

// copyTree copies every file under from into to, keeping its relative path.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		writeTestFile(t, filepath.Join(to, rel), b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// idsPeerCaseFiles are the absolute paths of the hand-made messages, in archive order (sorted by the archive's names).
func idsPeerCaseFiles(dir string, archive *txtar.Archive) []string {
	var files []string
	for _, f := range archive.Files {
		if strings.HasPrefix(f.Name, idsPeerCasesDir) {
			files = append(files, filepath.Join(dir, filepath.FromSlash(f.Name)))
		}
	}
	return files
}

// idsPeerWant is the expected output of the runner of one language.
func idsPeerWant(t *testing.T, archive *txtar.Archive, lang string) string {
	t.Helper()
	name := idsPeerWantDir + lang + idsPeerWantExt
	for _, f := range archive.Files {
		if f.Name == name {
			return string(f.Data)
		}
	}
	t.Fatalf("%s: no %s", idsPeerCases, name)
	return ""
}

// ADR-0028 §5 acceptance (EXAMPLE-IDS), CODEGEN.md §5.3, DECISIONS 619: the example's generated Go (types mode, tiers open) keeps an unknown tier key with Known() false and refuses an unknown badge key with `unknown value <key>`.
func TestIDsPeerGoDecodes(t *testing.T) {
	dir, archive := idsPeerTree(t)
	writeTestFile(t, filepath.Join(dir, "go.mod"), []byte(idsPeerGoMod))
	args := append([]string{"run", "./" + idsPeerRunDir}, idsPeerCaseFiles(dir, archive)...)
	if got, want := run(t, dir, "go", args...), idsPeerWant(t, archive, "go"); got != want {
		t.Errorf("go prints\n%s\nwant\n%s", got, want)
	}
}

// ADR-0028 §5 acceptance (EXAMPLE-IDS), CODEGEN.md §5.3, DECISIONS 619: the example's generated C++ (g++ and clang++ at C++17, -Wall -Wextra -Werror) keeps an unknown tier key with IsKnown false and refuses an unknown badge key with `unknown value <key>`.
func TestIDsPeerCppDecodes(t *testing.T) {
	dir, archive := idsPeerTree(t)
	want := idsPeerWant(t, archive, "cpp")
	for _, got := range buildAndRun(t, dir, idsPeerCppSources, idsPeerCaseFiles(dir, archive)...) {
		if got != want {
			t.Errorf("c++ prints\n%s\nwant\n%s", got, want)
		}
	}
}

// ADR-0028 §5 acceptance (EXAMPLE-IDS), CODEGEN.md §5.3, DECISIONS 619: the example's generated TypeScript (both compilers) keeps an unknown tier key with isTierIdKnown false and refuses an unknown badge key with `unknown value <key>`.
func TestIDsPeerTypeScriptDecodes(t *testing.T) {
	tc := tsc.Find(t)
	dir, archive := idsPeerTree(t)
	want := idsPeerWant(t, archive, "ts")
	for _, c := range tc.Compilers {
		out := t.TempDir()
		args := append([]string{c.Script, "--outDir", out, "--rootDir", dir},
			tsc.Args(tc.Typings, joinAll(dir, idsPeerTSFiles)...)...)
		run(t, dir, tc.Node, args...)
		writeTestFile(t, filepath.Join(out, tsModuleType), []byte(tsModuleText))
		args = append([]string{idsPeerTSJS}, idsPeerCaseFiles(dir, archive)...)
		if got := run(t, out, nodeCommand, args...); got != want {
			t.Errorf("%s: typescript prints\n%s\nwant\n%s", c.Name, got, want)
		}
	}
}

// joinAll is every name under dir.
func joinAll(dir string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = filepath.Join(dir, filepath.FromSlash(n))
	}
	return out
}
