package ir_test

import (
	"strings"
	"testing"
)

const copyMixProject = `project probe {
  canon: "0.2"
  roots {
    b: "b"
    c: "c"
  }
}
`

// copyMixWorld builds q, p and r from the sources and reports the findings.
func copyMixWorld(t *testing.T, r, p, q string) string {
	t.Helper()
	w := newWorld(t)
	w.useProject(t, []byte(copyMixProject))
	w.add(t, "r/r.canon", []byte(r))
	w.add(t, "p/p.canon", []byte(p))
	w.add(t, "q/q.canon", []byte(q))
	w.calls = w.fixtureCalls
	w.build(t)
	return w.findings(t)
}

// TestCopyMixPasses is CODEGEN.md §2.8, §8a.9, DECISIONS 756 (2), 758: E8004 `copyMix` is for a C emit whose copy of an imported package differs from the copy its copy of another import uses. It is silent, with no finding at all, when p has a copy under b too (each copy of p uses the copy of r under its own root, and r's copies are alike), and for the same shape in C++, which this rule does not judge.
func TestCopyMixPasses(t *testing.T) {
	for name, src := range map[string][3]string{ //canon:unordered each case alone
		"p under both roots": {
			`emit c { out: ["@b/r", "@c/r"] }`, `emit c { out: ["@b/p", "@c/p"] }`, `emit c { out: "@b/q" }`},
		"cpp only": {
			`emit cpp { out: "@b/r", namespace: "rb" }
emit cpp { out: "@c/r", namespace: "rc" }`, `emit cpp { out: "@c/p" }`, `emit cpp { out: "@b/q" }`},
	} {
		t.Run(name, func(t *testing.T) {
			b := copyMixBody(src[0], src[1], src[2])
			if out := copyMixWorld(t, b.r, b.p, b.q); !strings.HasPrefix(out, "0 errors, 0 warnings") {
				t.Errorf("no finding expected:\n%s", out)
			}
		})
	}
}

// copyMixBody is the sources of r, p and q with the emit lines given: q imports p and r and uses a type of each, p uses r's Tone.
func copyMixBody(r, p, q string) struct{ r, p, q string } {
	return struct{ r, p, q string }{
		r: "package r\n\n/// A colour.\nenum Tone { red, blue }\n\n" + r + "\n",
		p: "package p\n\nimport r { Tone }\n\n/// A badge.\nrecord Badge {\n  /// Its colour.\n  tone: Tone\n}\n\n" + p + "\n",
		q: "package q\n\nimport p { Badge }\nimport r { Tone }\n\n/// A holder.\nrecord Holder {\n  /// Its badge.\n  badge: Badge\n  /// Its colour.\n  tone: Tone\n}\n\n" + q + "\n",
	}
}
