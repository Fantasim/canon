package ir

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/testkit/shell"
)

const (
	shellDoc         = "../../spec/SHELL.md"
	reservedHead     = "The list is data, sorted:"
	reservedPrefixes = "and every name starting with "
	reservedEnvHead  = "process executes are refused: "
	reservedEnvTail  = "(`LD_PRELOAD`"
)

// reBacktickWord is a name SHELL.md writes in backticks.
var reBacktickWord = regexp.MustCompile("`([A-Z_][A-Z0-9_]*)`")

// sh17Section is the text of SHELL.md from head to the next occurrence of tail.
func sh17Section(t *testing.T, head, tail string) string {
	t.Helper()
	data, err := os.ReadFile(shellDoc)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(data), head)
	section, _, closed := strings.Cut(rest, tail)
	if !ok || !closed {
		t.Fatalf("%s: no %q ... %q", shellDoc, head, tail)
	}
	return section
}

// SHELL.md SH-17: the bash list of ir's data is the document's, names then prefixes, each sorted bytewise; the env list is PATH and the loaders' prefixes.
func TestShellReservedIsSHELLmd(t *testing.T) {
	names := strings.Fields(strings.Trim(sh17Section(t, reservedHead, reservedPrefixes), "` \n"))
	var prefixes []string
	for _, m := range reBacktickWord.FindAllStringSubmatch(sh17Section(t, reservedPrefixes, ". Sources:"), -1) {
		prefixes = append(prefixes, m[1])
	}
	want := slices.Concat(names, prefixes)
	if got := shellReservedNames()[TargetBash]; !slices.Equal(got, want) {
		t.Errorf("bash list:\n%v\nwant SHELL.md's\n%v", got, want)
	}
	if !slices.IsSorted(names) || !slices.IsSorted(prefixes) || len(names) == 0 || len(prefixes) == 0 {
		t.Errorf("SH-17's bash names and prefixes must each be sorted bytewise: %v %v", names, prefixes)
	}
	var env []string
	for _, m := range reBacktickWord.FindAllStringSubmatch(sh17Section(t, reservedEnvHead, reservedEnvTail), -1) {
		env = append(env, m[1])
	}
	if got := shellReservedNames()[TargetEnv]; !slices.Equal(got, env) || len(env) == 0 {
		t.Errorf("env list %v, want SHELL.md's %v", got, env)
	}
}

// reShellNameable is a name a bash file can write: SH-03's prefix rule, which U's words, digits and _ extend (SH-14).
var reShellNameable = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// SHELL.md SH-17: every variable bash 5's compgen -v prints under env -i that a bash file could write is reserved; skipped without bash, failed under CANON_REQUIRE_SHELL.
func TestShellReservedCoversBash(t *testing.T) {
	tools := shell.Find(t)
	cmd := &exec.Cmd{Path: tools.Bash.Path, Args: []string{tools.Bash.Path, "-c", "compgen -v"}, Env: []string{}}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, name := range strings.Fields(string(out)) {
		if !reShellNameable.MatchString(name) {
			continue
		}
		n++
		if !shellReserved(TargetBash, name) {
			t.Errorf("bash %s sets %s, which SH-17's list does not reserve", tools.Bash.Version, name)
		}
	}
	if n == 0 {
		t.Fatalf("compgen -v printed no upper-case name:\n%s", out)
	}
	t.Logf("bash %s: %d names compared", tools.Bash.Version, n)
}

// SHELL.md SH-17: env reserves only what changes the process run, so a name bash reserves is free there.
func TestShellReservedPerTarget(t *testing.T) {
	for _, c := range []struct {
		name      string
		bash, env bool
	}{
		{"PATH", true, true}, {"LD_PRELOAD", true, true}, {"DYLD_INSERT_LIBRARIES", true, true},
		{"HOME", true, false}, {"TZ", true, false}, {"BASH_ANYTHING", true, false}, {"PORT", false, false},
	} {
		if got := shellReserved(TargetBash, c.name); got != c.bash {
			t.Errorf("bash reserves %s: %v, want %v", c.name, got, c.bash)
		}
		if got := shellReserved(TargetEnv, c.name); got != c.env {
			t.Errorf("env reserves %s: %v, want %v", c.name, got, c.env)
		}
	}
}

// ADR-0029 §4.2: every word check accepts as an emit target is a word of stage E, and every one but view has its emit rules (build judges a view emit with the view model, internal/build check.go), so a new word is never left unjudged.
func TestEveryTargetWordJudged(t *testing.T) {
	words := []string{check.TargetGo, check.TargetCpp, check.TargetTS, check.TargetJSON, check.TargetView, check.TargetText, check.TargetBin, check.TargetBash, check.TargetEnv, check.TargetC}
	for _, word := range words {
		target, known := wordIndex[Target](targetWords[:], word)
		switch {
		case !known:
			t.Errorf("emit %s: stage E has no target of that word", word)
		case target != TargetView && len(emitRules[target]) == 0:
			t.Errorf("emit %s: stage E has no rule for it", word)
		}
	}
	if len(words) != len(targetWords) {
		t.Errorf("stage E has %d target words, the test names %d", len(targetWords), len(words))
	}
}
