package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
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

// CLI.md §3.4, DECISIONS 721: the report prints its groups in the order go, cpp, c, ts, whatever the order of the outputs.
func TestBuildTextGroupOrder(t *testing.T) {
	outputs := []canon.Output{
		{Path: "@out/a.ts", Target: canon.TargetTS, Package: "a", Status: canon.OutputWritten},
		{Path: "@out/a.c", Target: canon.TargetC, Package: "a", Status: canon.OutputWritten},
		{Path: "@out/a.hpp", Target: canon.TargetCpp, Package: "a", Status: canon.OutputWritten},
		{Path: "@out/a.go", Target: canon.TargetGo, Package: "a", Status: canon.OutputWritten},
	}
	want := "go:\n  @out/a.go\ncpp:\n  @out/a.hpp\nc:\n  @out/a.c\nts:\n  @out/a.ts\n"
	var out bytes.Buffer
	inv := &invocation{ctx: context.Background(), env: Env{Stdout: &out, Stderr: &bytes.Buffer{}}, opt: newOptions()}
	if err := inv.writeBuildText(outputs, nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != want {
		t.Errorf("got  %q\nwant %q", out.String(), want)
	}
}

// CLI.md §3.4, DECISIONS 721: the usage text and the bad-target error list the words in buildTargets' order.
func TestTargetWordsFollowBuildTargets(t *testing.T) {
	words := make([]string, 0, len(buildTargets))
	for _, target := range buildTargets {
		words = append(words, string(target))
	}
	last := len(words) - 1
	tests := []struct{ name, got, want string }{
		{"usage", usageTarget, "(" + strings.Join(words, ", ") + ")"},
		{"error", errBadTarget.Error(), "want " + strings.Join(words[:last], ", ") + " or " + words[last]},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(tc.got, tc.want) {
				t.Errorf("%q does not list %q", tc.got, tc.want)
			}
		})
	}
}
