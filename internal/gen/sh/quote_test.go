package shgen

import (
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/shell"
)

// sentinelMark in a hostile string stands for the sentinel directory: a value that runs a command creates a file there (SH-22).
const sentinelMark = "@S@"

// shortLen is the most bytes of a string a failure prints.
const shortLen = 120

// shellSample is one in how many fuzz inputs the shells source (ADR-0029 §5.3's sample); the Go reader reads every one.
const shellSample = 64

// shellSpecial are the bytes a POSIX shell may read specially outside quotes; the Go reader refuses them unquoted.
const shellSpecial = "|&;<>()$`\"' \t\n*?[]#~=%{}!^"

// hostile is P1's fragment pool (ADR-0029 §5.2): quotes, escapes, expansions, commands, globs, every C0 control but U+0000, DEL, line breaks, Unicode white space and marks, legacy lead bytes, long text.
func hostile() []string {
	out := []string{
		"", "'", "''", "'\\''", "\"", "\\", "\\'", "'\\", "$HOME", "${IFS}", "$(touch @S@/a)", "`touch @S@/b`",
		"<(touch @S@/c)", "; touch @S@/d", "&& touch @S@/e", "| touch @S@/f", "> @S@/g", "$'\\x41'", "!", "!!", "^a^b", "*", "?",
		"[a]", "[a-z]", "~", "~root", "a:~/b", "{a,b}", "{1..3}", "#", "%s%n", "\x7f", "\r\n", "a\nb", "\n", "\xe2\x80\xa8", "\xe2\x80\xa9", "\xc2\xa0",
		"\xef\xbb\xbf", "\xe2\x80\xae", "\xc2\x85", "漢字", "\xf4\x8f\xbf\xbf", "\x1b[31mred\x1b[0m", "-e", "--",
		"declare -A x", "unset PATH", "IFS=x", "exit 1", "\x81'", "\x81\\", "\xff\xfe'", "it's", "a'b'c", "'; touch @S@/h; X='",
		"\"$(touch @S@/i)\"", "\\$x", "$(: > @S@/n)", "; : > @S@/m", "a b", "x=1",
		">(touch @S@/k)", "$((1+1))", "$[1+1]", "$@", "$*", "$#", "$?", "$!", "$-", "$_", "$0", "$\"x\"", "!$", "!-1", "~+", "2>&1", ">|", "[[", "return 1",
		"PATH=/", "\ntouch @S@/l\n", strings.Repeat("ab'", 30000),
	}
	for c := byte(1); c < ' '; c++ {
		out = append(out, string([]byte{'a', c, c, 'b'}))
	}
	return out
}

// quoter is a quoting under test: quote, or a mutant of it.
type quoter func(string) string

// readWord reads w as one POSIX shell word, false when it is not one or expands anything: single quotes keep every byte; a backslash outside them escapes the next; double quotes keep every byte but an escaped one, and refuse $ and `.
func readWord(w string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(w); {
		n, ok := readPart(w[i:], &b)
		if !ok {
			return "", false
		}
		i += n
	}
	return b.String(), true
}

// readPart reads the part of a word at the start of w into b and returns its length.
func readPart(w string, b *strings.Builder) (int, bool) {
	switch c := w[0]; {
	case c == '\'':
		end := strings.IndexByte(w[1:], '\'')
		if end < 0 {
			return 0, false
		}
		b.WriteString(w[1 : 1+end])
		return end + 2, true
	case c == '\\':
		if len(w) < 2 {
			return 0, false
		}
		if w[1] != '\n' {
			b.WriteByte(w[1])
		}
		return 2, true
	case c == '"':
		return readDouble(w, b)
	case strings.IndexByte(shellSpecial, c) >= 0:
		return 0, false
	}
	b.WriteByte(w[0])
	return 1, true
}

