package ir_test

import (
	"bytes"
	"errors"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	jsongen "github.com/fantasim/canonlang/internal/gen/json"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"golang.org/x/tools/txtar"
)

const (
	binFindings = "testdata/binfindings/*.txtar"
	binSource   = "a/a.canon"
	binFindPkg  = "a"
)

// TestBinFindings is BINARY.md §4.11, DECISIONS 606, 686 (CODEGEN.md §5.6, ERRORS.md E8019 DependentEnclosingTable): the encoder follows a discriminant path through records and refs, Package.Entry resolving a ref into a let or a let path, @reload or not, and refusing one into an enclosing record's table field, whose targets differ per enclosing value. Each case is built through internal/build, its evaluator the host (the findings world decodes no value read through a ref), and its findings, written with -update, are E8019 alone, each at a value emit bin writes or at a package fn of its `$fns` carrier. A value refused, or the carrier of a refused fn, is one binwire.Encode cannot write (ErrInternal); every other encodes, with its package fns when it is the carrier, and decodes back to the JSON document gen/json writes for it. Refused: enclosing (a field's discriminant), arms (deep: a dependent arm read with the outer arguments, rdeep: a record arm holding one), method (a stored method's result), fns (a package fn's result). Encoded: reloaddirect, reloadparam, reloadkey (a @reload let, directly, through a record parameter, through a dependent map's key), letpath, armsreload, arms' flat and rflat (the arm written reads no kind), nondisc (an argument that is not the discriminant read through the enclosing table), reloadtwin.
func TestBinFindings(t *testing.T) {
	golden.Run(t, binFindings, func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		a := openE2E(t, c.Path)
		res := a.Result()
		refused := binRefusedValues(t, c, res.List)
		p := irPackageNamed(t, a.IR(), binFindPkg)
		docs := binJSONDocuments(t, p)
		methods, _ := ir.DataMethods(p)
		for _, v := range p.Values {
			want := slices.Contains(refused, v.Name) || v.Name == p.FnsValue && slices.ContainsFunc(p.Fns, func(fn *ir.ExportFn) bool { return slices.Contains(refused, fn.Name) })
			in := &binwire.Input{Pkg: p, Value: v, Methods: methods}
			if v.Name == p.FnsValue {
				fns, err := ir.PackageFns(p.Fns)
				if err != nil {
					t.Fatal(err)
				}
				in.Fns = fns
			}
			b, err := binwire.Encode(in)
			if want != errors.Is(err, binwire.ErrInternal) || !want && err != nil {
				t.Errorf("%s: Encode %v, refused %v", v.Name, err, want)
			}
			if err == nil {
				binRoundTrip(t, p, v, b, docs)
			}
		}
		var buf bytes.Buffer
		if err := diag.Render(&buf, a.Files(), res.List, diag.RenderOptions{Summary: res.Summary, Golden: true}); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}, golden.Expected(findingsFile))
}

// binJSONDocuments are the documents p's emit json writes, by value name.
func binJSONDocuments(t *testing.T, p *ir.Package) map[string][]byte {
	t.Helper()
	i := slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetJSON })
	if i < 0 {
		t.Fatalf("%s: no emit json", p.Name)
	}
	files, err := jsongen.Generate(p, p.Emits[i])
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range files {
		out[strings.TrimSuffix(path.Base(f.Path), jsonExt)] = f.Content
	}
	return out
}

// binRoundTrip decodes the binary file b of v and wants the document of what it read to be v's JSON document (BINARY.md §6; WIRE.md §8.2).
func binRoundTrip(t *testing.T, p *ir.Package, v *ir.Value, b []byte, docs map[string][]byte) {
	t.Helper()
	doc, err := binwire.Decode(b, p, v, nil)
	if err != nil {
		t.Errorf("%s: Decode %v", v.Name, err)
		return
	}
	got, err := doc.Document()
	if err != nil {
		t.Errorf("%s: Document %v", v.Name, err)
		return
	}
	if want := docs[v.Name]; !bytes.Equal(got, want) {
		t.Errorf("%s decodes to\n%s\nwant\n%s", v.Name, got, want)
	}
}

// binRefusedValues are the source texts of the spans of fs, every one of which must be an E8019: the names of the values refused.
func binRefusedValues(t *testing.T, c golden.Case, fs []diag.Finding) []string {
	t.Helper()
	i := slices.IndexFunc(c.Archive.Files, func(f txtar.File) bool { return f.Name == binSource })
	if i < 0 {
		t.Fatalf("%s: no %s", c.Path, binSource)
	}
	src := c.Archive.Files[i].Data
	var out []string
	for _, f := range fs {
		if f.Code != diag.E8019.Def().Code || int(f.Span.End) > len(src) || f.Span.Start > f.Span.End {
			t.Fatalf("finding %s %s, want %s alone", f.Code, f.Message, diag.E8019.Def().Code)
		}
		out = append(out, string(src[f.Span.Start:f.Span.End]))
	}
	return out
}
