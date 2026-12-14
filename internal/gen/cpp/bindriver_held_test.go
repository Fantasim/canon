package cppgen_test

import (
	"fmt"
	"strings"
	"testing"
)

// bdUnsetSources are the fixture of TestBinReadUnsetKeys: zones, keyed by an id of lib's baked items {sword, axe}, whose rows ref the list itself in a map's keys and as the keys of keyed lists inside them; Wide holds its key alone.
var bdUnsetSources = map[string]string{"lib/lib.canon": unsetLib, "uz/uz.canon": fmt.Sprintf(unsetSrc, "")}

// BINARY.md §6.3, §7, CODEGEN.md §5.8, §5.9: through the driver, every file of zones whose rows zz and yy no member of the held id has, each ref to them in a map's keys or in a keyed list inside a row, two of them or one with the id's first member, gives binwire.Verdict's verdict byte for byte: the zz row's own key `unknownValue` where no key repeats, `keyRepeat` where one, known or not, does; so do files of hundreds of such keys, short and long.
func TestBinDriverHeldKeys(t *testing.T) {
	t.Parallel()
	pr := bdProjectNamed(t, "uz")
	b := bdProjectOf(t, pr)
	bins, dir := bdBinaries(t, pr, nil)
	p, v := b.value(t, pr.pkg, "zones")
	held := brHeld(b.pkgs, p, nil)
	var files []bdFile
	repeats := 0
	for _, c := range unsetCases {
		data := unsetFile(t, p, v, c, "")
		f := bdFile{c.name, v.Name, data, bdWant(t, p, v, data, held)}
		if !strings.Contains(f.want.Err, unsetText(c.repeat)) {
			t.Errorf("%s: binwire gives %q, want %q", c.name, f.want.Err, unsetText(c.repeat))
		}
		if c.repeat {
			repeats++
		}
		files = append(files, f)
	}
	for _, many := range []struct{ name, pad string }{{"many short unset keys", ""}, {"many long unset keys", strings.Repeat("y", unsetLong)}} {
		data := unsetManyFile(t, b, many.pad)
		files = append(files, bdFile{many.name, v.Name, data, bdWant(t, p, v, data, held)})
	}
	if _, refused := bdCompare(t, bdRun(t, bins, dir, files), files); refused != len(files) || repeats == 0 {
		t.Errorf("%d of %d files refused, %d with a repeated key: every file must be refused, some for a repeat", refused, len(files), repeats)
	}
}
