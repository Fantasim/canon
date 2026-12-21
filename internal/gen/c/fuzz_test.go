package cgen

import (
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const (
	// sampleEvery is the share of fuzz inputs the compile-and-run oracle runs: one in sampleEvery.
	sampleEvery = 64
	// longestLiteral is C99's translation limit on a string literal's bytes (§5.2.4.1), which -pedantic enforces.
	longestLiteral = 4095
)

var errLiteral = errors.New("not a literal the generator writes")

// literalSeeds are strings each escape of quote meets: trigraphs, runs of ?, NULs before digits, bytes past 0x7f.
var literalSeeds = []string{"", "Rinn's", "??=??/??'??(??)??!??<??>??-", "????", "a\x001\x0012", "caf\xc3\xa9",
	"\"\\\n\t\r\x7f\x80\xff", "\\??/", "?\x00?", "%d %s"}

// readC reads a literal quote writes back to its bytes: printable ASCII but " and \, the escapes \" \\ \n \t \?
// and octal ones of one to three digits, as C reads them; no ?? pair, so no trigraph, stays unescaped.
func readC(lit string) (string, error) {
	if len(lit) < len("\"\"") || lit[0] != '"' || lit[len(lit)-1] != '"' || strings.Contains(lit, "??") {
		return "", errLiteral
	}
	body, out := lit[1:len(lit)-1], []byte{}
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case c == '\\' && i+1 < len(body):
			n, b, err := readEscape(body[i+1:])
			if err != nil {
				return "", err
			}
			out, i = append(out, b), i+n
		case c < ' ' || c > '~' || c == '"' || c == '\\':
			return "", errLiteral
		default:
			out = append(out, c)
		}
	}
	return string(out), nil
}

// readEscape reads the escape after a backslash: its length and its byte.
func readEscape(s string) (int, byte, error) {
	if b, ok := map[byte]byte{'"': '"', '\\': '\\', 'n': '\n', 't': '\t', '?': '?'}[s[0]]; ok {
		return 1, b, nil
	}
	n := 0
	for n < len("000") && n < len(s) && s[n] >= '0' && s[n] <= '7' {
		n++
	}
	v, err := strconv.ParseUint(s[:n], 8, 8)
	if n == 0 || err != nil {
		return 0, 0, errLiteral
	}
	return n, byte(v), nil
}

// compiledReadBack compiles a C99 program holding lit and returns what it prints: the literal's bytes, sizeof - 1 of them.
func compiledReadBack(t *testing.T, row cc.Row, lit string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", "drivers", "literal_main.c.txt"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lit.c"), []byte(fmt.Sprintf(string(text), lit)), 0o644); err != nil {
		t.Fatal(err)
	}
	obj := cc.Object(t, dir, row, "lit.c")
	prog := filepath.Join(dir, "lit")
	if out, err := exec.Command(row.Compiler, obj, "-o", prog).CombinedOutput(); err != nil {
		t.Fatalf("link: %v\n%s", err, out)
	}
	out, err := exec.Command(prog).Output()
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return string(out)
}

// c99Rows are gcc's and clang's hosted rows at -std=c99, which read trigraphs.
func c99Rows(t *testing.T) []cc.Row {
	t.Helper()
	var out []cc.Row
	for _, row := range cc.StandardRows(t) {
		if strings.HasSuffix(row.Name, "-std=c99") {
			out = append(out, row)
		}
	}
	return out
}

// checkLiteral holds quote's literal of s readable back to s by readC, and, when compile is set, by gcc and clang at C99.
func checkLiteral(t *testing.T, s string, compile bool) {
	lit := quote(s, true)
	if got, err := readC(lit); err != nil || got != s {
		t.Fatalf("%q: %s reads back %q, %v", s, lit, got, err)
	}
	if !compile || len(s) > longestLiteral {
		return
	}
	for _, row := range c99Rows(t) {
		if got := compiledReadBack(t, row, lit); got != s {
			t.Fatalf("%s: %q compiled as %s prints %q", row.Name, s, lit, got)
		}
	}
}

// CODEGEN.md §3.4 CN-07, §8a.4 CS-08, §8a.11 FuzzCStringLiteral: every seed, as a C literal, compiles at C99 and reads back its bytes.
func TestStringLiteralSeeds(t *testing.T) {
	for _, s := range literalSeeds {
		checkLiteral(t, s, true)
	}
}

// CODEGEN.md §8a.11 FuzzCStringLiteral (CN-07): any bytes printed as a C literal read back as the same bytes; one input in sampleEvery runs the compile-and-run oracle at -std=c99, where trigraphs exist.
func FuzzCStringLiteral(f *testing.F) {
	for _, s := range literalSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		h := fnv.New32a()
		_, _ = h.Write([]byte(s))
		checkLiteral(t, s, h.Sum32()%sampleEvery == 0)
	})
}
