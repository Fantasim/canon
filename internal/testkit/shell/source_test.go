package shell_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/shell"
)

// scalar and array build the Vars a case expects.
func scalar(v string) shell.Var { return shell.Var{Kind: shell.KindScalar, Value: v} }

func array(kind shell.Kind, kv ...string) shell.Var {
	v := shell.Var{Kind: kind}
	for i := 0; i < len(kv); i += 2 {
		v.Elems = append(v.Elems, shell.Elem{Key: kv[i], Value: kv[i+1]})
	}
	return v
}

// sourced writes content to a file of the test's temporary directory and sources it in tool.
func sourced(t *testing.T, tool shell.Tool, content string) shell.Result {
	t.Helper()
	file := filepath.Join(t.TempDir(), "config.sh")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return shell.Source(t, tool, file)
}

type sourceCase struct {
	name, rule, file string
	want             map[string]shell.Var
}

// posixCases are files that hold no array (SH-21): every shell sources them.
var posixCases = []sourceCase{
	{"quoted scalars", "SH-19", "A='x'\nE=''\nQ='it'\\''s'\nN=-1.5e+3\nB=true\n", map[string]shell.Var{
		"A": scalar("x"), "E": scalar(""), "Q": scalar("it's"), "N": scalar("-1.5e+3"), "B": scalar("true"),
	}},
	{"line breaks and controls inside quotes", "SH-19", "A='a\nb'\nC='a\rb\t\x01\x01\x7f'\n", map[string]shell.Var{
		"A": scalar("a\nb"), "C": scalar("a\rb\t\x01\x01\x7f"),
	}},
	{"hostile text is data", "SH-22", "H='$HOME `id` ; touch x \\ \"q\" !! $(id) <(id) ${IFS}'\n", map[string]shell.Var{
		"H": scalar("$HOME `id` ; touch x \\ \"q\" !! $(id) <(id) ${IFS}"),
	}},
	{"unset leaves no variable", "SH-07", "U='x'\nunset U\nV='y'\n", map[string]shell.Var{"V": scalar("y")}},
	{"sourced twice", "SH-07", "C=\"${C-}x\"\n", map[string]shell.Var{"C": scalar("xx")}},
	{"a name that already exists is defined", "SH-22", "PATH='/nowhere'\nIFS='x'\n", map[string]shell.Var{
		"PATH": scalar("/nowhere"), "IFS": scalar("x"),
	}},
}

// bashCases are files with arrays (SH-20): bash only.
var bashCases = []sourceCase{
	{"indexed array", "SH-20", "unset L\ndeclare -ga L=()\nL[0]='a'\nL[1]='b c'\nL_LEN=2\n", map[string]shell.Var{
		"L": array(shell.KindIndexed, "0", "a", "1", "b c"), "L_LEN": scalar("2"),
	}},
	{"associative array", "SH-20", "unset M\ndeclare -gA M=()\nM['k1']='v1'\nM['a b']='x'\nM['q'\\''s']='$x'\n", map[string]shell.Var{
		"M": array(shell.KindAssoc, "a b", "x", "k1", "v1", "q's", "$x"),
	}},
	{"subscripts a shell reads specially", "SH-20", "unset M\ndeclare -gA M=()\nM['@']='a'\nM['*']='b'\nM[']']='c'\nM['$(id)']='d'\nM[' ']='e'\n", map[string]shell.Var{
		"M": array(shell.KindAssoc, " ", "e", "$(id)", "d", "*", "b", "@", "a", "]", "c"),
	}},
	{"empty arrays", "SH-20", "unset L M\ndeclare -ga L=()\ndeclare -gA M=()\n", map[string]shell.Var{
		"L": array(shell.KindIndexed), "M": array(shell.KindAssoc),
	}},
	{"bytes 0x01 before 0x01 and 0x7f survive element assignment", "SH-20",
		"unset L\ndeclare -ga L=()\nL[0]='\x01\x01\x7f'\ndeclare -gA M=()\nM['\x01\x01']='\x01\x7f'\n", map[string]shell.Var{
			"L": array(shell.KindIndexed, "0", "\x01\x01\x7f"), "M": array(shell.KindAssoc, "\x01\x01", "\x01\x7f"),
		}},
	{"array sourced twice, stale elements dropped", "SH-20", "unset L\ndeclare -ga L=()\nL[0]='a'\nS+='x'\n", map[string]shell.Var{
		"L": array(shell.KindIndexed, "0", "a"), "S": scalar("xx"),
	}},
	{"a scalar beside arrays", "SH-07", "X='1'\nunset L\ndeclare -ga L=()\nL[0]='z'\nY=2\n", map[string]shell.Var{
		"X": scalar("1"), "L": array(shell.KindIndexed, "0", "z"), "Y": scalar("2"),
	}},
}

// run sources every case in tool, comparing the bytes of each variable and the set of names.
func run(t *testing.T, tool shell.Tool, cases []sourceCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got := sourced(t, tool, tt.file)
			if len(got.Names) != len(tt.want) {
				t.Errorf("%s: names %v, want %d of them", tt.rule, got.Names, len(tt.want))
			}
			for name, want := range tt.want {
				if fmt.Sprintf("%q", got.Vars[name]) != fmt.Sprintf("%q", want) {
					t.Errorf("%s: %s = %q, want %q", tt.rule, name, got.Vars[name], want)
				}
			}
		})
	}
}

// SHELL.md SH-19, SH-21, SH-22: a file without arrays reads alike in bash, dash and busybox.
func TestSourcePOSIX(t *testing.T) {
	tl := shell.Find(t)
	for _, tool := range []shell.Tool{tl.Bash, tl.Dash, tl.Busybox} {
		t.Run(tool.Name, func(t *testing.T) { run(t, tool.OrSkip(t), posixCases) })
	}
}

// SHELL.md SH-07, SH-20: arrays are read element by element, sourced twice inside a function.
func TestSourceBashArrays(t *testing.T) { run(t, shell.Find(t).Bash, bashCases) }

// SHELL.md SH-22: a file that redirects writes in the directory Source gives the shell, never in the test's own.
func TestSourceRunsElsewhere(t *testing.T) {
	tl := shell.Find(t)
	const written = "source_wrote_this"
	for _, tool := range []shell.Tool{tl.Bash, tl.Dash, tl.Busybox} {
		t.Run(tool.Name, func(t *testing.T) {
			got := sourced(t, tool.OrSkip(t), ": > "+written+"\ntest -f "+written+" && A='1'\n")
			if v := got.Vars["A"]; v.Value != "1" {
				t.Errorf("the file did not write: names %v", got.Names)
			}
			if _, err := os.Stat(written); err == nil {
				_ = os.Remove(written)
				t.Errorf("%s wrote %s in the package's directory", tool.Name, written)
			}
		})
	}
}

// SHELL.md SH-22, SH-07: the names a file defined are exactly the set returned, and Stream holds
// their bytes in name order.
func TestSourceStream(t *testing.T) {
	got := sourced(t, shell.Find(t).Bash, "B='2'\nA='1'\nunset L\ndeclare -ga L=()\nL[0]='z'\n")
	want := "A\x00s\x001\x00B\x00s\x002\x00L\x00a\x001\x000\x00z\x00"
	if string(got.Stream()) != want {
		t.Errorf("Stream() = %q, want %q", got.Stream(), want)
	}
	if fmt.Sprint(got.Names) != "[A B L]" {
		t.Errorf("Names = %v", got.Names)
	}
}
