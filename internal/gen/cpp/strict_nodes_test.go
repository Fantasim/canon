package cppgen_test

import (
	"strconv"
	"strings"
	"testing"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

const (
	// strictNodesDriver prints, per read, the orders it recorded (testdata/main/strict_nodes_main.cpp).
	strictNodesDriver = "strict_nodes_main.cpp"
)

// strictNodeRead is one read of the driver: its kind, its text and the line it prints.
type strictNodeRead struct{ kind, text, want string }

// strictNodeReads are TestStrictCheckOrdersByNode's reads.
func strictNodeReads() []strictNodeRead {
	elems := make([]string, readerManyElements)
	var orders strings.Builder
	for i := range elems {
		elems[i] = readerUnsorted
		orders.WriteString(" /" + strconv.Itoa(i) + "=b,a")
	}
	return []strictNodeRead{
		{"check", "[" + strings.Join(elems, ", ") + "]", "check ok=1 taken=0:" + orders.String()},
		{"check", `[[{"d": 1, "c": 2}, {"d": 3, "c": 4}], [{"f": 5, "e": 6}]]`, "check ok=1 taken=0: /0/0=d,c /0/1=d,c /1/0=f,e"},
		{"check", `{"z": [{"y": 1, "x": 2}, {"y": 3, "x": 4}], "a": {"c": [{"q": 1, "p": 2}], "b": 1}}`,
			"check ok=1 taken=0: =z,a /a=c,b /a/c/0=q,p /z/0=y,x /z/1=y,x"},
		{"check", `{"a": {"b": 1, "c": 2}, "~/": {"y": 1, "x": 2}}`, "check ok=1 taken=0: /~0~1=y,x"},
		{"text", `{"z": 1, "a": 2, "b": 3}`, "text ok=1: =z,a,b"},
		{"text", `{"z": 1e400, "a": [{"y": 1, "x": 2}]}`, "text ok=1: =z,a /a/0=y,x"},
		{"text", `[` + readerUnsorted + `, [{"d": 1, "c": 2}]]`, "text ok=1: /0=b,a /1/0=d,c"},
		{"data", `{"rows": [{"y": 1, "x": 2}], "$schema": "s", "value": {"z": {"y": 1, "x": 2}}}`,
			"data ok=1: =rows,$schema,value /rows/0=y,x /value/z=y,x"},
		{"old", `{"b": {"d~/": {"f": 1, "e": 2}, "c": 3}, "a": [{"y": 1, "x": 2}]}`, "old ok=1" +
			" [keepOrders] /b/d~0~1=f,e /b=d~/,c /a/0=y,x =b,a" +
			" [anyRoot] /b/d~0~1=f,e /b=d~/,c /a/0=y,x =b,a" +
			" [doc] /b/d~0~1=f,e /b=d~/,c /a/0=y,x =b,a"},
	}
}

// CODEGEN.md §7.5, DECISIONS 548 (D-ORDERNODE): orders keyed by nodes a walk finds, re-keyed after the move; old pointers kept.
func TestStrictCheckOrdersByNode(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runtime := []ir.File{
		{Path: "canon_runtime.h", Content: []byte(cppruntime.Header)},
		{Path: "canon_runtime_json.h", Content: []byte(cppruntime.JSON)},
	}
	writeTree(t, dir, runtime, strictNodesDriver)
	var args, want []string
	for _, r := range strictNodeReads() {
		args = append(args, r.kind, r.text)
		want = append(want, r.want)
	}
	lines := strings.Join(want, "\n") + "\n"
	for i, out := range buildAndRun(t, dir, []string{"main.cpp"}, args...) {
		if out != lines {
			t.Errorf("build %d:\n%s\nwant\n%s", i, out, lines)
		}
	}
}
