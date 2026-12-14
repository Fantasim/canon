package br

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// dump writes every row of recs through its public getters.
func dump(recs *Recs) string {
	var b strings.Builder
	for r := range recs.All() {
		maybe, hasMaybe := r.Maybe()
		note, hasNote := r.Note()
		fmt.Fprintf(&b, "%s %d %v %v/%v %q/%v", r.ID(), r.Level(), r.Flag(), maybe, hasMaybe, note, hasNote)
		for k, v := range r.Tags().All() {
			fmt.Fprintf(&b, " %d=%d", k, v)
		}
		for x := range r.Bits().All() {
			fmt.Fprintf(&b, " %v", x)
		}
		fmt.Fprintf(&b, " %s", r.Kind())
		if p := r.P(); p != nil {
			fmt.Fprintf(&b, " p%d", p.Branch().Position())
		}
		if peer := r.Peer(); peer != nil {
			fmt.Fprintf(&b, " peer=%s", peer.ID())
		}
		badge, hasBadge := r.BadgeID()
		fmt.Fprintf(&b, " %s %v/%v", r.RankID(), badge, hasBadge)
		for it := range r.Items().All() {
			fmt.Fprintf(&b, " %s:%d", it.ID(), it.N())
		}
		fmt.Fprintf(&b, " %s q%d\n", r.ShapeID(), r.Q().Branch().Position())
	}
	return b.String()
}

// ADR-0028 §7 test 11 (D2): after OpenRecs(b), overwriting b with zeros leaves every row unchanged.
func TestBinKeepsNoBytes(t *testing.T) {
	b, err := os.ReadFile("../../bin/recs.cbin")
	if err != nil {
		t.Fatal(err)
	}
	recs, err := OpenRecs(b)
	if err != nil {
		t.Fatal(err)
	}
	before := dump(recs)
	for i := range b {
		b[i] = 0
	}
	if after := dump(recs); after != before || !strings.Contains(before, "r1 5 true false/true") {
		t.Errorf("rows changed when the bytes were overwritten:\n%s\nthen\n%s", before, after)
	}
	if r, ok := recs.Find("r2"); !ok || r != recs.At(1) || r.Peer() != recs.At(0) {
		t.Errorf("Find(r2) or its peer is not At's row (DECISIONS 401)")
	}
}

// CODEGEN.md §5.11, D9: the snapshot reads lefts, then rights, and lefts' refs point at rights' rows.
func TestBinSnapshotRefs(t *testing.T) {
	s, err := LoadBrSnapshot("../../bin")
	if err != nil {
		t.Fatal(err)
	}
	l, _ := s.Lefts().Find("l2")
	if r, ok := s.Rights().Find("y"); !ok || l.To() != r || r.N() != 2 {
		t.Errorf("lefts' l2 does not point at rights' y")
	}
}
