package main

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// analysed are the two packages of the project: the one holding the table and the one whose `@text` fn writes the JSON text.
type analysed struct {
	items, file *ir.Package
	all         []*ir.Package
}

// analyseAll is the IR of every package of the project in dir, analysed in process.
func analyseAll(t *testing.T, dir string) []*ir.Package {
	t.Helper()
	p, err := build.Open(build.OS(), dir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return a.IR()
}

// analyse is the IR of the bench project in dir: its two packages and all of them.
func analyse(t *testing.T, dir string) analysed {
	t.Helper()
	out := analysed{all: analyseAll(t, dir)}
	for _, pkg := range out.all {
		switch pkg.Name {
		case pkgName:
			out.items = pkg
		case fileDir:
			out.file = pkg
		}
	}
	if out.items == nil || out.file == nil {
		t.Fatalf("the project lacks package %s or %s", pkgName, fileDir)
	}
	return out
}

// scaledEntries are the entries of table, k times over: block b of row j is the row j with the key of row b×n+j (the first block keeps its keys).
func scaledEntries(table *value.Table, k int) []*value.Record {
	n := len(table.Entries)
	out := make([]*value.Record, 0, n*k)
	for b := range k {
		for j, src := range table.Entries {
			if b == 0 {
				out = append(out, src)
				continue
			}
			row := *src
			id := *src.Ident
			id.Key = value.Key{S: fmt.Sprintf(itemKeyFmt, b*n+j+1)}
			row.Ident = &id
			out = append(out, &row)
		}
	}
	return out
}

// scaledItems is p with its table k times the rows, and the entries of that table (the evaluator at that scale is bench-scale's subject, ADR-0028 §10.4 Decision 3).
func scaledItems(t *testing.T, p *ir.Package, k int) (*ir.Package, []*value.Record) {
	t.Helper()
	q := *p
	q.Values = slices.Clone(p.Values)
	for i, v := range q.Values {
		if table, ok := v.V.(*value.Table); ok && v.Name == tableName {
			entries := scaledEntries(table, k)
			scaled := *v
			scaled.V = &value.Table{T: table.T, Entries: entries, P: table.P}
			q.Values[i] = &scaled
			return &q, entries
		}
	}
	t.Fatalf("package %s has no table %s", p.Name, tableName)
	return nil, nil
}

// binFile is the binary file of q's table, written by the build's writer (bingen).
func binFile(t *testing.T, q *ir.Package) []byte {
	t.Helper()
	i := slices.IndexFunc(q.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetBin })
	if i < 0 {
		t.Fatal("the package has no emit bin")
	}
	files, err := bingen.Generate(q, q.Emits[i])
	if err != nil || len(files) != 1 {
		t.Fatalf("bingen: %d files, %v", len(files), err)
	}
	return files[0].Content
}

// jsonFile is the `@text` file of the package of the JSON text with its list holding entries, written by the writer `canon build` uses for a `@text` result (ir.TextFiles' wire.Text).
func jsonFile(t *testing.T, file *ir.Package, entries []*value.Record) []byte {
	t.Helper()
	rec, ok := file.TextFns[0].Value.(*value.Record)
	if !ok {
		t.Fatal("the text fn's value is no record")
	}
	list := rec.Fields[0].(*value.List)
	elems := make([]value.Value, len(entries))
	for i, e := range entries {
		elems[i] = e
	}
	scaled := &value.Record{T: rec.T, Fields: []value.Value{&value.List{T: list.T, Elems: elems, P: list.P}}, Set: rec.Set, P: rec.P}
	b, err := wire.Text(scaled)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
