package golden

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/shell"
)

// shellMutant is a shell golden of the fixture with one edit: a file that reads back as other bytes than its emit json golden says (ADR-0029 §5.4).
const scratchExample = "demo"

type shellMutant struct {
	name, golden, old, new string
}

// shellMutants are the edits TestShellRoundTripFailsOnMutants applies: each is a case the round trip exists to catch, the
// JSON-only annotations SH-09 ignores among them (a code for a wire value, seconds for milliseconds, 1 for true).
var shellMutants = []shellMutant{
	{"an integer changed", "gen/demo.sh", "APP_SERVICE_PORT=8080", "APP_SERVICE_PORT=8081"},
	{"an enum written as its code (@json(codes))", "gen/demo.sh", "APP_SERVICE_RANK='captain'", "APP_SERVICE_RANK='2'"},
	{"a Duration left in seconds (@json(unit:))", "gen/demo.sh", "APP_SERVICE_TIMEOUT_SEC=90000", "APP_SERVICE_TIMEOUT_SEC=90"},
	{"a Bool left as an integer (@json(int))", "gen/demo.sh", "APP_ROWS_FLAG[0]=true", "APP_ROWS_FLAG[0]=1"},
	{"a ref written as its code", "gen/demo.sh", "APP_PICK_SEAT='captain'", "APP_PICK_SEAT='2'"},
	{"a bit mask member written as another", "gen/demo.sh", "APP_CFG_PERMS[1]='write'", "APP_CFG_PERMS[1]='exec'"},
	{"a retired entry dropped", "gen/demo.sh", "APP_TIERS_RETIRED['stale']=true\n", ""},
	{"a name dropped", "gen/demo.sh", "APP_WAIT=1500\n", ""},
	{"a name added", "gen/demo.sh", "APP_RATE=0.1\n", "APP_RATE=0.1\nAPP_EXTRA=1\n"},
	{"a none written as a value", "gen/demo.sh", "unset APP_SERVICE_NOTE\n", "APP_SERVICE_NOTE=''\n"},
	{"array elements swapped", "gen/demo.sh", "APP_PORTS[0]=80\nAPP_PORTS[1]=443", "APP_PORTS[0]=443\nAPP_PORTS[1]=80"},
	{"a quote lost", "gen/demo.sh", "APP_GREETING='it'\\''s $HOME", "APP_GREETING='its $HOME"},
	{"a Bool changed in a POSIX file", "gen/flat.sh", "LIMITS_ON=false", "LIMITS_ON=true"},
	{"an env value changed", "gen/demo.env", "APP_SERVICE_HOST=db.local", "APP_SERVICE_HOST=db.locl"},
	{"an env enum written as its code", "gen/flat.env", "TOP=low", "TOP=1"},
	{"an env line dropped", "gen/demo.env", "APP_WAIT=1500\n", ""},
	{"env lines out of order", "gen/demo.env", "APP_WAIT=1500\nAPP_RATE=0.1\n", "APP_RATE=0.1\nAPP_WAIT=1500\n"},
}

// ADR-0029 §5.4, IMPLEMENTATION-PLAN §7.1: TestShellRoundTrip reaches an example by its MANIFEST alone, so the example EX-SHELL adds joins it with no edit: the fixture, placed as the example demo of a scratch examples root, is found, built under GOMAXPROCS 1 and 8, and read back.
func TestShellRoundTripFindsExamples(t *testing.T) {
	tools := shell.Find(t)
	root := t.TempDir()
	cases, err := Load(shellFixtureProject)
	if err != nil || len(cases) != 1 {
		t.Fatalf("load %s: %v", shellFixtureProject, err)
	}
	for _, f := range cases[0].Archive.Files {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(f.Name)), f.Data)
	}
	if err := copyProject(filepath.Join(root, scratchExample, expectedDir), shellFixtureExpected); err != nil {
		t.Fatal(err)
	}
	sites := exampleSites(t, root)
	if len(sites) != 1 || sites[0].name != scratchExample {
		t.Fatalf("exampleSites found %d sites, want the example %s alone", len(sites), scratchExample)
	}
	sites[0].verify(t, tools)
}

// ADR-0029 §5.4: the round trip fails on each edit of a fixture golden, so it is no tautology.
func TestShellRoundTripFailsOnMutants(t *testing.T) {
	tools := shell.Find(t)
	site := fixtureSite(t)
	refs := map[string]shellRef{}
	for _, f := range site.rt.shellFiles(t) {
		refs[f.golden] = site.rt.reference(t, f)
	}
	for _, m := range shellMutants {
		t.Run(m.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(shellFixtureExpected, filepath.FromSlash(m.golden)))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), m.old) {
				t.Fatalf("%s: the golden holds no %q to edit", m.golden, m.old)
			}
			mutated := strings.Replace(string(data), m.old, m.new, 1)
			if probs := refs[m.golden].problems(t, tools, []byte(mutated)); len(probs) == 0 {
				t.Errorf("%s: the edit %q to %q reads as the emit json goldens say", m.golden, m.old, m.new)
			}
		})
	}
}
