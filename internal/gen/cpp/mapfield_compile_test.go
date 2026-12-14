package cppgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

// mapFieldOrder is Board's fields and stored results; mapRow fills each one a case does not give with an empty map.
var mapFieldOrder = []string{"power", "names", "levels", "groups", "slots", "ranks", "tones", "byLit", "moods", "small", "byBoard", "byNode", "deep", "rankSlots", "elemSlots", "$totals", "$byBoardTotals", "$perTone"}

// mapRow is a board's entry in the value notation (binread_values_test.go): its id, then every member of mapFieldOrder, `{}` unless a case gives it as a name, value pair.
func mapRow(id string, pairs ...string) string {
	given := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		given[pairs[i]] = pairs[i+1]
	}
	var b strings.Builder
	fmt.Fprintf(&b, `%q: {"$id": %q`, id, id)
	for _, f := range mapFieldOrder {
		v, ok := given[f]
		if !ok {
			v = "{}"
			if f == "$perTone" {
				v = `{"plain": {}, "series_1": {}}`
			}
		}
		fmt.Fprintf(&b, `, %q: %s`, f, v)
	}
	if v, ok := given["extra"]; ok {
		fmt.Fprintf(&b, `, "extra": %s`, v)
	}
	return b.String() + "}"
}

// mapCases: a map in file order (water before fire, 10 before -3), its keys of every kind (an integer, an enum, an enum with codes, a String, a literal union, a ref), list, record and map values, a stored fn's map, an empty map and an absent optional one, in the value notation; and the refusals at the place they occur, a ref key or a ref in a value naming no row (`noEntry`) and a repeated key (`keyRepeat`), whose texts are binwire.Verdict's (BINARY.md §4.8, §6.3). The JSON key-shape cases went with the JSON loader (ADR-0028 §6.13).
var mapCases = []tableFileCase{
	{
		"good", mapRow("b1", "power", `{"water": 2, "fire": 5}`, "names", `{"z": "Z", "a": "A"}`, "levels", `{"10": "ten", "-3": "minus", "2": "two"}`,
			"groups", `{"b": [1, 2], "a": []}`, "slots", `{"y": {"n": 1, "home": "b2"}, "x": {"n": 2, "home": "b1"}}`, "extra", `{"k": 7}`,
			"ranks", `{"high": 1, "low": 2}`, "tones", `{"series_1": 3, "all": 4, "plain": 5}`, "byLit", `{"all": {"n": 5, "home": "b2"}}`, "moods", `{"a": "all", "b": "series_1"}`, "small", `{"-5": "m", "7": "p"}`,
			"byBoard", `{"b2": 1, "b1": 2}`, "byNode", `{"-2": "x", "5": "y"}`, "deep", `{"q": {"9": "n", "1": "o"}, "p": {}}`,
			"rankSlots", `{"high": {"n": 3, "home": "b1"}}`, "elemSlots", `{"water": {"n": 4, "home": "b2"}}`, "$totals", `{"z": 1, "a": 2}`, "$byBoardTotals", `{"b2": 7, "b1": 8}`, "$perTone", `{"plain": {"b1": 1}, "series_1": {"b2": 2, "b1": 3}}`) + ", " + mapRow("b2"),
		"b1[power=water=2,fire=5 names=z=Z,a=A levels=10=ten,-3=minus,2=two groups=b=[1,2],a=[] slots=y:1->b2,x:2->b1 extra=k=7 ranks=200=1,1=2 tones=series-1=3,all=4,plain=5 byLit=all:5->b2 moods=a=all,b=series-1 small=-5=m,7=p byBoard=b2=1,b1=2 byNode=-2=x,5=y deep=q=[9=n,1=o],p=[] rankSlots=200:3->b1 elemSlots=water:4->b2 totals=z=1,a=2 byBoardTotals=b2=7,b1=8 perTone=plain:b1=1;series-1:b2=2,b1=3] " +
			"b2[power= names= levels= groups= slots= extra=none ranks= tones= byLit= moods= small= byBoard= byNode= deep= rankSlots= elemSlots= totals= byBoardTotals= perTone=plain:;series-1:]",
	},
	{"resultkey", mapRow("b1", "$byBoardTotals", `{"zz": 1}`), ""},
	{"litnohome", mapRow("b1", "byLit", `{"all": {"n": 1, "home": "zz"}}`), ""},
	{"pertone", mapRow("b1", "$perTone", `{"plain": {}, "series_1": {"zz": 1}}`), ""},
	{"boardkey", mapRow("b1", "byBoard", `{"zz": 1}`), ""},
	{"dup", mapRow("b1", "power", `{"fire": 1, "fire": 2}`), ""},
	{"nohome", mapRow("b1", "slots", `{"s": {"n": 1, "home": "nowhere"}}`), ""},
	{"ranknohome", mapRow("b1", "rankSlots", `{"high": {"n": 1, "home": "nowhere"}}`), ""},
	{"elemnohome", mapRow("b1", "elemSlots", `{"water": {"n": 1, "home": "nowhere"}}`), ""},
	{"emptyboardkey", mapRow("b1", "byBoard", `{"": 1}`), ""},
}

// CODEGEN.md §5.9, §5.8, BINARY.md §4.8, §6.3, DECISIONS 312: a binary reader compiles and reads map fields in file order, from binwire's file, and refuses a ref naming no row and a repeated key with binwire.Verdict's text.
func TestMapFieldDataCompilesAndRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := mapsPackage()
	writeTree(t, dir, generate(t, p), "maps_main.cpp")
	v := bvValue(t, p, "boards")
	args := []string{dir}
	var want strings.Builder
	for _, c := range mapCases {
		name := c.name + binExt
		file := bvFile(t, p, v, "{"+c.body+"}")
		writeBytes(t, filepath.Join(dir, name), file)
		args = append(args, name)
		got := c.want
		if got == "" {
			got = "error " + bvVerdict(t, p, v, file, binwire.Reader{Label: name})
		}
		fmt.Fprintf(&want, "%s: %s\n", name, got)
	}
	for _, out := range buildAndRun(t, dir, []string{"main.cpp", "maps.gen.cpp"}, args...) {
		if out != want.String() {
			t.Errorf("got:\n%s\nwant:\n%s", out, want.String())
		}
	}
}
