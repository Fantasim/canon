package ir_test

import (
	"cmp"
	"testing"
)

const (
	cppRunUnions = "testdata/e2e/cpprun/ref_unions.txtar"
	// unionsData and unionsPaints are the binary data files ud's bin emit writes, under the build's directory.
	unionsData   = "ud/out/exchanges.cbin"
	unionsPaints = "ud/out/paints.cbin"
	// unionsRows and unionsPaintRows are the containers ub bakes and ud's bin emit writes, as the probe prints them.
	unionsRows = "give=b take=PENYA alias=PENYA all=[a,PENYA] counts={b=1,PENYA=2} maybe=[none,b,PENYA] refs=[b,none]; " +
		"give=PENYA take=none alias=a all=[] counts={} maybe=[] refs=[]"
	unionsPaintRows = "c=red p=GREEN ps=[red,none] by={GREEN=1,none=2}; c=GREEN p=none ps=[] by={}"
	unionsDataArg   = "data:"
	unionsPaintArg  = "paints:"
)

// unionDataCases: ud.exchanges' entry a with one position naming zz, a key no entry has: the ref arm, optional, through the alias, in a list, as a map key, in a list of optional unions or refs (log-2026-10-20).
var unionDataCases = []cbinEdit{
	{name: "give.cbin", path: "give"},
	{name: "take.cbin", path: "take"},
	{name: "alias.cbin", path: "alias"},
	{name: "all.cbin", path: "all[1]"},
	{name: "counts.cbin", path: "counts<b>"},
	{name: "maybe.cbin", path: "maybe[1]"},
	{name: "refs.cbin", path: "refs[0]"},
}

// unionTypesCases are types files: a types-mode decoder reads a key unchecked (CODEGEN.md §5.13).
var unionTypesCases = []mapCase{
	{"types.json", `{"give": "zz", "take": "a", "alias": "PENYA", "all": ["PENYA", "q"], "counts": {"z": 1, "PENYA": 2}, "maybe": ["zz", null], "refs": [null, "q"]}`,
		"give=zz take=a alias=PENYA all=[PENYA,q] counts={PENYA=2,z=1} maybe=[zz,none] refs=[none,q]",
		"give=zz take=a alias=PENYA all=[PENYA,q] counts={z=1,PENYA=2} maybe=[zz,none] refs=[none,q]"},
	{"kind.json", `{"give": 1, "alias": "a", "all": [], "counts": {}}`, "error Exchange: $.give: expected a string", ""},
	{"p_types.json", `{"c": "red", "p": "zz", "ps": ["q"], "by": {"x": 1, "none": 2}}`, "c=red p=zz ps=[q] by={none=2,x=1}", "c=red p=zz ps=[q] by={x=1,none=2}"},
}

// TestCppRefUnionsRun is DECISIONS 387 (CODEGEN.md §4.1, §5.8, §5.13) and BINARY.md §4.10, §6.3 compiled and run: a literal union over a ref is a std::string in baked, data and types mode; the data reader of a binwire-written file refuses a ref arm naming no entry of its own table as binwire.Verdict does, with its text; the types decoder reads it unchecked. A ref into ud.paints, keyed by an enum, is its member's ordinal in a binary file (BINARY.md §4.9) and every member has a row, so no binwire-written file names no paint: the JSON loader's FromWire cases went with it (ADR-0028 §6).
func TestCppRefUnionsRun(t *testing.T) {
	t.Parallel()
	cppRunCheck(t, cppRunUnions, func(dir string) []cppRunFile {
		files := []cppRunFile{
			{name: "baked", want: unionsRows + " || " + unionsPaintRows},
			{name: unionsDataArg + "../" + unionsData, want: unionsRows},
			{name: unionsPaintArg + "../" + unionsPaints, want: unionsPaintRows},
		}
		p, v := cppRunValue(t, dir, "ud", "exchanges")
		for _, c := range unionDataCases {
			file, refusal := cppRunRekeyed(t, p, v, c)
			if refusal == "" {
				t.Fatalf("%s: binwire.Verdict accepts a ref naming no exchange", c.name)
			}
			files = append(files, cppRunFile{name: c.name, body: string(file), quiet: true}, cppRunFile{name: unionsDataArg + c.name, want: "error " + refusal})
		}
		for _, c := range unionTypesCases {
			files = append(files, cppRunFile{name: c.name, body: c.body, want: "decode " + c.decode + " | parse " + cmp.Or(c.parse, c.decode)})
		}
		return files
	})
}
