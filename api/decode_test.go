package canon_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
)

const (
	decodeRoot    = "/p"
	decodeLabel   = "out/use.cbin"
	decodeAbs     = "/p/out/use.cbin"
	decodeBigAbs  = "/p/out/big.cbin"
	decodeBigSize = 1<<30 + 8
	decodeProject = "project acme {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n}\n"
	decodeSource  = "/// A.\npackage a\n\n/// A spec.\nrecord Spec {\n  /// A weight.\n  w: Int\n}\n\n/// The specs.\nlet specs: table Spec = { x { w: 1 } }\n\n" +
		"/// A use.\nrecord Use {\n  /// The ref.\n  spec: ref specs\n}\n\n/// The use.\nlet use: Use = { spec: x }\n\n" +
		"emit json { out: \"@out/use.json\", values: [use] }\nemit bin { out: \"@out/\", values: [use] }\n"
	decodeOther = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: \"@out/\" }\n"
)

// decodeFS is a memFS where decodeBigAbs is stat'ed as past 2^30 bytes and a read of it is counted.
type decodeFS struct {
	*memFS
	mu    sync.Mutex
	reads []string
}

type bigInfo struct{ fs.FileInfo }

func (bigInfo) Size() int64 { return decodeBigSize }

func (d *decodeFS) Stat(name string) (fs.FileInfo, error) {
	info, err := d.memFS.Stat(name)
	if err != nil || dropVolume(name) != decodeBigAbs {
		return info, err
	}
	return bigInfo{info}, nil
}

func (d *decodeFS) ReadFile(name string) ([]byte, error) {
	if dropVolume(name) == decodeBigAbs {
		d.mu.Lock()
		d.reads = append(d.reads, name)
		d.mu.Unlock()
	}
	return d.memFS.ReadFile(name)
}

