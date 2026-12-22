package gogen_test

import (
	"strings"
	"testing"
)

// The q projects of the holder and open-cost tests: a class two keyed lists hold, and the smallest values of each kind.
const (
	holdersSrc   = "package q\n\n/// An element.\nrecord Item {\n  /// The key.\n  id: String\n  /// Another element of few.\n  next: ref few?\n}\n\n/// The other holder of Item.\nlet other: [Item] keyed by id = [{ id: \"o1\", next: \"i0\" }]\n\n/// The rows.\nlet few: [Item] keyed by id = [{ id: \"i0\", next: \"i1\" }, { id: \"i1\", next: \"i0\" }]\n"
	missingKey   = "zz"
	kindFlip     = 3
	refusalSlack = 2
)

// BINARY.md §6.3 (CONFORMANCE ruling of 2026-12-08, log): a ref into the value a file holds is looked up in that file for every holder of its class, not only when the class has one holder: Item, held by other and few, refs few; few's file naming a key neither value holds is `noEntry`, the Go reader's text equal to binwire.Verdict's.
func TestBinHolderRefs(t *testing.T) {
	q := newBinqSource(t, holdersSrc+binqTailEmit)
	if q.bv.v.Name != binqValue {
		t.Fatalf("the q value read is %s, want %s", q.bv.v.Name, binqValue)
	}
	exe := q.driver(t)
	next := q.bv.itemAt(t, "few[0].next")
	file := sealed(q.bv.file, replaceAt(next+1, missingKey))
	q.expect(t, exe, "a ref of a class two values hold, naming no key of its file", file, "noEntry")
	if got := openWith(t, exe, q.bv.file); got != okVerdict {
		t.Errorf("few's own file: %q, want ok", got)
	}
}

// openCase is one value whose smallest files open within n × S.
type openCase struct{ name, src string }

// BINARY.md §7 (ruling of 2026-12-08: S covers what an open allocates whatever the file holds): the smallest file a reader accepts, and one it refuses past its header (its kind changed, its head resealed), allocate at most n × <V>AllocPerByte bytes, plus the refusal's text when it refuses, after a warm-up open.
func TestAllocOpenOverhead(t *testing.T) {
	t.Parallel()
	for _, c := range []openCase{
		{"an empty keyed list", "package q\n\nrecord Item {\n  id: String\n}\n\nlet few: [Item] keyed by id = []\n"},
		{"an empty table", "package q\n\nrecord Item {\n  n: Int\n}\n\nlet few: table Item = {}\n"},
		{"a table with a FindBy index", "package q\n\nrecord Item {\n  code: Int @stable\n}\n\nlet few: stable table Item = {\n  a { code: 1 }\n}\n"},
		{"a record value", "package q\n\nrecord Few {\n  a: String?\n  b: String?\n  c: String?\n  d: String?\n  e: Int?\n}\n\nlet few: Few = {}\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			q := newBinqSource(t, c.src+binqTailEmit)
			s, exe := allocPerByteOf(t, q), q.driver(t)
			n, ok := allocated(t, exe, q.bv.file, q.bv.file)
			if bound := uint64(len(q.bv.file) * s); !ok || n > bound {
				t.Errorf("accepting %d bytes allocated %d (accepted %v), past n × S = %d", len(q.bv.file), n, ok, bound)
			}
			bad := append([]byte(nil), q.bv.file...)
			bad[kindAt] ^= kindFlip
			bad = sealHead(bad)
			text := openWith(t, exe, bad)
			n, ok = allocated(t, exe, q.bv.file, bad)
			if bound := uint64(len(bad)*s + refusalSlack*len(text)); ok || !strings.Contains(text, ": byte 12: kind ") || n > bound {
				t.Errorf("refusing %d bytes (%q) allocated %d (accepted %v), past n × S plus its text = %d", len(bad), text, n, ok, bound)
			}
		})
	}
}
