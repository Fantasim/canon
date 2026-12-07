package binwire_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/types"
)

// The files of a findings case besides its project: the value decoded, the file's hex, the held set (optional), the
// expected findings.
const (
	findingsFile = "findings.txt"
	valueFile    = "value"
	hexFile      = "file.hex"
	heldFile     = "held"
)

// BINARY.md §6 (BIN-24; ADR-0028 adjudication C20): each case builds its project, decodes the hex file against the named value, with its held set when it has one, and renders the refusal as the E8154 finding of its variant, labelled `<value>.cbin`.
func TestFindings(t *testing.T) {
	golden.Run(t, "testdata/findings/*.txtar", func(t *testing.T, gc golden.Case) []byte {
		t.Helper()
		dir := t.TempDir()
		var name string
		var file []byte
		var held binwire.Held
		for _, f := range gc.Archive.Files {
			switch f.Name {
			case findingsFile:
			case heldFile:
				held = heldOf(string(f.Data))
			case valueFile:
				name = strings.TrimSpace(string(f.Data))
			case hexFile:
				var err error
				if file, err = hex.DecodeString(strings.Join(strings.Fields(string(f.Data)), "")); err != nil {
					t.Fatal(err)
				}
			default:
				writeCaseFile(t, dir, f.Name, f.Data)
			}
		}
		pkg, val, _ := strings.Cut(name, ".")
		p, v := valueIn(t, analyze(t, dir, nil), pkg, val)
		_, err := binwire.Decode(file, v, carriedFns(p, v), held)
		var r *binwire.RefusalError
		if !errors.As(err, &r) {
			t.Fatalf("%s: %v, want a refusal", name, err)
		}
		b, err := diag.E8154.AtVariant(r.Variant, append([]any{v.Name + types.BinaryDataExt}, r.Args...)...)
		if err != nil {
			t.Fatal(err)
		}
		files := &source.FileSet{}
		bag := diag.NewBag(files, p.Name)
		b.Report(bag)
		var buf bytes.Buffer
		if err := diag.Render(&buf, files, bag.Findings(), diag.RenderOptions{Summary: bag.Summary(), Golden: true}); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}, golden.Expected(findingsFile))
}

// heldOf is a case's held set: one table per line, `<package>.<let>` then the keys it holds, separated by spaces.
func heldOf(text string) binwire.Held {
	held := binwire.Held{}
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		keys := map[string]bool{}
		for _, k := range fields[1:] {
			keys[k] = true
		}
		held[fields[0]] = keys
	}
	return held
}

// writeCaseFile writes a case's file under dir.
func writeCaseFile(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
