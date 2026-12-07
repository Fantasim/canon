package cli

import (
	"encoding/json"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// DECISIONS 201: the JSON summary is check's (errors, warnings, packages, ms, truncated kept),
// followed by written and stale.
func TestBuildSummaryKeepsTruncated(t *testing.T) {
	check := &canon.CheckResult{Summary: canon.Summary{
		Errors: 1, Warnings: 2, Packages: 3,
		Truncated: []canon.Truncation{{Package: "a", Errors: 1, Warnings: 1}},
	}}
	data, err := json.Marshal(newBuildSummary(check, 4, 5))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"summary":{"errors":1,"warnings":2,"packages":3,"ms":0,"truncated":[{"package":"a","errors":1,"warnings":1}],"written":4,"stale":5}}`
	if string(data) != want {
		t.Errorf("got  %s\nwant %s", data, want)
	}
}

// CLI.md §3.4, DECISIONS 614: an output line carries sha256 after status, omitted when empty (a removal).
func TestOutputLineSHA256(t *testing.T) {
	tests := []struct {
		name string
		out  canon.Output
		want string
	}{
		{"written", canon.Output{Path: "@out/a.cbin", Target: canon.TargetBin, Package: "a", Status: canon.OutputWritten, SHA256: "ab"},
			`{"output":{"path":"@out/a.cbin","target":"bin","package":"a","status":"written","sha256":"ab"}}`},
		{"removal", canon.Output{Path: "@out/a.json", Target: canon.TargetJSON, Package: "a", Status: canon.OutputStale},
			`{"output":{"path":"@out/a.json","target":"json","package":"a","status":"stale"}}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(newOutputLine(tc.out))
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != tc.want {
				t.Errorf("got  %s\nwant %s", data, tc.want)
			}
		})
	}
}
