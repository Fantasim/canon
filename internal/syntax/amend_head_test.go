package syntax_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/syntax"
)

// GRAMMAR.md 5.7, DECISIONS 563 (D-AMENDHEAD): an amend path's first segment is a word, a key or a
// position, and a line starting with `[` is a new item, never the line above continued (GRAMMAR.md
// 3.1 rule 3).
func TestAmendPathHead(t *testing.T) {
	const (
		word = iota
		key
		position
	)
	cases := []struct {
		name, line string
		first      int
		segs       int
	}{
		{"word", "w: 1", word, 1},
		{"word then key", "t[a].w: 1", word, 3},
		{"key", "[a].w: 1", key, 2},
		{"key alone", "[a]: { w: 1 }", key, 1},
		{"qualified key", "[Kind.a].w: 1", key, 2},
		{"integer key", "[1].w: 1", key, 2},
		{"negative index", "[-1]: 1", key, 1},
		{"string key", `["and"].w: 1`, key, 2},
		{"position", "[#0].w: 1", position, 2},
		{"position then key", "[#0][k]: 1", position, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := "package a\nlayer dev\n\namend v {\n  x: 0\n  " + c.line + "\n}\n"
			tree, bag, _ := parseText(t, "a/dev.layer.canon", []byte(src))
			if fs := bag.Findings(); len(fs) > 0 {
				t.Fatalf("%q: %s %s, want no finding", c.line, fs[0].Code, fs[0].Message)
			}
			if len(tree.Amends) != 1 || len(tree.Amends[0].Items) != 2 {
				t.Fatalf("%q: want one block of two lines, the second the line tested", c.line)
			}
			path := tree.Amends[0].Items[1].Path
			if len(path) != c.segs {
				t.Fatalf("%q: %d segments, want %d", c.line, len(path), c.segs)
			}
			if got := segKind(path[0]); got != c.first {
				t.Errorf("%q: first segment is a %s, want a %s", c.line, segNames[got], segNames[c.first])
			}
		})
	}
}

// segNames name a segment's kind, indexed by segKind.
var segNames = []string{"word", "key", "position"}

// segKind is 0 for a word segment, 1 for a key, 2 for a position.
func segKind(s *syntax.AmendSegment) int {
	switch {
	case s.Name != nil:
		return 0
	case s.Key != nil:
		return 1
	}
	return len(segNames) - 1
}
