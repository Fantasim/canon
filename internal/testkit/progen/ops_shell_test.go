package progen_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/progen"
)

const (
	shellEnvOut  = "zzshell.env"
	shellBashOut = "zzshell.sh"
	shellLineLen = 65536 // past SHELL.md SH-24's 65,535-byte line limit on its own
	shellListLen = 2000  // elements of one list of W8032's file
	shellLists   = 51    // lists: 51 * 2,000 elements is past SH-25's 100,000
)

// shellValue is one SH-25 refusal: a public declaration whose value an emit of the target kind cannot write.
type shellValue struct {
	rule   string // the owning rule, quoted in the operator
	target string // the emit's target word
	before string // the declaration up to its name
	name   string // the declaration's name, where the finding is
	after  string // the rest of the declaration
}

// shellValues are SHELL.md SH-23 and SH-25's value refusals, one operator each (E8156 nul, emptyKey, envChar, envEnd, envLine).
func shellValues() []shellValue {
	return []shellValue{
		{"SHELL.md SH-25 (nul)", kindBash, "/// Nul.\nconst ", "ZZ_NUL", ` = "a\u{0}b"`},
		{"SHELL.md SH-25 (emptyKey)", kindBash, "/// Keys.\n@menu(items)\nlet ", "zzKeys", `: {String: Int} = { "": 1 }`},
		{"SHELL.md SH-23 (envChar)", kindEnv, "/// Dollar.\nconst ", "ZZ_DOLLAR", ` = "a$b"`},
		{"SHELL.md SH-23 (envEnd)", kindEnv, "/// Space.\nconst ", "ZZ_SPACE", ` = "a "`},
		{"SHELL.md SH-24 (envLine)", kindEnv, "/// Long.\nconst ", "ZZ_LONG", fmt.Sprintf(" = %q", strings.Repeat("z", shellLineLen))},
	}
}

// SHELL.md SH-23, SH-24, SH-25 (E8156, W8032): each shell operator has a site in the examples and its mutant reports its code there and nothing else.
func TestShellOperators(t *testing.T) {
	t.Parallel()
	c := examples(t)
	for i, o := range shellOperators() {
		t.Run(fmt.Sprintf("%s_%d", o.code, i), func(t *testing.T) {
			t.Parallel()
			if everySite(t, c, o, nil) == 0 {
				t.Fatalf("%s: no site in the examples", o.name())
			}
		})
	}
}

// shellOut is the file an emit of the target kind writes in the mutants.
func shellOut(target string) string {
	if target == kindBash {
		return shellBashOut
	}
	return shellEnvOut
}

// shellOperators are the operators of the shell targets (SHELL.md §8): E8156 at the refused declaration, W8032 at the bash word.
func shellOperators() []operator {
	var out []operator
	for _, v := range shellValues() {
		out = append(out, op(diag.E8156.Def().Code, v.rule, withShellEmit(v)))
	}
	return append(out, op(diag.W8032.Def().Code, "SHELL.md SH-25 (past 100,000 array elements)", manyElements))
}

// withShellEmit appends the declaration and an emit of its target kind listing only it, in a source package with neither a bash or env emit (SH-01) nor a data mode.
func withShellEmit(v shellValue) func(target) []progen.Site {
	return func(tg target) []progen.Site {
		if !isSource(tg) || dataMode(tg) || hasShellEmit(tg) || len(v.after) > shellLineLen && hasCEmit(tg) {
			return nil
		}
		emit := fmt.Sprintf("\n\nemit %s { out: %q, values: [%s] }", v.target, shellOut(v.target), v.name)
		return []progen.Site{appendDecl(tg, v.before, v.name, v.after+emit)}
	}
}

// hasCEmit tells a package with an emit c: a constant past the shell line limit is also E8019 CLongString there (DECISIONS 749), so the envLine operator plants it only where no C emit exists.
func hasCEmit(tg target) bool {
	return slices.ContainsFunc(peers(tg), func(p target) bool { return len(emitsOf(p, kindC)) > 0 })
}

// hasShellEmit tells a package with an emit bash or env, of which it has at most one each (SHELL.md SH-01).
func hasShellEmit(tg target) bool {
	for _, p := range peers(tg) {
		if len(emitsOf(p, kindBash)) > 0 || len(emitsOf(p, kindEnv)) > 0 {
			return true
		}
	}
	return false
}

// manyElements writes a record of shellLists lists and a let of it, each list of shellListLen zeros, to a bash emit: W8032 at the target word (SHELL.md SH-25, DECISIONS 705).
func manyElements(tg target) []progen.Site {
	if !isSource(tg) || dataMode(tg) || hasShellEmit(tg) {
		return nil
	}
	var rec, use []string
	for i := range shellLists {
		rec = append(rec, fmt.Sprintf("  /// A list.\n  f%d: [Int]\n", i))
		use = append(use, fmt.Sprintf("f%d: ZZ_L", i))
	}
	before := "/// Many lists.\nrecord ZzLists {\n" + strings.Join(rec, "") + "}\n\n" +
		"/// One list.\nconst ZZ_L = [" + strings.TrimSuffix(strings.Repeat("0, ", shellListLen), ", ") + "]\n\n" +
		"/// The lists.\n@menu(items)\nlet zzBig: ZzLists = { " + strings.Join(use, ", ") + " }\n\nemit "
	return []progen.Site{appendDecl(tg, before, kindBash, fmt.Sprintf(" { out: %q, values: [zzBig] }", shellBashOut))}
}
