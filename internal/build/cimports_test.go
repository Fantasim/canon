package build_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
)

// cImportFiles are a project whose package q holds a ref into p's table; p, never selected, has a c emit, a cpp emit and one let that fails when forced, its table (tableLet) or another let (plainLet).
const (
	cImportProject = "project acme {\n  canon: \"0.2\"\n}\n"
	cImportP       = "/// P.\npackage p\n\n/// A tier.\nrecord Tier {\n  /// Its code.\n  code: Int\n}\n\n"
	tableLet       = "/// The tiers.\nlet tiers: table Tier = {\n  gold { code: 1 / 0 }\n}\n\n"
	soundTable     = "/// The tiers.\nlet tiers: table Tier = {\n  gold { code: 1 }\n}\n\n"
	plainLet       = "/// Divides by zero when forced.\nlet broken: Int = 1 / 0\n\n"
	cImportPEmits  = "emit c { out: \"out/p/c\" }\nemit cpp { out: \"out/p/cpp\", namespace: \"p\" }\n"
	cImportQ       = "/// Q.\npackage q\n\nimport p\n\n/// A choice.\nrecord Choice {\n  /// Its tier.\n  tier: ref p.tiers\n}\n\n"
	qCEmit         = "emit c { out: \"out/q/c\" }\n"
	qCppEmit       = "emit cpp { out: \"out/q/cpp\", namespace: \"q\" }\n"
)

// TestCImportForcesTablesOnly is DECISIONS 752 (5) and EVALUATION.md EVL-01 phase 2 through a check of q alone: p, which q's c emit imports and the run does not select, has its table forced, so an error met there blocks q's check as any import's error (API.md R2, DECISIONS 196), while its other lets stay unevaluated and a broken one reports nothing; q with no c emit forces nothing of p.
func TestCImportForcesTablesOnly(t *testing.T) {
	for _, c := range []struct {
		name, p, qEmit string
		blocked        bool
	}{
		{"a broken table of a c import blocks", tableLet, qCEmit, true},
		{"a broken let no one reads stays unevaluated", soundTable + plainLet, qCEmit, false},
		{"no c emit forces nothing of the import", tableLet, qCppEmit, false},
	} {
		fsys := mapFS{
			"law/project.canon": file(cImportProject),
			"law/p/p.canon":     file(cImportP + c.p + cImportPEmits),
			"law/q/q.canon":     file(cImportQ + c.qEmit),
		}
		proj, err := build.Open(fsys, "/law", build.Options{})
		if err != nil {
			t.Fatal(err)
		}
		res, err := proj.Check(context.Background(), []string{"q"})
		if err != nil {
			t.Fatal(err)
		}
		out := render(t, res.Findings)
		divides := strings.Contains(out, string(diag.E4102.Def().Code))
		if blocked := res.Summary.Errors > 0; blocked != c.blocked || blocked != divides {
			t.Errorf("%s: blocked %t, want %t:\n%s", c.name, blocked, c.blocked, out)
		}
	}
}