// builtDecode is the project over src, built, so its `out/use.cbin` and `out/use.json` exist.
func builtDecode(t *testing.T, src string) (*canon.Project, *decodeFS) {
	t.Helper()
	fsys := &decodeFS{memFS: newMemFS(map[string][]byte{
		decodeRoot + "/project.canon": []byte(decodeProject),
		decodeRoot + "/a/a.canon":     []byte(src),
	})}
	p, err := canon.Open(decodeRoot, canon.Options{FS: fsys, Cache: "off"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	res, err := p.Build(context.Background(), canon.BuildOptions{})
	if err != nil || res.Check.HasErrors() {
		t.Fatalf("build: %v, %+v", err, res)
	}
	return p, fsys
}

func decodeOK(t *testing.T, p *canon.Project, file string) *canon.DecodeResult {
	t.Helper()
	res, err := p.Decode(context.Background(), file, canon.DecodeOptions{})
	if err != nil {
		t.Fatalf("Decode(%s): %v", file, err)
	}
	return res
}

// API.md DC1, DC2, DC3.
func TestDecode(t *testing.T) {
	t.Run("DC1 display and absolute path", func(t *testing.T) { // API.md DC1
		p, _ := builtDecode(t, decodeSource)
		shown, abs := decodeOK(t, p, decodeLabel), decodeOK(t, p, decodeAbs)
		if shown.File != decodeLabel || abs.File != decodeLabel {
			t.Errorf("files %q, %q, want %q", shown.File, abs.File, decodeLabel)
		}
		if shown.Check.HasErrors() || !bytes.Equal(shown.Document, abs.Document) || shown.Document == nil {
			t.Errorf("results differ: %+v %+v", shown, abs)
		}
	})
	t.Run("DC1 size past 2^30 is not read", func(t *testing.T) { // API.md DC1, DC3
		p, fsys := builtDecode(t, decodeSource)
		fsys.files[decodeBigAbs] = []byte("small")
		res := decodeOK(t, p, "out/big.cbin")
		if len(fsys.reads) != 0 || len(res.Check.Findings) != 1 || res.Check.Findings[0].Code != decodeCode() || res.Document != nil || res.Schema != "" {
			t.Errorf("reads %v, result %+v", fsys.reads, res)
		}
	})
	t.Run("DC1 unreadable is a PathError", func(t *testing.T) { // API.md DC1
		p, _ := builtDecode(t, decodeSource)
		for _, name := range []string{"out/missing.cbin", "out", "../outside"} {
			res, err := p.Decode(context.Background(), name, canon.DecodeOptions{})
			var pe *canon.PathError
			if res != nil || !errors.As(err, &pe) || !errors.Is(err, canon.ErrBadPath) || pe.Path != name {
				t.Errorf("%s: %v, %v", name, res, err)
			}
		}
	})
	t.Run("DC1 unreadable is a PathError even with check errors", func(t *testing.T) { // API.md DC1
		p, fsys := builtDecode(t, decodeSource)
		fsys.files["/p/a/a.canon"] = []byte(decodeSource + "let bad: Int = 1 / 0\n")
		fsys.stamp("/p/a/a.canon")
		res, err := p.Decode(context.Background(), "out/missing.cbin", canon.DecodeOptions{})
		if res != nil || !errors.Is(err, canon.ErrBadPath) {
			t.Errorf("%v, %v", res, err)
		}
	})
	t.Run("DC2 document equals emit json", func(t *testing.T) { // API.md DC2
		p, fsys := builtDecode(t, decodeSource)
		res := decodeOK(t, p, decodeLabel)
		want, err := fsys.ReadFile("/p/out/use.json")
		if err != nil {
			t.Fatal(err)
		}
		if res.Check.HasErrors() || res.Value != "use" || res.Package != "a" || !bytes.Equal(res.Document, want) {
			t.Errorf("document %q, want %q (%+v)", res.Document, want, res)
		}
	})
	t.Run("DC2 noValue and DC3 no match", func(t *testing.T) { // API.md DC2, DC3
		p, fsys := builtDecode(t, decodeSource)
		cbin := fsys.files[decodeAbs]
		fsys.files["/p/a/a.canon"] = []byte(decodeOther)
		fsys.files[decodeAbs] = cbin
		fsys.stamp("/p/a/a.canon")
		res := decodeOK(t, p, decodeLabel)
		if len(res.Check.Findings) != 1 || res.Check.Findings[0].Code != decodeCode() || res.Value != "" || res.Package != "" || res.Document != nil || res.Schema == "" {
			t.Fatalf("result %+v", res)
		}
		if f := res.Check.Findings[0]; f.Package != "" || f.Line != 0 || f.File != "" {
			t.Errorf("finding has a package or span: %+v", f)
		}
	})
	t.Run("DC3 matched package", func(t *testing.T) { // API.md DC3
		p, fsys := builtDecode(t, decodeSource)
		cbin := fsys.files[decodeAbs]
		fsys.files["/p/a/a.canon"] = []byte(strings.NewReplacer("{ x { w: 1 } }", "{ y { w: 2 } }", "spec: x", "spec: y").Replace(decodeSource))
		fsys.files[decodeAbs] = cbin
		fsys.stamp("/p/a/a.canon")
		res := decodeOK(t, p, decodeLabel)
		if len(res.Check.Findings) != 1 || res.Check.Findings[0].Code != decodeCode() || res.Check.Findings[0].Package != "a" {
			t.Fatalf("result %+v", res)
		}
		if res.Package != "a" || res.Value != "use" || res.Document != nil {
			t.Errorf("matched %q %q, document %q", res.Package, res.Value, res.Document)
		}
	})
}

// Concurrent Decode calls on one project share the read; API.md DC1, S8.
func TestDecodeConcurrent(t *testing.T) { // API.md DC1, S8
	p, _ := builtDecode(t, decodeSource)
	want := decodeOK(t, p, decodeLabel)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := p.Decode(context.Background(), decodeLabel, canon.DecodeOptions{})
			if err != nil || !bytes.Equal(res.Document, want.Document) || res.File != want.File {
				errs <- errors.Join(err, errors.New("result differs"))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// decodeCode is the code of the registry's E8154.
func decodeCode() string { return string(diag.E8154.Def().Code) }
