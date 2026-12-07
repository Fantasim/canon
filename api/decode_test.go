package canon_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"time"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
)

const (
	decodeOutsideAbs = "/elsewhere/use.cbin"
	decodeCalls      = 8
	decodeSettle     = 200 * time.Millisecond
	decodeRoot       = "/p"
	decodeLabel      = "out/use.cbin"
	decodeAbs        = "/p/out/use.cbin"
	decodeBigAbs     = "/p/out/big.cbin"
	decodeBigSize    = 1<<30 + 8
	decodeProject    = "project acme {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n}\n"
	decodeSource     = "/// A.\npackage a\n\n/// A spec.\nrecord Spec {\n  /// A weight.\n  w: Int\n}\n\n/// The specs.\nlet specs: table Spec = { x { w: 1 } }\n\n" +
		"/// A use.\nrecord Use {\n  /// The ref.\n  spec: ref specs\n}\n\n/// The use.\nlet use: Use = { spec: x }\n\n" +
		"emit json { out: \"@out/use.json\", values: [use] }\nemit bin { out: \"@out/\", values: [use] }\n"
	decodeNoBin = "/// B.\npackage b\n\n/// V.\nlet v: Int = 1\n"
	decodeOther = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: \"@out/\" }\n"
)

// decodeFS is a memFS where decodeBigAbs is stat'ed as past 2^30 bytes and a read of it is counted.
type decodeFS struct {
	*memFS
	mu      sync.Mutex
	reads   []string
	cbins   int           // reads of decodeOutsideAbs
	gate    chan struct{} // when set, a read of decodeOutsideAbs waits for it to close
	refused string        // when set, a read of this name fails after a good Stat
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
	if dropVolume(name) == d.refused {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrPermission}
	}
	if dropVolume(name) == decodeOutsideAbs {
		d.mu.Lock()
		d.cbins++
		gate := d.gate
		d.mu.Unlock()
		if gate != nil {
			<-gate
		}
	}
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
		decodeRoot + "/b/b.canon":     []byte(decodeNoBin),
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

// API.md DC1.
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
	t.Run("DC1 unreadable is a PathError with its reason", func(t *testing.T) { // API.md DC1
		p, fsys := builtDecode(t, decodeSource)
		fsys.files[decodeBigAbs] = []byte("x")
		fsys.files["/p/out/refused.cbin"] = []byte("x")
		fsys.refused = "/p/out/refused.cbin"
		for _, c := range []struct{ name, detail string }{
			{"out/missing.cbin", "the file does not exist"},
			{"out", "the name is a directory"},
			{"../outside", "the name has no place on disk"},
			{"out/refused.cbin", "the file cannot be read"},
			{"/p/out/missing.x", "the file does not exist"},
		} {
			name, detail := c.name, c.detail
			res, err := p.Decode(context.Background(), name, canon.DecodeOptions{})
			var pe *canon.PathError
			if res != nil || !errors.As(err, &pe) || !errors.Is(err, canon.ErrBadPath) || pe.Path != name || pe.Detail != detail {
				t.Errorf("%s: %v, %v, want detail %q", name, res, err, detail)
			}
		}
	})
	t.Run("DC1 unreadable is a PathError even with check errors", func(t *testing.T) { // API.md DC1
		p, fsys := builtDecode(t, decodeSource)
		fsys.files["/p/a/a.canon"] = []byte(decodeSource + "let bad: Int = 1 / 0\n")
		fsys.stamp("/p/a/a.canon")
		fsys.refused = decodeAbs
		fsys.stamp(decodeAbs) // the build keeps what it read before, by modification time
		if check, err := p.Check(context.Background()); err != nil || !check.HasErrors() {
			t.Fatalf("the project must have a check error: %v, %v", check, err)
		}
		res, err := p.Decode(context.Background(), decodeLabel, canon.DecodeOptions{})
		if res != nil || !errors.Is(err, canon.ErrBadPath) {
			t.Errorf("%v, %v", res, err)
		}
	})
	t.Run("DC1 absolute path outside the project keeps its name", func(t *testing.T) { // API.md DC1
		p, fsys := builtDecode(t, decodeSource)
		fsys.files[decodeOutsideAbs] = fsys.files[decodeAbs]
		res := decodeOK(t, p, decodeOutsideAbs)
		if res.File != decodeOutsideAbs || res.Check.HasErrors() || res.Document == nil {
			t.Errorf("result %+v", res)
		}
	})
	t.Run("DC2 selection", func(t *testing.T) { // API.md DC2, R1
		p, _ := builtDecode(t, decodeSource)
		if _, err := p.Decode(context.Background(), decodeLabel, canon.DecodeOptions{Packages: []string{"zz"}}); !errors.Is(err, canon.ErrUnknownPackage) {
			t.Errorf("unknown selector: %v", err)
		}
		res, err := p.Decode(context.Background(), decodeLabel, canon.DecodeOptions{Packages: []string{"b"}})
		if err != nil || len(res.Check.Findings) != 1 || res.Check.Findings[0].Code != decodeCode() || res.Value != "" || res.Document != nil {
			t.Errorf("a package writing no bin value: %v, %+v", err, res)
		}
	})
}

// API.md DC2, DC3.
func TestDecodeValue(t *testing.T) { // API.md DC2, DC3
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

// Identical concurrent Decode calls read the file once (the snapshot's cache, API.md S1; S8's sharing is workspace's TestShareOneComputation) and each gets a document of its own.
func TestDecodeConcurrent(t *testing.T) { // API.md DC1, S8
	p, fsys := builtDecode(t, decodeSource)
	want, err := fsys.ReadFile("/p/out/use.json")
	if err != nil {
		t.Fatal(err)
	}
	fsys.files[decodeOutsideAbs] = fsys.files[decodeAbs]
	fsys.setGate(make(chan struct{}))
	var wg sync.WaitGroup
	results := make([]*canon.DecodeResult, decodeCalls)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := p.Decode(context.Background(), decodeOutsideAbs, canon.DecodeOptions{})
			if err != nil {
				t.Error(err)
			}
			results[i] = res
		}()
	}
	deadline := time.After(decodeSettle * decodeCalls)
	for fsys.reading() == 0 {
		select {
		case <-deadline:
			t.Fatal("no Decode call reached the file")
		case <-time.After(time.Millisecond):
		}
	}
	time.Sleep(decodeSettle)
	if n := fsys.reading(); n != 1 { // every call is in by now
		t.Errorf("%d reads of the file while the calls wait, want 1", n)
	}
	close(fsys.gate)
	wg.Wait()
	for _, r := range results {
		if r == nil || !bytes.Equal(r.Document, want) {
			t.Fatalf("result %+v", r)
		}
	}
	results[0].Document[0] ^= 1
	if !bytes.Equal(results[1].Document, want) {
		t.Error("a document is shared between results")
	}
}

func (d *decodeFS) setGate(g chan struct{}) {
	d.mu.Lock()
	d.gate = g
	d.mu.Unlock()
}

func (d *decodeFS) reading() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cbins
}

// decodeCode is the code of the registry's E8154.
func decodeCode() string { return string(diag.E8154.Def().Code) }
