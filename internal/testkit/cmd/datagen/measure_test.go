//go:build linux

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
)

// TestMain runs the tests, or, in the RSS helper, the one command it measures.
func TestMain(m *testing.M) {
	os.Exit(benchkit.Main(m, os.Getenv(benchkit.HelperEnv)))
}

// proc is a finished process: its CPU time (user and system), its output and its error output.
type proc struct {
	cpu    time.Duration
	stdout string
	stderr string
}

// start runs cmd with stdin to its end, in the test's name: a failure ends the test with its error output.
func start(t *testing.T, cmd *exec.Cmd, stdin string) proc {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v: %v\n%s", cmd.Args, err, errOut.String())
	}
	return proc{cpu: cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime(), stdout: out.String(), stderr: errOut.String()}
}

// rssOf is the peak resident set of cmd run on stdin, in bytes, measured by GNU time: the child's own, with a floor of time's few KB (a helper as large as this test binary would hide every peak below its own).
func rssOf(t *testing.T, cmd *exec.Cmd, stdin string) int64 {
	t.Helper()
	report := filepath.Join(t.TempDir(), rssReport)
	timed := exec.Command(timeBin, append([]string{timeFlag, timeFormat, timeOut, report, cmd.Path}, cmd.Args[1:]...)...)
	timed.Dir = cmd.Dir
	start(t, timed, stdin)
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	kib, err := strconv.ParseInt(strings.Fields(string(data))[0], decimal, int64Bits)
	if err != nil {
		t.Fatalf("%v: the report %q: %v", cmd.Args, data, err)
	}
	return kib * kibibyte
}

// minCPU is the least CPU time of reps runs of the command mk makes.
func minCPU(t *testing.T, reps int, mk func() *exec.Cmd, stdin string) time.Duration {
	t.Helper()
	best := time.Duration(-1)
	for range reps {
		if p := start(t, mk(), stdin); best < 0 || p.cpu < best {
			best = p.cpu
		}
	}
	return best
}

// fields are the `key=value` words of the harness lines starting with name, one map per line.
func fields(t *testing.T, out, name string) []map[string]int64 {
	t.Helper()
	var lines []map[string]int64
	for _, line := range strings.Split(out, "\n") {
		words := strings.Fields(line)
		if len(words) == 0 || words[0] != name {
			continue
		}
		m := map[string]int64{}
		for _, w := range words[1:] {
			k, v, ok := strings.Cut(w, "=")
			n, err := strconv.ParseInt(v, decimal, int64Bits)
			if !ok || err != nil {
				t.Fatalf("harness line %q: %q is no key=number", line, w)
			}
			m[k] = n
		}
		lines = append(lines, m)
	}
	if len(lines) == 0 {
		t.Fatalf("no %s line in %q", name, out)
	}
	return lines
}

// least is the least value of key over lines.
func least(lines []map[string]int64, key string) int64 {
	return slices.Min(mapped(lines, key))
}

// mapped is key of each line.
func mapped(lines []map[string]int64, key string) []int64 {
	out := make([]int64, len(lines))
	for i, l := range lines {
		out[i] = l[key]
	}
	return out
}

// requests is n `<value> <path>` lines, the input of a driver.
func requests(value, path string, n int) string {
	return strings.Repeat(fmt.Sprintf(requestFmt, value, path), n)
}

// processCPU is the CPU time this process spends in f, after a collection.
func processCPU(t *testing.T, f func()) time.Duration {
	t.Helper()
	runtime.GC()
	used := func() time.Duration {
		var u syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
			t.Fatal(err)
		}
		return time.Duration(u.Utime.Nano() + u.Stime.Nano())
	}
	before := used()
	f()
	return used() - before
}

// The harness protocol and the driver's.
const (
	decimal    = 10
	int64Bits  = 64
	requestFmt = "%s %s\n"
)

