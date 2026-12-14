package ir_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// twoFaultsBinCase is a file of a C++ data reader: the holder's keys replaced, the ordinal of f past its enum when badF, and n's varint running past its row when lateN; want is what its text holds.
type twoFaultsBinCase struct {
	name, reader string
	keys         []cbinRekey
	badF, lateN  bool
	want         string
}

// twoFaultsF and twoFaultsFm replace the key of the holder's f, and of the one entry of its map fm, held at from.
func twoFaultsF(key string) cbinRekey { return cbinRekey{cbinEdit{path: "f"}, key} }

func twoFaultsFm(from, key string) cbinRekey {
	return cbinRekey{cbinEdit{path: "fm<" + from + ">"}, key}
}

// twoFaultsBinCases: a data reader checks each key as it reads it, in the file's order (BINARY.md §6.3): the leaf's own rule, then the owner's outermost list once; so the fault of f comes before that of fm, and either before n's. A wire name a member lacks has no binary form, an ordinal past the members has.
var twoFaultsBinCases = []twoFaultsBinCase{
	{"good", "rd", nil, false, false, ""},
	{"late", "rd", nil, false, true, "runs past the end"},
	{"ref_then_late", "rd", []cbinRekey{twoFaultsF("first")}, false, true, "ow.H.f: no entry first"},
	{"two_refs", "rd", []cbinRekey{twoFaultsF("first"), twoFaultsFm("second", "third")}, false, false, "ow.H.f: no entry first"},
	{"unknown_then_late", "rd", nil, true, true, "ow.Tone"},
	{"key_then_late", "rd", []cbinRekey{twoFaultsFm("second", "first")}, false, true, "ow.H.fm{key}: no entry first"},
	{"t_good", "rd2", nil, false, false, ""},
	{"t_ref_then_late", "rd2", []cbinRekey{twoFaultsF("shield")}, false, true, "ow2.H.f: no entry shield"},
	{"t_two_refs", "rd2", []cbinRekey{twoFaultsF("shield"), twoFaultsFm("sword", "shield")}, false, false, "ow2.H.f: no entry shield"},
	{"t_unknown_then_late", "rd2", []cbinRekey{twoFaultsF("zz")}, false, true, "ow2.H.f: unknown value zz"},
	{"t_key_then_late", "rd2", []cbinRekey{twoFaultsFm("sword", "shield")}, false, true, "ow2.H.fm{key}: no entry shield"},
}

// twoFaultsLists are the keys a ref of H's owner's outermost list holds, by reader (DECISIONS 688).
var twoFaultsLists = map[string]binwire.Held{"rd": {"ow.cs": {"z2": true}}, "rd2": {"ow2.l2": {"sword": true}}}

// Where the row of a file of one value stands (BINARY.md §5.2, §5.4): its head size, then the end of its one row, the row right after it.
const (
	twoFaultsHeadAt = 16
	twoFaultsWord   = 4
	twoFaultsMore   = 0x80 // a varint byte's continuation bit
	twoFaultsPast   = 9    // an ordinal past Tone's members
)

// twoFaultsBinArgs writes the files of twoFaultsBinCases under dir's cases and returns the probe's arguments, `reader:file`, and what it prints for them: binwire.Verdict's text, or the `noEntry` the Go and C++ readers give for a key its owner's list lacks (DECISIONS 688).
func twoFaultsBinArgs(t *testing.T, dir string) (args []string, want string) {
	t.Helper()
	var out strings.Builder
	pkgs := analyzed(t, dir)
	for _, c := range twoFaultsBinCases {
		p, v := cppRunValue(t, dir, c.reader, nestedHolder)
		file := cbinFile(t, p, v, c.keys...)
		row := int(binary.LittleEndian.Uint32(file[twoFaultsHeadAt:]))
		if c.badF {
			file[row+twoFaultsWord] = twoFaultsPast
		}
		if c.lateN {
			file[row+twoFaultsWord+int(binary.LittleEndian.Uint32(file[row:]))-1] |= twoFaultsMore
		}
		name := c.name + cbinExt
		if err := os.WriteFile(filepath.Join(dir, cppRunCases, name), bindiff.Reseal(file), e2eFileMode); err != nil {
			t.Fatal(err)
		}
		verdict := twoFaultsVerdict(t, cbinRead{p, v, file, name}, twoFaultsHeld(t, pkgs, p), twoFaultsLists[c.reader])
		if !strings.Contains(verdict, c.want) || (c.want == "") != (verdict == "ok") {
			t.Errorf("%s: the reference gives %q, want %q", c.name, verdict, c.want)
		}
		args = append(args, c.reader+":"+name)
		out.WriteString(name + ": " + verdict + "\n")
	}
	return args, out.String()
}

// twoFaultsHeld is the held set of p's C++ data reader, bindiff.HeldOf of its cpp emit: lt's items for rd2, where its refs' chain ends (BINARY.md §6.3, DECISIONS 689).
func twoFaultsHeld(t *testing.T, pkgs []*ir.Package, p *ir.Package) binwire.Held {
	t.Helper()
	i := slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetCpp })
	if i < 0 {
		t.Fatalf("%s has no cpp emit", p.Name)
	}
	return bindiff.HeldOf(pkgs, p, p.Emits[i])
}

// twoFaultsVerdict is what a reader holding held says of f: binwire.Verdict's refusal, unless a key its owner's list, of lists, lacks is met first.
func twoFaultsVerdict(t *testing.T, f cbinRead, held, lists binwire.Held) string {
	t.Helper()
	own, listed := cbinRefusal(t, f.p, f.v, f.file, held), cbinRefusal(t, f.p, f.v, f.file, lists)
	if listed != nil && (own == nil || own.Text(f.label) != listed.Text(f.label)) {
		return cbinNoEntry(t, f, lists)
	}
	if own != nil {
		return "error " + own.Text(f.label)
	}
	return "ok"
}
