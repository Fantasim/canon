package edit_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/ir"
)

const (
	shellProject = "project acme {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n}\n"
	shellFile    = "a/a.canon"
	shellRule    = "API.md E34, SHELL.md SH-18: "
	limitsSource = "/// A.\npackage a\n\n/// The limits.\nrecord Limits {\n  /// The most quests.\n  maxQuests: Int\n}\n\n" +
		"/// The limits.\nconst LIMITS = Limits { maxQuests: 3 }\n\n"
	serverSource = "/// A.\npackage a\n\n/// The server.\nrecord Server {\n  /// Its port.\n  port: Int\n}\n\n" +
		"/// The server.\nlet server: Server = { port: 8080 }\n\nemit env { out: \"@out/.env\", values: [server] }\n"
	sentSource = "/// A.\npackage a\n\n/// Not written.\nrecord Kept {\n  /// A count.\n  count: Int\n}\n\n" +
		"/// Kept.\nconst KEPT = Kept { count: 1 }\n\n/// Written.\nrecord Sent {\n  /// A number.\n  n: Int\n}\n\n" +
		"/// Sent.\nlet sent: Sent = { n: 2 }\n\nemit bash { out: \"@out/config.sh\", values: [sent] }\n"
	mixedSource = limitsSource + "/// Left out.\nrecord Other {\n  /// A width.\n  width: Int\n}\n\n/// Other.\nconst OTHER = Other { width: 4 }\n\n" +
		"/// Listed.\nrecord Sent {\n  /// A number.\n  n: Int\n}\n\n/// Sent.\nlet sent: Sent = { n: 2 }\n\n" +
		"emit bash { out: \"@out/config.sh\", values: [LIMITS, sent] }\n"
	limitsPath = "a:Limits.maxQuests"
	limitsTo   = "most"
	limitsLine = "  most: Int @json(\"maxQuests\")\n"
)

// shellRename is one rename of a field SH-18 judges: package a's source, the field's path, its new name, and
// the field's line after the rename.
type shellRename struct {
	name, source, path, to, line string
}

var shellRenames = []shellRename{
	{"bash, every public const", limitsSource + "emit bash { out: \"@out/config.sh\" }\n", limitsPath, limitsTo, limitsLine},
	{"env, every public const", limitsSource + "emit env { out: \"@out/.env\" }\n", limitsPath, limitsTo, limitsLine},
	{"bash, a const values names", limitsSource + "emit bash { out: \"@out/config.sh\", values: [LIMITS] }\n", limitsPath, limitsTo, limitsLine},
	{"bash, values names a const and a let", mixedSource, limitsPath, limitsTo, limitsLine},
	{"bash, a const values leaves out beside one it names", mixedSource, "a:Other.width", "wide", "  wide: Int\n"},
	{"env, a let values names", serverSource, "a:Server.port", "listen", "  listen: Int @json(\"port\")\n"},
	{"bash, the let values names", sentSource, "a:Sent.n", "m", "  m: Int @json(\"n\")\n"},
	{"bash, a const values leaves out", sentSource, "a:Kept.count", "total", "  total: Int\n"},
}

// API.md E34, SHELL.md SH-18: a field of a record a bash or env emit selects keeps its old wire name on a rename,
// so the next build writes the same shell files, byte for byte; a record no shell emit selects gets no @json.
func TestRenameKeepsShellNames(t *testing.T) {
	for _, c := range shellRenames {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			plantOS(t, dir, map[string]string{"project.canon": shellProject, shellFile: c.source})
			before := shellBuilt(t, dir)
			s := openOS(t, dir)
			op := edit.Operation{Kind: edit.OpRenameName, Path: c.path, Name: c.to}
			plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
			if err != nil {
				t.Fatal(err)
			}
			ws := edit.Writes(plan, shellFile)
			if len(ws) != 1 {
				t.Fatalf("%swrites %+v", shellRule, ws)
			}
			plantOS(t, dir, map[string]string{shellFile: string(ws[0].After)})
			if after := string(ws[0].After); !strings.Contains(after, c.line) {
				t.Errorf("%swant the line %q:\n%s", shellRule, c.line, after)
			}
			if after := shellBuilt(t, dir); !maps.Equal(before, after) {
				t.Errorf("%sthe next build changed the shell files:\n%q\n%q", shellRule, before, after)
			}
		})
	}
}

// API.md L5: Snapshot.OutputReach, which canon lint's W0004 reads, holds a record a bash emit alone writes
// through a public const, its origin the bash emit; a const that values leaves out is not reached.
func TestOutputReachEmitBash(t *testing.T) {
	law := mapFS{"law/project.canon": file(shellProject), "law/" + shellFile: file(limitsSource + "emit bash { out: \"@out/config.sh\" }\n")}
	limits := open(t, law, nil, "", "a")
	if got, ok := limits.snap.OutputReach().From(recordNamed(t, limits, "Limits")); !ok || got != (edit.Origin{Pkg: "a", Name: "bash"}) {
		t.Errorf("API.md L5: Limits reached %v from %+v, want the bash emit of a", ok, got)
	}
	sent := open(t, mapFS{"law/project.canon": file(shellProject), "law/" + shellFile: file(sentSource)}, nil, "", "a")
	if sent.snap.OutputReach().Has(recordNamed(t, sent, "Kept")) {
		t.Error("API.md L5: Kept, which values leaves out, is in OutputReach")
	}
}

// openOS analyzes the project at dir on disk, every package selected.
func openOS(t *testing.T, dir string) session {
	t.Helper()
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return session{p: p, a: a, snap: edit.NewSnapshot(a), env: edit.Env{Project: p, Host: hostOf}}
}

// shellBuilt builds the project at dir and reads back the bash and env files written, by display path.
func shellBuilt(t *testing.T, dir string) map[string]string {
	t.Helper()
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Errors != 0 {
		t.Fatalf("%sbuild: %+v", shellRule, res.List)
	}
	out := map[string]string{}
	for _, o := range res.Outputs {
		if o.Target != ir.TargetBash && o.Target != ir.TargetEnv {
			continue
		}
		data, err := os.ReadFile(o.Abs)
		if err != nil {
			t.Fatal(err)
		}
		out[o.Path] = string(data)
	}
	if len(out) == 0 {
		t.Fatalf("%sno shell file built: %+v", shellRule, res.Outputs)
	}
	return out
}
