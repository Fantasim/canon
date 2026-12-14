package cppgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

// dependentCase is one data file of dependentPackage's Event, in the value notation (binread_values_test.go), and the driver's line for it ("" for binwire.Verdict's refusal).
type dependentCase struct{ name, value, want string }

// dependentCases: each branch, a Never arm, a held discriminant, a list, a define key's value, each arm read by its tag (BINARY.md §4.11); and a define key the program's table lacks, `unknownValue` (CODEGEN.md §5.8; owed 112: binwire is given the define table as held).
var dependentCases = []dependentCase{
	{
		"ok1", `"active": false, "payload": {"$arm": "false", "v": "hello"}, "kind3": "a", "multi": {"$arm": "a", "v": "first"}, "et": {"param": "a"}, "deep": {"$arm": "a", "v": true}, "many": [{"$arm": "false", "v": "x"}, {"$arm": "false", "v": "y"}]`,
		"payload=false:hello multi=0:a:first deep=a:true many= false:x false:y",
	},
	{
		"ok2", `"active": true, "payload": {"$arm": "true", "v": "despawn"}, "kind3": "b", "multi": {"$arm": "b", "v": "MI_B"}, "et": {"param": "c"}, "deep": {"$arm": "b", "v": 1.5}, "many": [{"$arm": "true", "v": "spawn"}]`,
		"payload=true:despawn multi=1:b:MI_B=9 deep=b:1.500000 many= true:spawn",
	},
	{
		"ok3", `"active": true, "payload": {"$arm": "true", "v": "spawn"}, "kind3": "c", "multi": {"$arm": "c", "v": 7}, "et": {"param": "e"}, "deep": {"$arm": "b", "v": 2}, "many": []`,
		"payload=true:spawn multi=2:c:7 deep=b:2.000000 many=",
	},
	{
		"ok4", `"active": false, "payload": {"$arm": "false", "v": ""}, "kind3": "e", "multi": {"$arm": "c", "v": -3}, "et": {"param": "d"}, "deep": {"$arm": "b", "v": 0.25}, "many": []`,
		"payload=false: multi=2:c:-3 deep=b:0.250000 many=",
	},
	{
		"neverwritten", `"active": false, "payload": {"$arm": "false", "v": "p"}, "kind3": "d", "multi": null, "et": {"param": "a"}, "deep": {"$arm": "a", "v": false}, "many": []`,
		"payload=false:p multi=none deep=a:false many=",
	},
	{"baddefine", `"active": true, "payload": {"$arm": "true", "v": "spawn"}, "kind3": "b", "multi": {"$arm": "b", "v": "MI_Z"}, "et": {"param": "a"}, "deep": {"$arm": "a", "v": true}, "many": []`, ""},
}

// dependentHeld holds the package's define table as binwire.Verdict's held set, its keys the program's names: the C++ reader looks a define key up (CODEGEN.md §5.8, ruling c of log-2026-12-08).
var dependentHeld = binwire.Held{"demo.monsters": {"MI_A": true, "MI_B": true}}

// CODEGEN.md §5.6, §5.9, §7.6; BINARY.md §4.11, §6.3: dependent fields read by the binary reader from binwire's file, each arm by its tag; a Never arm holds none; a define key the program lacks is refused with binwire.Verdict's text.
func TestDependentValueCompilesAndRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := dependentPackage()
	writeTree(t, dir, generate(t, p), "dependent_main.cpp")
	data := filepath.Join(dir, "data")
	var want strings.Builder
	for _, c := range dependentCases {
		file := bvFile(t, p, p.Values[0], "{"+c.value+"}")
		writeBytes(t, filepath.Join(data, c.name+binExt), file)
		got := c.want
		if got == "" {
			got = "error " + bvVerdict(t, p, p.Values[0], file, binwire.Reader{Label: c.name + binExt, Held: dependentHeld})
		}
		fmt.Fprintf(&want, "%s: %s\n", c.name, got)
	}
	for _, out := range buildAndRun(t, dir, []string{"main.cpp", "demo.gen.cpp"}, data) {
		if out != want.String() {
			t.Errorf("got:\n%s\nwant:\n%s", out, want.String())
		}
	}
}