// The build of the programs: the Go modules of the workspace, the C++ and TypeScript files and their compilers.
const (
	outDir            = "out"
	goDriverDir       = "drv"
	goHarnessDir      = "harness"
	goDriverModule    = "example.com/bench/drv"
	goHarnessModule   = "example.com/bench/harness"
	goModFmt          = "module %s\n\ngo 1.25\n"
	goWorkHead        = "go 1.25\n\n"
	goUseFmt          = "use %s\n"
	goWorkFile        = "go.work"
	goHarnessExe      = "harness-go"
	goDriverExe       = "driver-go"
	goTool            = "go"
	goBuild           = "build"
	goOutFlag         = "-o"
	cxxO2             = "-O2"
	cxxStd            = "-std=c++17"
	cxxInclude        = "-I"
	cxxDriverFile     = "items_driver.cpp"
	cxxDataMain       = "harness_data.cpp"
	cxxTypesMain      = "harness_types.cpp"
	tsOutDir          = "js"
	tscOutDir         = "--outDir"
	tscRootDir        = "--rootDir"
	tsPackageFile     = "package.json"
	tsPackageText     = "{\"type\":\"module\"}\n"
	tsHarnessFile     = "harness.mjs"
	textGoHarness     = "text/harness_go_types.txt"
	textGoHarnessData = "text/harness_go_data.txt"
	textCxxTypes      = "text/harness_types.cpp.txt"
	textCxxData       = "text/harness_data.cpp.txt"
	textTSHarness     = "text/harness.mjs.txt"
)

// cxxCompilers are the C++ compilers the bench builds with, at -O2 (ADR-0028 §10.4 Decision 4).
var cxxCompilers = []string{"g++", "clang++"}

// goEnv is the environment of a module build: the toolchain that is installed, no network.
var goEnv = []string{"GOTOOLCHAIN=local", "GOPROXY=off", "GOFLAGS="}

// goWorkEnv is the environment variable naming the workspace file of a module build.
const goWorkEnv = "GOWORK="

// The modes of the programs, the keys of the harness lines and the places of a C++ driver's line.
const (
	modeParse     = "parse"
	modeWalk      = "walk"
	modeAlloc     = "alloc"
	modeOne       = "one"
	modeKeptJSON  = "keptjson"
	modeKeptBin   = "keptbin"
	modeScale     = "scale"
	keyCPUNS      = "cpu_ns"
	keyParseUS    = "parse_us"
	keyJSONUS     = "json_us"
	keyDecodeUS   = "decode_us"
	keyMallocs    = "mallocs"
	keyNews       = "news"
	keyBytes      = "bytes"
	keyRows       = "rows"
	keyOpen1      = "open1_us"
	keyOne1       = "one1_us"
	keyOpenN      = "openN_us"
	keyOneN       = "oneN_us"
	goOpenMallocs = 1
	goReadMallocs = 2
	cxxOpenNews   = 5
	cxxReadNews   = 6
	minimumOf     = 5
	keyWarmNS     = "warm_ns"
	warmOneMS     = 250
	oneRuns       = 15
	nodeBin       = "node"
	nodeGC        = "--expose-gc"
	nodeMemory    = "--max-old-space-size=2800"
	targetGo      = "go"
	targetTS      = "ts"
)

// canonState is canon's state directory, which a cold build clears; canonBuildArg its command.
const (
	canonState    = ".canon"
	canonBuildArg = "build"
)

// The bytes per row of the head's key order a reader keeps (B6 (a) leaves them out), and B7's largest scale.
const (
	orderBytesPerRow = 4
	scaleHead        = 100
)

// The output of the bench, the places of its files and the scales that have a JSON text.
const (
	verdictOK        = "ok"
	verdictMiss      = "MISS"
	resultFmt        = "%-3s %-8s %4dx  %12.5g  (bound %.4g)  %s"
	reportedFmt      = "%-3s %-8s %4dx  %12.5g  (reported, no bound)"
	reportedValueFmt = "%s/%s: every ratio but B1 is reported with no bound: %s"
	buildFmt         = "canon build, %s: CPU %v, peak RSS %d bytes"
	fullDir          = "full"
	builtBin         = "data/bin/items/items.cbin"
	builtJSON        = "types/text/items.json"
	scaleDirFmt      = "scale%d"
	binName          = "items.cbin"
	jsonName         = "items.json"
	scaleJSONMax     = 10
)

// The ids and targets of the checks, the lines of the report, the real mode's separators and the builds' repeats.
const (
	idB1        = "B1"
	idB2        = "B2"
	idB3        = "B3"
	idB4        = "B4"
	idB5        = "B5"
	idB6        = "B6"
	idB6Rows    = "B6a"
	idB6V040    = "B6b"
	idB7CPU     = "B7c"
	idB7Mem     = "B7m"
	idB7Cap     = "B7g"
	idB8CPU     = "B8c"
	idB8RSS     = "B8r"
	idB8Emit    = "B8e"
	targetFile  = "file"
	targetBuild = "build"
	sizeFmt     = "%dx: %d rows, binary %d bytes, JSON text %d bytes"
	emitFmt     = "emit phase: binary %v, JSON %v"
	valueSep    = "="
	textSep     = "@"
	buildReps   = 5
)

