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
	{"a dependent field changed", "gen/demo.sh", "APP_REWARDS_DW_PARAM[0]=5", "APP_REWARDS_DW_PARAM[0]=6"},
	{"a Never branch written as a value (a none marker)", "gen/demo.sh", "APP_REWARDS_DW_PARAM[0]=5\n", "APP_REWARDS_DW_PARAM[0]=5\nAPP_REWARDS_DW_PARAM[1]='='\n"},
	{"a dependent map value changed", "gen/demo.sh", "APP_DETAILS['hit']=3", "APP_DETAILS['hit']=4"},
	{"a dependent map Never key written", "gen/demo.sh", "APP_DETAILS['hit']=3\n", "APP_DETAILS['hit']=3\nAPP_DETAILS['idle']=''\n"},
	{"a dependent map of records, a branch changed", "gen/demo.sh", "APP_SLOTS_ARG['visit']='x'", "APP_SLOTS_ARG['visit']='y'"},
	{"a dependent map of records, a Never leaf written", "gen/demo.sh", "APP_SLOTS_ARG['visit']='x'\n", "APP_SLOTS_ARG['visit']='x'\nAPP_SLOTS_ARG['idle']=0\n"},
	{"a @json(path:) field changed", "gen/demo.sh", "APP_SKILL_REQ_MP=12", "APP_SKILL_REQ_MP=13"},
	{"a @json(path:) field named by its path", "gen/demo.sh", "APP_SKILL_REQ_MP=12", "APP_SKILL_LEGACY_REQ_MP=12"},
	{"a @json(pairs:) value changed", "gen/demo.sh", "APP_SKILL_STATS_VALUE[1]=-2", "APP_SKILL_STATS_VALUE[1]=2"},
	{"a literal union member as its name", "gen/demo.sh", "APP_MISC_OTHER='SLOW'", "APP_MISC_OTHER='slow'"},
	{"a nested table retirement dropped", "gen/demo.sh", "APP_MISC_INNER_RETIRED['b']=true\n", ""},
	{"a ref key of a coded enum as its code", "gen/demo.sh", "APP_BY_SEAT['captain']=2", "APP_BY_SEAT['2']=2"},
	{"a map of records, a Duration in seconds", "gen/demo.sh", "APP_TIER_BY_MODE_WAIT['fast']=3600000", "APP_TIER_BY_MODE_WAIT['fast']=3600"},
	{"a snake-case field changed", "gen/demo.sh", "APP_MISC_MAX_HP=-5", "APP_MISC_MAX_HP=-6"},
	{"a Float in exponent form changed", "gen/demo.sh", "APP_MISC_BIG_NUM=1e+21", "APP_MISC_BIG_NUM=1e21"},
	{"a negative zero written", "gen/demo.sh", "APP_MISC_NEG_ZERO=0", "APP_MISC_NEG_ZERO=-0"},
	{"an empty table not declared", "gen/demo.sh", "unset APP_NO_TIERS_KEYS\ndeclare -ga APP_NO_TIERS_KEYS=()\n", ""},
	{"an empty map not declared", "gen/demo.sh", "unset APP_NO_LIMITS\ndeclare -gA APP_NO_LIMITS=()\n", ""},
	{"a bit mask member written as another", "gen/demo.sh", "APP_CFG_PERMS[0]='write'", "APP_CFG_PERMS[0]='exec'"},
	{"a bits list with a sparse index", "gen/demo.sh", "APP_CFG_PERMS[1]='read'", "APP_CFG_PERMS[5]='read'"},
	{"a const float changed", "gen/demo.sh", "APP_BIG=1e+21", "APP_BIG=1e21"},
	{"a const negative zero written", "gen/demo.sh", "APP_NEG0=0", "APP_NEG0=-0"},
	{"a const Duration in seconds", "gen/demo.sh", "APP_GRACE=90000", "APP_GRACE=90"},
	{"a const enum written as its name", "gen/demo.sh", "APP_CHOSEN='SLOW'", "APP_CHOSEN='slow'"},
	{"a const changed", "gen/demo.sh", "APP_LIMIT=5", "APP_LIMIT=6"},
	{"a const string changed", "gen/demo.sh", "APP_BANNER='it'\\''s'", "APP_BANNER='its'"},
	{"a name besides a const (no prefix exemption)", "gen/demo.sh", "APP_LIMIT=5\n", "APP_LIMIT=5\nAPP_LIMIT_EXTRA=1\n"},
	{"an env const changed", "gen/demo.env", "APP_LIMIT=5", "APP_LIMIT=6"},
	{"an env name besides a const", "gen/demo.env", "APP_LIMIT=5\n", "APP_LIMIT=5\nAPP_LIMIT_EXTRA=1\n"},
	{"an env line written twice", "gen/demo.env", "APP_WAIT=1500\n", "APP_WAIT=1500\nAPP_WAIT=1500\n"},
	{"a collection smuggled into a POSIX file", "gen/flat.sh", "LIMITS_MAX=7\n", "LIMITS_MAX=7\ndeclare -ga LIMITS_X=()\n"},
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
	t.Parallel()
	tools := shell.Find(t)
	site := fixtureSite(t)
	refs := map[string]shellRef{}
	for _, f := range site.rt.shellFiles(t) {
		refs[f.golden] = site.rt.reference(t, f)
	}
	for _, m := range shellMutants {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			mutated := editedGolden(t, m)
			if probs := refs[m.golden].problems(t, tools, mutated); len(probs) == 0 {
				t.Errorf("%s: the edit %q to %q reads as the emit json goldens say", m.golden, m.old, m.new)
			}
		})
	}
}

// shellEquivalents are edits that read as the same values: a @json(bits) list keeps no order on the wire (WIRE.md §5.3), the value's order is the file's.
var shellEquivalents = []shellMutant{
	{"a bit mask list in another order", "gen/demo.sh", "APP_CFG_PERMS[0]='write'\nAPP_CFG_PERMS[1]='read'", "APP_CFG_PERMS[0]='read'\nAPP_CFG_PERMS[1]='write'"},
}

// ADR-0029 §5.4, WIRE.md §5.3: an edit that keeps a bits list's members reads as the emit json golden says.
func TestShellRoundTripAcceptsEquivalents(t *testing.T) {
	tools := shell.Find(t)
	site := fixtureSite(t)
	for _, f := range site.rt.shellFiles(t) {
		ref := site.rt.reference(t, f)
		for _, m := range shellEquivalents {
			if m.golden != f.golden {
				continue
			}
			data := editedGolden(t, m)
			if probs := ref.problems(t, tools, data); len(probs) > 0 {
				t.Errorf("%s: %v", m.name, probs)
			}
		}
	}
}

// editedGolden is the golden of m with its edit applied once.
func editedGolden(t *testing.T, m shellMutant) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(shellFixtureExpected, filepath.FromSlash(m.golden)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), m.old) {
		t.Fatalf("%s: the golden holds no %q to edit", m.golden, m.old)
	}
	return []byte(strings.Replace(string(data), m.old, m.new, 1))
}
