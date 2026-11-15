package conform_test

import (
	"context"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// The caps of D-VECCAP (DECISIONS 542) as the tests below count them.
const (
	capReceivers = 700
	capVectors   = 4096
	manyTests    = 4200 // more test vectors than the cap
)

// receiverWith is p's record with another heal.
func receiverWith(p value.Value, heal int64) value.Value {
	rec := *p.(*value.Record)
	rec.Fields = append([]value.Value(nil), rec.Fields...)
	rec.Fields[1] = &value.Int{V: heal, T: rec.Fields[1].(*value.Int).T}
	return &rec
}

// healVectors are healFor's vectors when the test calls it once, with 200, on each receiver heal from..to.
func healVectors(t *testing.T, from, to int64) []*ir.Vector {
	t.Helper()
	w, ref := pipeline(t)
	p := w.value(t, "pipeline", "p")
	_, obj := w.fn(t, "pipeline", "Potion", "healFor")
	ref.calls = nil
	for h := from; h <= to; h++ {
		ref.calls = append(ref.calls, conform.Call{Fn: obj, Recv: receiverWith(p, h), Args: []value.Value{integer(200)}})
	}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags); err != nil {
		t.Fatal(err)
	}
	heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
	return heal.Vectors
}

// CONFORMANCE.md §6.3, DECISIONS 542 (D-VECCAP): generated vectors stop at 4,096 in tuple then candidate order; test vectors, even past 4,096, are all kept first.
func TestCapturedVectorsBounded(t *testing.T) {
	for _, n := range []int64{capReceivers, manyTests} {
		vs := healVectors(t, 1, n)
		if got, want := len(vs), int(n)+capVectors; got != want {
			t.Fatalf("%d test calls: %d vectors, want %d test vectors and %d generated", n, got, n, capVectors)
		}
		for i, v := range vs[:n] {
			if intOf(v.Args[0]) != 200 || intOf(v.Recv[0]) != int64(i+1) {
				t.Fatalf("%d test calls: test vector %d is out of call order", n, i)
			}
		}
	}
	vs := healVectors(t, 1, capReceivers)[capReceivers:]
	if intOf(vs[0].Recv[0]) != 1 || intOf(vs[0].Args[0]) != intMin {
		t.Errorf("first generated vector is heal %d, arg %d, want receiver 1 and the lowest candidate", intOf(vs[0].Recv[0]), intOf(vs[0].Args[0]))
	}
	for i := 1; i < len(vs); i++ {
		if intOf(vs[i].Recv[0]) < intOf(vs[i-1].Recv[0]) {
			t.Fatalf("generated vector %d goes back to an earlier receiver", i)
		}
	}
	last := intOf(vs[len(vs)-1].Recv[0])
	if last >= capReceivers {
		t.Fatalf("the cap reached receiver %d: the test needs fewer", last)
	}
	var tail []int64 // the last receiver's kept arguments, a prefix of its alone-run sequence
	for _, v := range vs {
		if intOf(v.Recv[0]) == last {
			tail = append(tail, intOf(v.Args[0]))
		}
	}
	alone := healVectors(t, last, last)[1:] // its test vector first
	var want []int64
	for _, v := range alone {
		want = append(want, intOf(v.Args[0]))
	}
	for i, a := range tail {
		if a != want[i] {
			t.Fatalf("receiver %d: kept argument %d is %d, want %d", last, i, a, want[i])
		}
	}
}