// The memo keys, the report lines of the targets and the repeats of a walk.
const (
	memoFmt     = "%s/%d"
	peakSuffix  = "/peak"
	jsonSuffix  = "/json"
	scaleSuffix = "/scale"
	modeKept    = "kept"
	scaleMedium = 10
	extraSmall  = 10
	extraMedium = 4
	extraLarge  = 2
	walkFmt     = "%s %dx: open and read every field, CPU %v"
	growthFmt   = "%s %dx: peak memory grows %d bytes (peak %d bytes)"
	jsonFmt     = "%s %dx: JSON parse CPU %v (TypeScript: JSON.parse plus decode %v)"
	keptFmt     = "%s %dx: the types decoder keeps %.1f bytes per row"
	oneRowFmt   = "TypeScript: open %d us, open plus one row %d us; largest scale: open %d us, open plus one row %d us"
)

// The line of the 0.4.0 measure and the compiler that is not measured.
const (
	v040Fmt   = "canon 0.4.0, %s: the types decoder keeps %.2f bytes per row"
	clangName = "clang++"
)

// The C++ objects: their names and the types copy of the package the JSON text's package imports.
const (
	objectFmt = "%s-%s.o"
)

// The numbers of the generator's tests.
const (
	scratchB1Factor = 1.5
)

// v040Tolerance is how far a remeasure may stray from the constants (GC and allocator noise).
const v040Tolerance = 0.01

// errCold is a line of the harness's one mode that timed its open before warming for warmOneMS of CPU (warmed).
var errCold = errors.New("the one mode timed a cold open: it warms for warmOneMS of CPU first")

// errBadValue is a -datagen.values word that is no <package>/<value>=<JSON file>@<package>/<record>.
var errBadValue = errors.New("-datagen.values wants <package>/<value>=<JSON file>@<package>/<record>")

// GNU time's flags, its report's name and the unit of its %M.
const (
	timeBin    = "/usr/bin/time"
	timeFlag   = "-f"
	timeFormat = "%M"
	timeOut    = "-o"
	rssReport  = "rss"
	kibibyte   = 1024
)

// The raw allocation counts of B4: the driver's in Open and in the read, and the JSON parse's.
const (
	allocFmt     = "%s: the driver allocated %d in Open and %d in the read"
	jsonAllocFmt = "%s %dx: the JSON parse allocated %d"
)

// The tokens of the harness texts, the names of the programs' directories and files.
const (
	tokTypesImport = "@TYPES_IMPORT@"
	tokDataImport  = "@DATA_IMPORT@"
	tokOpen        = "@OPEN@"
	tokRecord      = "@REC@"
	tokTypesHeader = "@TYPES_HEADER@"
	tokTypesClass  = "@TYPES_CLASS@"
	tokDataHeader  = "@DATA_HEADER@"
	tokFind        = "@FIND@"
	tokRows        = "@ROWS@"
	tokIDs         = "@IDS@"
	tokKey         = "@KEY@"
	tokHasRows     = "@HAS_ROWS@"
	tokDataJS      = "@DATA_JS@"
	tokTypesJS     = "@TYPES_JS@"
	goModName      = "go.mod"
	cxxHeaderExt   = ".gen.h"
	tsCopyDir      = "ts"
	driverSuffix   = "_driver"
)

// The name of the package that holds the JSON text's record, and the directory of the programs.
const (
	itemFileRecord = "ItemFile"
	workDirName    = "work"
)

// The separator of a value's package and name in -datagen.values.
const pathSep = "/"

// The stand-in project: the acceptance package's sources, its stored fn, its asset and the values it measures (a
// table, a keyed list of four chunks and a record, read whole).
const (
	standInSource   = "../../../../examples/features/binary"
	standInPackage  = "binary.canon"
	standInDir      = "features/binary"
	standInIcon     = "resource/Icon/Item/Itm_FaeryExperience.dds"
	standInStoredFn = "  /// A stored Bool, computed at build.\n  export fn isRare(self) -> Bool { return rarity == rare }\n"
	standInValues   = "features.binary/items=out/types/text/items.json@features.binary.itemfile/ItemFile " +
		"features.binary/big=out/types/text/big.json@features.binary.itemfile/BigFile " +
		"features.binary/tree=out/types/text/tree.json@features.binary/Node"
	projectFileName    = "project.canon"
	textStandInProject = "text/standin_project.txt"
	textStandInBinary  = "text/standin_binary_emits.txt"
	textStandInIDs     = "text/standin_ids_emits.txt"
	textStandInFile    = "text/standin_itemfile.txt"
)

