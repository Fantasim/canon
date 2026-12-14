package gogen_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// BINARY.md §6.3, §7, DECISIONS 689, CODEGEN.md §5.8, §5.9: through the driver, every file of zones whose rows zz and yy no member of the held id has, a ref to them in a map's keys, in a keyed list inside a row or as a union's base, gives binwire.Verdict's verdict byte for byte: `unknownValue` at the first ref naming one, before any repeat and before its own row; so do files of hundreds of such keys, short and long.
func TestBinDriverHeldKeys(t *testing.T) {
	t.Parallel()
	b := bdBuild(t, bdProjectNamed(t, "uz"))
	x := bdDifferential(t, b, "uz")
	bv := bdValue(t, b.d, "uz", unsetFile)
	var files []diffFile
	for _, c := range unsetCases {
		file := unsetFileOf(t, bv, unsetRow("sword", c.field, c.value), unsetRow("zz", "", ""), unsetRow("yy", "", ""))
		if got, variant := dataVerdict(t, bv, unsetFile+dataExt, file, x.held); variant != unsetUnknown || !strings.Contains(got, unsetText(c)) {
			t.Errorf("%s: binwire says %q (%s), want %s %q", c.name, got, variant, unsetUnknown, unsetText(c))
		}
		files = append(files, diffFile{unsetFile, c.name, file})
	}
	for _, pad := range []string{"", strings.Repeat("y", unsetLong)} {
		files = append(files, diffFile{unsetFile, fmt.Sprintf("%d keys no member has, %d bytes longer", unsetMany, len(pad)), unsetManyFile(t, bv, pad)})
	}
	if n := x.compare(t, files); n != 0 {
		t.Errorf("%d of %d files accepted: every file must be refused", n, len(files))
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
		raw, variant := dataVerdict(t, bv, "recs.cbin", file, x.held)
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

// bdOwned are the files of the package's driver comparison given another verdict than binwire's plain one (the reader's held set, no owner's list): the files a Go reader refuses `noEntry` for an owner's list (DECISIONS 688), each named project/package/value/name. A ref whose chain ends at a held id is binwire's plain verdict (DECISIONS 689): no file is given another for it.
func bdOwned(t *testing.T, x *differential, prefix string, files []diffFile) []string {
	t.Helper()
	_, tailEntry := keyWords("noEntry")
	var owned []string
	for _, f := range files {
		full, isOwned := x.expected(t, f)
		name := prefix + "/" + f.value + "/" + f.name
		switch {
		case isOwned && !strings.HasSuffix(full.Err, tailEntry):
			t.Errorf("%s: an owner's refusal %q is not a noEntry", name, full.Err)
		case isOwned:
			owned = append(owned, name)
		}
	}
	return owned
}

// DECISIONS 688, 689: the files of every project and package (project/package/value/name) whose verdict a Go reader gives is not binwire.Verdict's plain one are the named ones of bindriver_exempt_test.go, and no other: 32 refused `noEntry` by an owner's keyed list (CODEGEN.md §2.8, §5.9). A ref whose chain ends at a held closed id is refused `unknownValue` by binwire.Verdict as by the reader: no file is named for it. Each is the refusal its decision describes, and the driver gives it (TestBinDriverVerdicts compares every file).
func TestBinDriverExempt(t *testing.T) {
	t.Parallel()
	var owned []string
	for _, pr := range bdProjects {
		b := bdBuild(t, pr)
		for _, pkg := range bdPackages(b.d) {
			owned = append(owned, bdOwned(t, bdDifferential(t, b, pkg), pr.name+"/"+pkg, bdFiles(t, b, pkg, bdMutants))...)
		}
	}
	slices.Sort(owned)
	if want := slices.Sorted(slices.Values(bdExemptOwned)); !slices.Equal(owned, want) {
		t.Errorf("noEntry: %d files, want the %d named:\n%q\nwant\n%q", len(owned), len(want), owned, want)
	}
}
