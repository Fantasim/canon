package catalog

import (
	"errors"
	"os"
	"strings"
	"testing"
)

const (
	cRuntimeSource = "../../gen/c/runtime/canon_c_bin.c.txt"
	cRuntimeName   = "c/runtime/canon_c_bin.c.txt"
)

// realCRuntime is canon_c_bin.c's text as the generator embeds it.
func realCRuntime(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(cRuntimeSource)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// cEntry is the line of the text's CANON_BIN_TEXT entry for k<name>, its line break included.
func cEntry(t *testing.T, text, name string) string {
	t.Helper()
	_, rest, found := strings.Cut(text, "    CANON_BIN_TEXT(k"+name+", ")
	if !found {
		t.Fatalf("no entry k%s", name)
	}
	line, _, _ := strings.Cut(rest, "\n")
	return "    CANON_BIN_TEXT(k" + name + ", " + line + "\n"
}

// ERRORS.md §2.1: the C helper's CANON_BIN_TEXT entries are checked pair by pair and as a set (§1.6).
func TestCheckRuntimeBinaryCHelper(t *testing.T) {
	c := specWithFive(t)
	tpls := binTemplates(t, c)
	text := realCRuntime(t)
	if err := c.CheckRuntime(runtimeFS(cRuntimeName, text)); err != nil {
		t.Fatalf("the runtime as written: %v", err)
	}
	scratch, order := cEntry(t, text, "Scratch"), cEntry(t, text, "Order")
	planted := []struct{ name, old, new, want string }{
		{"wrong pair", order, strings.Replace(order, tpls["order"], tpls["keySort"], 1), "holds"},
		{"no template", order, strings.Replace(order, tpls["order"], "{file}: boom", 1), "boom"},
		{"joined literals", order, strings.Replace(order, `")`, `" "x")`, 1), "holds"},
		{"missing C-only variant", scratch, "", "misses E8154 of ERRORS.md §1.6: scratch"},
		{"missing variant", order, "", "misses E8154 of ERRORS.md §1.6: order"},
		{"TypeScript-only variant", order, order + "    CANON_BIN_TEXT(kHeadShort, \"" + tpls["headShort"] + "\") \\\n", "does not give it: headShort"},
		{"unknown name", order, order + "    CANON_BIN_TEXT(kNope, \"" + tpls["order"] + "\") \\\n", "holds"},
	}
	for _, p := range planted {
		t.Run(p.name, func(t *testing.T) {
			bad := strings.Replace(text, p.old, p.new, 1)
			if bad == text {
				t.Fatal("nothing was planted")
			}
			err := c.CheckRuntime(runtimeFS(cRuntimeName, bad))
			if !errors.Is(err, errRuntime) || !strings.Contains(err.Error(), p.want) {
				t.Errorf("got %v, want %v with %q", err, errRuntime, p.want)
			}
		})
	}
}

// ERRORS.md §2.1: a canon_bin_fail call holding a literal that is no E8154 template fails.
func TestCheckRuntimeBinaryCCall(t *testing.T) {
	c := specWithFive(t)
	err := c.CheckRuntime(runtimeFS(cRuntimeName, `bool f(void) { return canon_bin_fail(e, code, 0u, "boom", NULL, 0u); }`))
	if !errors.Is(err, errRuntime) {
		t.Errorf("got %v, want %v", err, errRuntime)
	}
}