// benchValue is the bench project's value: its table and the package and record of its JSON text.
var benchValue = realValue{pkg: pkgName, name: tableName, textPkg: pkgName, record: itemFileRecord}

// The harnesses' expressions by the shape of the value: Go, C++ and TypeScript; a value read whole has no row to find,
// one row and no ids.
const (
	goFindRows   = "find(c.Find, key)"
	goFindWhole  = "c, c != nil"
	goRowsRows   = "c.Len()"
	goRowsWhole  = "1"
	goIDsTable   = "idBytes(c.All())"
	goIDsNone    = "uint64(0)"
	cxxFindStr   = "c ? c->Find(key) : nullptr"
	cxxFindInt   = "c ? c->Find(std::strtoll(key, nullptr, 10)) : nullptr"
	cxxFindWhole = "c.get()"
	cxxRowsRows  = "c->Len()"
	cxxRowsWhole = "std::size_t{1}"
	cxxIDsTable  = "IdBytes(c->All())"
	cxxIDsNone   = "0LL"
	tsKeyStr     = "k"
	tsKeyInt     = "Number(k)"
	scopeSep     = "::"
)

// The kept line's ids, its report, and the report of an unmeasured ratio (a base not positive, a measure negative: a miss).
const (
	keyIDs        = "ids"
	keptBinFmt    = "%s %dx: the reader keeps %.1f bytes per row, of which %.1f the key order and %.1f the ids"
	unmeasuredFmt = "%s %s %dx: unmeasured (measure %v, base %v)"
)

// standInKeyed are the stand-in's values by `<package>/<value>`, and whether each has rows to look up by key.
var standInKeyed = map[string]bool{"features.binary/items": true, "features.binary/big": true, "features.binary/tree": false}

// The stand-in's package and values as TestShapeOf reads them: the table's rows and last key, the keyed list's, the record.
const (
	standInPackageName = "features.binary"
	standInList        = "big"
	standInTree        = "tree"
	standInItems       = 4
	standInLastItem    = "lost"
	standInBigRows     = 785
	standInLastBig     = "784"
)

// A term of the C++ types harness's slack sum, and their separator.
const (
	cxxSlackFmt = "Slack(f->%s())"
	cxxPlus     = " + "
	tokSlack    = "@SLACK@"
	keySlack    = "slack"
	keptJSONFmt = "%s %dx: the types decoder keeps %.1f bytes per row, of which %.1f its lists' spare capacity"
)

// The records TestCxxSlackOf reads and the slack sums it wants.
const (
	standInFilePackage = "features.binary.itemfile"
	standInNode        = "Node"
	standInLevel       = "Level"
	standInItemsSlack  = "Slack(f->GetItems())"
	standInKidsSlack   = "Slack(f->GetKids())"
)

// The shapes fixture: its texts, its package's file, and what TestShapeOf and TestCxxSlackOf read of it.
const (
	textFixtureProject = "text/fixture_project.txt"
	textFixtureShapes  = "text/fixture_shapes.txt"
	fixtureSource      = "shapes/shapes.canon"
	fixturePackage     = "shapes"
	fixtureTints       = "tints"
	fixtureTintRows    = 2
	fixtureHolder      = "Holder"
	fixtureHolderSlack = "Slack(f->GetRows()) + Slack(f->GetMaybe())"
)

// The shared-class fixture (DECISIONS 692): two values of one record class and one value of another, in one data emit.
const (
	textSharedProject = "text/fixture_shared_project.txt"
	textSharedSource  = "text/fixture_shared.txt"
	sharedSource      = "shared/shared.canon"
	sharedPackage     = "shared"
)

// The Slack functions' text and its token, and the probe that runs them over the shapes fixture.
const (
	textCxxSlack      = "text/harness_slack.cpp.txt"
	textCxxProbe      = "text/probe_slack.cpp.txt"
	tokSlackFns       = "@SLACK_FNS@"
	tokJSON           = "@JSON@"
	cxxProbeMain      = "probe_slack.cpp"
	cxxProbeExe       = "probe-slack"
	fixtureMaybe      = "maybe"
	fixtureDirect     = "direct"
	fixtureHolderJSON = `{"rows": [{"n": 1}], "maybe": [{"n": 1}, {"n": 2}, {"n": 3}], "nums": [1]}`
)
