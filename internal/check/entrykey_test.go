package check_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// entryKeyTypes hold a keyed list whose elements have fields typed by their key.
const entryKeyTypes = `package a

local enum Tone { calm, loud }

local type Aim(t: Tone) = match t {
  calm => Sub(t)
  loud => Int
}

local record Sub(t: Tone) {
  n: Int = 0
  heard: Bool = t == loud
}

local record Row {
  tone: Tone
  sub: Sub(tone)?
  subs: [Sub(tone)] = []
  byName: {String: Sub(tone)} = {}
  aim: Aim(tone)?
}

`

// placeText is a finding's place in checkFile's text.
var placeText = regexp.MustCompile(`:(\d+):(\d+)\n`)

// TYPES.md 9.3, 11.1 (DECISIONS 768): the fields of a keyed list's `entry` are checked as those of
// the element written inline, the key bound, and their findings are at the entry's own place.
func TestEntryFieldsReadTheKey(t *testing.T) {
	for _, c := range []struct {
		name, body string
		code       diag.Code
	}{
		{"an applied record", "sub: { n: 1 }", ""},
		{"its defaulted field written", "sub: { n: 1, heard: false }", ""},
		{"a list of them", "subs: [{ n: 1 }, {}]", ""},
		{"a map of them", `byName: { "a": { n: 1 } }`, ""},
		{"a type function's branch", "aim: { n: 1 }", ""},
		{"a wrong value", `sub: { n: "x" }`, diag.E3002.Def().Code},
		{"an unknown field", "sub: { nope: 1 }", diag.E3301.Def().Code},
		{"a wrong value in a list", "subs: [{ n: true }]", diag.E3002.Def().Code},
		{"no record", "sub: 3", diag.E3002.Def().Code},
	} {
		t.Run(c.name, func(t *testing.T) {
			inline := entryFindings(t, "local let xs: [Row] keyed by tone = [{ tone: loud, "+c.body+" }]\n", c.body)
			entry := entryFindings(t, "local let xs: [Row] keyed by tone = []\n\nentry xs.loud { "+c.body+" }\n", c.body)
			if entry != inline {
				t.Errorf("as an entry:\n%s\ninline:\n%s", entry, inline)
			}
			if c.code == "" && !strings.HasPrefix(inline, noFindings) || !strings.Contains(inline, string(c.code)) {
				t.Errorf("inline: want %q:\n%s", c.code, inline)
			}
		})
	}
}

// entryFindings are the findings of entryKeyTypes and decl, each finding's place made its offset in body.
func entryFindings(t *testing.T, decl, body string) string {
	t.Helper()
	src := entryKeyTypes + decl
	_, _, out := checkFile(t, src)
	at := strings.Index(src, body)
	line, col := strings.Count(src[:at], "\n")+1, at-strings.LastIndex(src[:at], "\n")
	return placeText.ReplaceAllStringFunc(out, func(place string) string {
		m := placeText.FindStringSubmatch(place)
		l, lerr := strconv.Atoi(m[1])
		c, cerr := strconv.Atoi(m[2])
		if lerr != nil || cerr != nil || l != line {
			return place
		}
		return " body+" + strconv.Itoa(c-col) + "\n"
	})
}