// readDouble reads the double-quoted part at the start of w into b and returns its length.
func readDouble(w string, b *strings.Builder) (int, bool) {
	for i := 1; i < len(w); i++ {
		switch c := w[i]; {
		case c == '"':
			return i + 1, true
		case c == '$' || c == '`':
			return 0, false
		case c == '\\' && i+1 < len(w) && strings.IndexByte("$`\"\\\n", w[i+1]) >= 0:
			i++
			if w[i] != '\n' {
				b.WriteByte(w[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return 0, false
}

// sourceProblems writes H<i>=q(values[i]) to a file, sources it in tool and returns what differs: a name not defined or holding other bytes, another name defined, a file in the sentinel directory.
func sourceProblems(t *testing.T, tool shell.Tool, q quoter, values []string, sentinel string) []string {
	t.Helper()
	var b strings.Builder
	for i, s := range values {
		b.WriteString("H" + strconv.Itoa(i) + "=" + q(s) + "\n")
	}
	file := filepath.Join(t.TempDir(), "q.sh")
	if err := os.WriteFile(file, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	res := shell.Source(t, tool, file)
	var probs []string
	for i, s := range values {
		name := "H" + strconv.Itoa(i)
		if v, ok := res.Vars[name]; !ok || v.Kind != shell.KindScalar || v.Value != s {
			probs = append(probs, tool.Name+": "+name+" = "+short(v.Value)+", want "+short(s))
		}
	}
	if len(res.Names) != len(values) {
		probs = append(probs, tool.Name+": names "+strings.Join(res.Names, " "))
	}
	if ran, _ := os.ReadDir(sentinel); len(ran) > 0 {
		probs = append(probs, tool.Name+": a value ran a command: "+ran[0].Name())
	}
	return probs
}

// short is s quoted, cut to its first shortLen bytes and its length when longer.
func short(s string) string {
	if len(s) > shortLen {
		return strconv.Quote(s[:shortLen]) + "… (" + strconv.Itoa(len(s)) + " bytes)"
	}
	return strconv.Quote(s)
}

// sampledForShells reports a fuzz input the shells also source: one in shellSample, by its FNV-1a hash, so a seed is sampled or not on every run.
func sampledForShells(s string) bool {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()%shellSample == 0
}

// sentineled is values with the sentinel directory in place of sentinelMark.
func sentineled(values []string, dir string) []string {
	out := make([]string, len(values))
	for i, s := range values {
		out[i] = strings.ReplaceAll(s, sentinelMark, dir)
	}
	return out
}

// shells are the shells that source a file without arrays (SH-21): bash, dash, and busybox when found.
func shells(tl shell.Tools) []shell.Tool {
	out := []shell.Tool{tl.Bash, tl.Dash}
	if tl.Busybox.Found() {
		out = append(out, tl.Busybox)
	}
	return out
}

// SH-19: the quoting's own texts.
func TestQuote(t *testing.T) {
	rows := [][2]string{{"", "''"}, {"a", "'a'"}, {"it's", "'it'\\''s'"}, {"''", "''\\'''\\'''"}, {"a\nb", "'a\nb'"}}
	for _, r := range rows {
		if got := quote(r[0]); got != r[1] {
			t.Errorf("quote(%q) = %q, want %q", r[0], got, r[1])
		}
	}
}

// SH-19, SH-21, SH-22: every hostile string, quoted, reads back as its bytes in the Go reader, bash, dash and busybox, and runs nothing.
func TestQuoteHostile(t *testing.T) {
	dir := t.TempDir()
	values := sentineled(hostile(), dir)
	for _, s := range values {
		if got, ok := readWord(quote(s)); !ok || got != s {
			t.Errorf("readWord(quote(%s)) = %s, %v", short(s), short(got), ok)
		}
	}
	for _, tool := range shells(shell.Find(t)) {
		for _, p := range sourceProblems(t, tool, quote, values, dir) {
			t.Error(p)
		}
	}
}

// mutants are P1's two mutant quotings (ADR-0029 §5.3), each with hostile strings it writes as valid shell that reads other bytes or runs a command.
var mutants = []struct {
	name  string
	q     quoter
	bites []string
}{
	{"double quotes, \" escaped", func(s string) string { return "\"" + strings.ReplaceAll(s, "\"", "\\\"") + "\"" },
		[]string{"$(touch @S@/a)", "`touch @S@/b`", "\\$x"}},
	{"single quotes, unescaped", func(s string) string { return "'" + s + "'" },
		[]string{"'; touch @S@/c; X='", "a'b'c"}},
}

// ADR-0029 §5.3: the oracle bites: each mutant quoting fails the Go reader on the hostile table, and fails sourcing in every shell (other bytes, another name, or a command run).
func TestQuoteMutants(t *testing.T) {
	tl := shell.Find(t)
	for _, m := range mutants {
		dir := t.TempDir()
		misread := 0
		for _, s := range sentineled(hostile(), dir) {
			if got, ok := readWord(m.q(s)); !ok || got != s {
				misread++
			}
		}
		if misread == 0 {
			t.Errorf("%s: the Go reader read every hostile string back", m.name)
		}
		for _, tool := range shells(tl) {
			assertBites(t, tool, m.q, m.bites)
		}
		t.Logf("%s: %d of %d hostile strings misread", m.name, misread, len(hostile()))
	}
}

// assertBites holds that each string of bites, quoted by q and sourced in tool, reads back other bytes, defines another name or runs a command.
func assertBites(t *testing.T, tool shell.Tool, q quoter, bites []string) {
	t.Helper()
	for _, s := range bites {
		sub := t.TempDir()
		if len(sourceProblems(t, tool, q, sentineled([]string{s}, sub), sub)) == 0 {
			t.Errorf("%s read %s back and ran nothing", tool.Name, short(s))
		}
	}
}

// FuzzShQuote (ADR-0029 §5.3, SH-19): any string, its U+0000 removed, quoted, is read back as its bytes by the Go reader; one in shellSample, by a hash of the string, also by bash, dash and busybox sourcing it (env -i, set -eu, twice in a function), and runs nothing.
func FuzzShQuote(f *testing.F) {
	for _, s := range hostile() {
		f.Add(s)
	}
	var once sync.Once
	var tl shell.Tools
	f.Fuzz(func(t *testing.T, s string) {
		s = strings.ReplaceAll(s, "\x00", "") // SH-25: stage E refuses U+0000; the rest is still a string to quote
		sampled := sampledForShells(s)
		dir := ""
		if sampled {
			dir = t.TempDir()
			s = strings.ReplaceAll(s, sentinelMark, dir)
		}
		if got, ok := readWord(quote(s)); !ok || got != s {
			t.Fatalf("readWord(quote(%s)) = %s, %v", short(s), short(got), ok)
		}
		if !sampled {
			return
		}
		once.Do(func() { tl = shell.Find(t) })
		tl.Bash.OrSkip(t)
		tl.Dash.OrSkip(t)
		for _, tool := range shells(tl) {
			if probs := sourceProblems(t, tool, quote, []string{s}, dir); len(probs) > 0 {
				t.Fatal(strings.Join(probs, "\n"))
			}
		}
	})
}
