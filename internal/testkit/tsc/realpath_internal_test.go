package tsc

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// realPath is what the whole path's links lead to, wherever it is started from: the sharing of a compile compares its
// answers, so another one would let two programs meet.
func TestRealPath(t *testing.T) {
	here, err := syscall.Getwd() // a real path: following it here would make the module's root an input of this package
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{here, filepath.Join(here, "share.go")} {
		if got := realPath(path); got != path {
			t.Errorf("realPath(%q) = %q", path, got)
		}
	}
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	for _, d := range []string{in("a/b"), in("far/deep")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{in("a/x.ts"), in("far/x.ts")} {
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"a/abs": in("far/deep"), "a/rel": "../far", "a/gone": "nowhere", "a/loop": "loop"} {
		if err := os.Symlink(to, in(link)); err != nil {
			t.Skip(err)
		}
	}
	for _, path := range []string{
		"share.go", "/", "",
		dir, in("a/x.ts"), in("a/rel/x.ts"), in("a/abs"), in("a/abs") + "/../x.ts", in("a/rel") + "/./x.ts",
		in("a/gone"), in("a/loop"), in("a/absent.ts"),
	} {
		want, err := filepath.EvalSymlinks(path)
		if err != nil {
			want = path
		}
		if got := realPath(path); got != want {
			t.Errorf("realPath(%q) = %q, want %q", path, got, want)
		}
	}
}
