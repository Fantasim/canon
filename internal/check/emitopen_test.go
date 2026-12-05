package check_test

import (
	"slices"
	"strings"
	"testing"
)

// CODEGEN.md §2.1, DECISIONS 275 and 619 (D-CODEDTABLE): a coded table's let named by `open` is accepted and recorded in the name index, as an opened enum is, so a rename of the let reaches the emit.
func TestOpenCodedTableIndexed(t *testing.T) {
	prog, files, out := checkSet(t, [][2]string{{"a/a.canon", `package a

/// A tier.
record Tier {
  /// Its code.
  code: UInt8 @stable
}

/// The tiers.
let tiers: stable table Tier = { bronze { code: 1 } }

emit go { out: "@sovcommon/a", mode: types, open: [tiers] }
`}})
	if !strings.HasPrefix(out, noFindings) {
		t.Fatalf("findings:\n%s", out)
	}
	o := declNamed(t, prog, files, declAt{"a/a.canon", "tiers", 1})
	want := []string{"a/a.canon:10:5 decl code tiers", "a/a.canon:12:52 emit-values code tiers"}
	if got := occText(prog.Occurrences(o)); !slices.Equal(got, want) {
		t.Errorf("Occurrences(tiers) = %q, want %q", got, want)
	}
}

// TYPES.md §1, DECISIONS 275, 364 and 427: a public let in error named by `open` gets no E8009 (the error type produces no further diagnostics) and is still recorded in the name index.
func TestOpenInErrorIndexed(t *testing.T) {
	prog, files, out := checkSet(t, [][2]string{{"a/a.canon", `package a

/// A tier.
record Tier {
  /// Its code.
  code: UInt8Typo @stable
}

/// The tiers.
let tiers: stable table Tier = {}

/// The others.
let others: stable table Missing = {}

emit go { out: "@sovcommon/a", mode: types, open: [tiers, others] }
`}})
	if strings.Contains(out, "open of emit") || !strings.Contains(out, "unknown name UInt8Typo") || !strings.Contains(out, "unknown name Missing") {
		t.Fatalf("want the two unknown names alone, got:\n%s", out)
	}
	for _, n := range []struct {
		name string
		want []string
	}{
		{"tiers", []string{"a/a.canon:10:5 decl code tiers", "a/a.canon:15:52 emit-values code tiers"}},
		{"others", []string{"a/a.canon:13:5 decl code others", "a/a.canon:15:59 emit-values code others"}},
	} {
		o := declNamed(t, prog, files, declAt{"a/a.canon", n.name, 1})
		if got := occText(prog.Occurrences(o)); !slices.Equal(got, n.want) {
			t.Errorf("Occurrences(%s) = %q, want %q", n.name, got, n.want)
		}
	}
}
