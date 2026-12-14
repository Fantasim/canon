package fnsize_test

import (
	"context"
	"os"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/testkit/fnsize"
)

// logRows logs the trigger row of each target and reports whether any is past the trigger.
func logRows(t *testing.T, found []fnsize.Reader) (fired bool) {
	t.Helper()
	for _, r := range fnsize.Largest(found) {
		t.Log(r.Row())
		fired = fired || r.Lines > fnsize.ForeignReaderTrigger
	}
	return fired
}

// ADR-0028 §11.8: the release's pin measures the tree CANON_FNSIZE_TREE names and fails past 750 lines.
func TestForeignReaderTrigger(t *testing.T) {
	root := os.Getenv(fnsize.TriggerTreeEnv)
	if root == "" {
		t.Skip(fnsize.TriggerTreeEnv + " names no tree")
	}
	found, err := fnsize.ForeignReaders(root)
	if err != nil {
		t.Fatal(err)
	}
	if logRows(t, found) {
		t.Errorf("a foreign reader is past %d lines", fnsize.ForeignReaderTrigger)
	}
}

// ADR-0028 §11.8: a 200-member class read across packages by a Go types emit and by a Go data emit with emit bin fires on both Go patterns, and its C++ types emit's Read_<Pkg>_<T> is found at any size (decision 3).
func TestForeignReaderTriggerFires(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(fnsize.TriggerProject)); err != nil {
		t.Fatal(err)
	}
	p, err := canon.Open(dir, canon.Options{Cache: "off"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	if _, err := p.Build(context.Background(), canon.BuildOptions{}); err != nil {
		t.Fatal(err)
	}
	found, err := fnsize.ForeignReaders(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{fnsize.WideDecodeReader, fnsize.WideBinReader} {
		if !pastTrigger(found, want) {
			t.Errorf("%s not found past %d lines in %v", want, fnsize.ForeignReaderTrigger, found)
		}
	}
	if !logRows(t, found) {
		t.Error("the trigger does not fire")
	}
	if !hasReader(found, fnsize.WideCppReader) {
		t.Errorf("%s not found in %v", fnsize.WideCppReader, found)
	}
}

// hasReader reports whether found holds the reader fn.
func hasReader(found []fnsize.Reader, fn string) bool {
	for _, r := range found {
		if r.Fn == fn {
			return true
		}
	}
	return false
}

func pastTrigger(found []fnsize.Reader, fn string) bool {
	for _, r := range found {
		if r.Fn == fn && r.Lines > fnsize.ForeignReaderTrigger {
			return true
		}
	}
	return false
}
