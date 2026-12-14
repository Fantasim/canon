package ir_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const (
	cppRunForeign = "testdata/e2e/cpprun/foreign_keys.txtar"
	// foreignData is the binary data file dt's bin emit writes, under the build's directory.
	foreignData = "dt/out/offer.cbin"
	// foreignOffer is an Offer whose every key names a shelf or is the literal, and foreignShown how the probe prints it.
	foreignOffer = `{"s": "a", "u": "x", "uo": "b", "ul": ["a", "x"], "uk": {"a": 1, "x": 2}, "os": [null, "b"], "ou": [null, "x", "a"], "mv": {"m": "a"}, "mk": {"b": 3}, "nl": [["a"], []], "pl": ["b"]}`
	foreignShown = "s=a u=x uo=b ul=[a,x] uk={a=1,x=2} os=[none,b] ou=[none,x,a] mv={m=a} mk={b=3} nl=[[a],[]] pl=[b]"
	// foreignUnions are foreignOffer's unions each naming no shelf, which a types reader reads unchecked, and foreignUnionsShown how the probe prints them.
	foreignUnions      = `{"s": "a", "u": "zz", "uo": "zz", "ul": ["zz"], "uk": {"zz": 1}, "os": [], "ou": ["zz"], "mv": {}, "mk": {}, "nl": [], "pl": []}`
	foreignUnionsShown = "s=a u=zz uo=zz ul=[zz] uk={zz=1} os=[] ou=[zz] mv={} mk={} nl=[] pl=[]"
)

// foreignKeyCase is foreignOffer with one position naming no shelf: from → to in a types file, where its error names it at, and path in a binary data file (cbinEdit), whose refusal names site.
type foreignKeyCase struct {
	name, from, to, at, path, site string
	union                          bool // a union's key, which a types reader reads unchecked (CODEGEN.md §5.13)
}

// foreignKeyCases: every position of CODEGEN.md §2.8's Refs, plain refs and unions (DECISIONS 387), optional elements included (log-2026-10-20); site is BINARY.md §6.5's.
var foreignKeyCases = []foreignKeyCase{
	{"s", `"s": "a"`, `"s": "zz"`, "s", "s", "s", false},
	{"u", `"u": "x"`, `"u": "zz"`, "u", "u", "u", true},
	{"uo", `"uo": "b"`, `"uo": "zz"`, "uo", "uo", "uo", true},
	{"ul", `"ul": ["a", "x"]`, `"ul": ["a", "zz"]`, "ul[1]", "ul[1]", "ul[]", true},
	{"uk", `"uk": {"a": 1`, `"uk": {"zz": 1`, "uk.zz", "uk<a>", "uk{key}", true},
	{"os", `"os": [null, "b"]`, `"os": [null, "zz"]`, "os[1]", "os[1]", "os[]", false},
	{"ou", `"ou": [null, "x", "a"]`, `"ou": [null, "x", "zz"]`, "ou[2]", "ou[2]", "ou[]", true},
	{"mv", `"mv": {"m": "a"}`, `"mv": {"m": "zz"}`, "mv.m", "mv.m", "mv{value}", false},
	{"mk", `"mk": {"b": 3}`, `"mk": {"zz": 3}`, "mk.zz", "mk<b>", "mk{key}", false},
	{"nl", `"nl": [["a"], []]`, `"nl": [[], ["zz"]]`, "nl[1][0]", "nl[0][0]", "nl[][]", false},
	{"pl", `"pl": ["b"]`, `"pl": ["zz"]`, "pl[0]", "pl[0]", "pl[]", false},
}

// foreignSite is the site of a foreign Offer's field in a refusal: lib's record, qualified (BINARY.md §6.5); foreignZZ the key naming no shelf as a binary file writes it, its length then its bytes (BINARY.md §4.4).
const (
	foreignSite = "lib.Offer."
	foreignZZ   = "\x02zz"
)

// TestCppForeignKeysRun is CODEGEN.md §2.8 (Refs) and DECISIONS 387 compiled and run: a types reader of another package's class refuses a plain ref naming no entry of the owner's keyed list in every position, with the text `no entry <key>`, and reads a union's key unchecked; its data reader reads a binwire-written file and refuses a key naming no shelf in every position, a union's included, with `noEntry` as it is read (CODEGEN.md §5.9: beyond binwire.Verdict, which holds no keyed list and accepts each file).
func TestCppForeignKeysRun(t *testing.T) {
	t.Parallel()
	cppRunCheck(t, cppRunForeign, func(dir string) []cppRunFile {
		p, v := cppRunValue(t, dir, "dt", "offer")
		files := []cppRunFile{
			{name: "data:../" + foreignData, want: foreignShown},
			{name: "book.json", body: `{"offer": ` + foreignOffer + "}", want: "decode " + foreignShown + " | parse " + foreignShown},
			{name: "unions.json", body: `{"offer": ` + foreignUnions + "}", want: "decode " + foreignUnionsShown + " | parse " + foreignUnionsShown},
		}
		for _, c := range foreignKeyCases {
			name := c.name + cbinExt
			file, refusal := cppRunRekeyed(t, p, v, cbinEdit{name: name, path: c.path})
			if refusal != "" || strings.Count(string(file), foreignZZ) != 1 {
				t.Fatalf("%s: binwire refuses it (%q), or zz is not once in it", name, refusal)
			}
			want := "error " + diag.E8154.TextNoEntry(name, int64(strings.Index(string(file), foreignZZ)), foreignSite+c.site, "zz")
			files = append(files, cppRunFile{name: name, body: string(file), quiet: true}, cppRunFile{name: "data:" + name, want: want})
			if !c.union {
				offer := strings.Replace(foreignOffer, c.from, c.to, 1)
				want := "error Book: $.offer." + c.at + ": no entry zz"
				files = append(files, cppRunFile{name: "t_" + c.name + ".json", body: `{"offer": ` + offer + "}", want: "decode " + want + " | parse " + want})
			}
		}
		return files
	})
}
