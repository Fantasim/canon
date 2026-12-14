package gogen_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// BINARY.md §6.3, §7, CODEGEN.md §5.8, §5.9: through the driver, every file of zones whose rows zz and yy no member of the held id has, each ref to them in a map's keys or in a keyed list inside a row, two of them or one with the id's first member, gives binwire.Verdict's verdict byte for byte: the zz row's own key `unknownValue` where no key repeats, `keyRepeat` where one, known or not, does; so do files of hundreds of such keys, short and long.
func TestBinDriverHeldKeys(t *testing.T) {
	t.Parallel()
	b := bdBuild(t, bdProjectNamed(t, "uz"))
	x := bdDifferential(t, b, "uz")
	bv := bdValue(t, b.d, "uz", unsetFile)
	var files []diffFile
	repeats := 0
	for _, c := range unsetCases {
		file := unsetFileOf(t, bv, unsetRow("sword", c.field, c.value), unsetRow("zz", "", ""), unsetRow("yy", "", ""))
		want, text := unsetUnknown, unsetRefusal
		if c.twice {
			file, want, text, repeats = unsetTwice(t, file), unsetRepeat, ": a key repeats ", repeats+1
		}
		if got, variant := dataVerdict(t, bv, unsetFile+dataExt, file, x.heldOf(unsetFile)); variant != want || !strings.Contains(got, text) {
			t.Errorf("%s: binwire says %q (%s), want %s %q", c.name, got, variant, want, text)
		}
		files = append(files, diffFile{unsetFile, c.name, file})
	}
	for _, pad := range []string{"", strings.Repeat("y", unsetLong)} {
		files = append(files, diffFile{unsetFile, fmt.Sprintf("%d keys no member has, %d bytes longer", unsetMany, len(pad)), unsetManyFile(t, bv, pad)})
	}
	if n := x.compare(t, files); n != 0 || repeats == 0 {
		t.Errorf("%d of %d files accepted, %d with a repeated key: every file must be refused, some for a repeat", n, len(files), repeats)
	}
}

// bdEscapes are a key of a ref that names no entry, its first byte set to a backslash, a line feed and a carriage return: the refusal's text holds it, which the driver writes as `\\`, `\n` and `\r` on its one `ERR` line.
var bdEscapes = []struct{ name, key, escaped string }{{"backslash", "\\", `\\2`}, {"line feed", "\n", `\n2`}, {"carriage return", "\r", `\r2`}}

// ADR-0028 §9.6 Decision 1, log 12-13: the text after `ERR ` is one line: a backslash as `\\`, a line feed as `\n` and a carriage return as `\r`, as bindiff's expected side writes them.
func TestBinDriverEscape(t *testing.T) {
	t.Parallel()
	b := bdBuild(t, bdProjectNamed(t, "br"))
	x := bdDifferential(t, b, "br")
	bv := bdValue(t, b.d, "br", "recs")
	at := bv.itemAt(t, "recs[0].peer") + 1
	var files []diffFile
	for _, c := range bdEscapes {
		file := sealed(bv.file, setByte(at, c.key[0]))
		raw, variant := dataVerdict(t, bv, "recs.cbin", file, x.heldOf("recs"))
		if variant == "" || !strings.Contains(raw, c.key+"2") {
			t.Fatalf("%s: binwire says %q (%s): the key is not in the refusal", c.name, raw, variant)
		}
		if want, _ := x.expected(t, diffFile{"recs", c.name, file}); !strings.HasSuffix(strings.TrimSuffix(want.Err, "; rebuild the data"), c.escaped) || strings.ContainsAny(want.Err, "\n\r") {
			t.Fatalf("%s: the expected text %q is not escaped as %q", c.name, want.Err, c.escaped)
		}
		files = append(files, diffFile{"recs", c.name, file})
	}
	if n := x.compare(t, files); n != 0 {
		t.Errorf("%d of %d files accepted, want none", n, len(files))
	}
}

// bdClassify is the files of the package's driver comparison given another verdict than binwire's plain one (the reader's held set, no chain, no owner's list): the files a Go reader refuses `noEntry` for an owner's list, and those it refuses `unknownValue` at the chain's held id; each is named project/package/value/name.
func bdClassify(t *testing.T, x *differential, prefix string, files []diffFile) (owned, chained []string) {
	t.Helper()
	_, tailEntry := keyWords("noEntry")
	words, tailUnknown := keyWords("unknownValue")
	for _, f := range files {
		base, err := bindiff.Reference(x.p, x.vals[f.value], f.file, binwire.Strict, x.held)
		if err != nil {
			t.Fatal(err)
		}
		chain, err := bindiff.Reference(x.p, x.vals[f.value], f.file, binwire.Strict, x.heldOf(f.value))
		if err != nil {
			t.Fatal(err)
		}
		full, isOwned := x.expected(t, f)
		name := prefix + "/" + f.value + "/" + f.name
		switch {
		case isOwned && !strings.HasSuffix(full.Err, tailEntry):
			t.Errorf("%s: an owner's refusal %q is not a noEntry", name, full.Err)
		case isOwned:
			owned = append(owned, name)
		case chain.Text() != base.Text() && (chain.OK || !strings.Contains(chain.Err, words) || !strings.HasSuffix(chain.Err, tailUnknown)):
			t.Errorf("%s: a held chain's refusal %q is not an unknownValue", name, chain.Text())
		case chain.Text() != base.Text():
			chained = append(chained, name)
		}
	}
	return owned, chained
}

// DECISIONS 688, 689: the files of every project and package (project/package/value/name) whose verdict a Go reader gives is not binwire.Verdict's plain one are the named ones of bindriver_exempt_test.go, and no other: 32 refused `noEntry` by an owner's keyed list (CODEGEN.md §2.8, §5.9), 11 refused `unknownValue` for a key no member of a held closed id has, a ref whose chain ends at that id (owed 121). Each is the refusal its decision describes, and the driver gives it (TestBinDriverVerdicts compares every file).
func TestBinDriverExempt(t *testing.T) {
	t.Parallel()
	var owned, chained []string
	for _, pr := range bdProjects {
		b := bdBuild(t, pr)
		for _, pkg := range bdPackages(b.d) {
			o, c := bdClassify(t, bdDifferential(t, b, pkg), pr.name+"/"+pkg, bdFiles(t, b, pkg, bdMutants))
			owned, chained = append(owned, o...), append(chained, c...)
		}
	}
	for _, c := range []struct {
		name      string
		got, want []string
	}{{"noEntry", owned, bdExemptOwned}, {"held chain", chained, bdExemptChained}} {
		slices.Sort(c.got)
		if !slices.Equal(c.got, slices.Sorted(slices.Values(c.want))) {
			t.Errorf("%s: %d files, want the %d named:\n%q\nwant\n%q", c.name, len(c.got), len(c.want), c.got, c.want)
		}
	}
}
