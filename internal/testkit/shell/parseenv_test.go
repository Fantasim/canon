package shell_test

import (
	"fmt"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/shell"
)

// SHELL.md SH-23: node's util.parseEnv reads each of the 310 values of rule B as the same bytes.
func TestParseEnvRuleBValues(t *testing.T) {
	node := shell.Find(t).Node
	values := ruleBValues(t)
	var file []byte
	file = append(file, markerLine...)
	for i, v := range values {
		file = fmt.Appendf(file, p1vFmt+"=%s\n", i, v)
	}
	got := shell.ParseEnv(t, node, file)[0]
	if len(got) != len(values) {
		t.Fatalf("%d variables, want %d", len(got), len(values))
	}
	for i, v := range values {
		if got[fmt.Sprintf(p1vFmt, i)] != v {
			t.Errorf("value %d reads %.30q, want %.30q", i, got[fmt.Sprintf(p1vFmt, i)], v)
		}
	}
}

// SHELL.md SH-23: each value read alone, after the marker line, and several files in one run.
func TestParseEnvIsolated(t *testing.T) {
	node := shell.Find(t).Node
	values := ruleBValues(t)
	files := make([][]byte, len(values))
	for i, v := range values {
		files[i] = []byte(markerLine + p1vName + "=" + v + "\n")
	}
	for i, got := range shell.ParseEnv(t, node, files...) {
		if len(got) != 1 || got[p1vName] != values[i] {
			t.Errorf("value %d reads %v", i, got)
		}
	}
}

// SHELL.md SH-23: ParseEnv returns one map per file, an empty file an empty map.
func TestParseEnv(t *testing.T) {
	node := shell.Find(t).Node
	got := shell.ParseEnv(t, node, []byte(""), []byte(markerLine+"A=b=c\nD=\n"), []byte("E=☃\n"))
	want := "[map[] map[A:b=c D:] map[E:☃]]"
	if fmt.Sprint(got) != want {
		t.Errorf("ParseEnv = %v, want %v", got, want)
	}
}
