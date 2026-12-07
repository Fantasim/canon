package cli

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const (
	decodeProjectText = "project acme {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n}\n"
	decodeOtherText   = "/// Other.\npackage other\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: \"@out/\" }\n"
	decodeWarnText    = "/// Warn.\npackage lax\n\n/// R.\nrecord R {\n  w: Int = 1\n}\n"
	decodeEmits       = "emit json { out: \"@out/potions.json\", values: [potions] }\nemit bin { out: \"@out/\", values: [potions] }\n"
	decodeCbin        = "out/potions.cbin"
	decodeJSON        = "out/potions.json"
	decodeGolden      = "testdata/decode_errors.txt"
	decodeVersionAt   = 8
	decodeHeadSizeAt  = 16
	decodeChecksumLen = 8
	decodeBigName     = "out/big.cbin"
	decodePerm        = 0o600
	decodeDirPerm     = 0o750
	decodeTmpMark     = "$TMP"
)

// decodeTimes are the durations of a summary line, which no golden holds.
var decodeTimes = regexp.MustCompile(`\((\d+ ms|\d+\.\d s)\)`)

// pipelineSource is the pipeline example's source with its emits replaced by one json and one bin emit of `potions`, and the studio import and view left out.
func pipelineSource(src string) string {
	var out strings.Builder
	skip := false
	for _, text := range strings.SplitAfter(src, "\n") {
		switch {
		case text == "import studio\n", strings.HasPrefix(text, "emit"):
		case strings.HasPrefix(text, "view "):
			skip = true
		case skip && text == "}\n":
			skip = false
		case !skip:
			out.WriteString(text)
		}
	}
	out.WriteString(decodeEmits)
	return out.String()
}

func decodeWrite(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), decodeDirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, data, decodePerm); err != nil {
		t.Fatal(err)
	}
}

// decodeProject is a project of the pipeline example and a second package, built, so out/ holds potions.cbin and potions.json.
func decodeProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join("..", "..", "examples", "pipeline")
	src, err := os.ReadFile(filepath.Join(root, "potion.canon"))
	if err != nil {
		t.Fatal(err)
	}
	decodeWrite(t, dir, "project.canon", []byte(decodeProjectText))
	decodeWrite(t, dir, "pipeline/potion.canon", []byte(pipelineSource(string(src))))
	decodeWrite(t, dir, "lax/lax.canon", []byte(decodeWarnText))
	decodeWrite(t, dir, "other/other.canon", []byte(decodeOtherText))
	for _, name := range []string{"II_POT_HEAL_L.json", "II_POT_HEAL_S.json"} {
		data, err := os.ReadFile(filepath.Join(root, "data", name))
		if err != nil {
			t.Fatal(err)
		}
		decodeWrite(t, dir, "pipeline/data/"+name, data)
	}
	var out, errs bytes.Buffer
	if code := Main(context.Background(), []string{"build"}, Env{Stdout: &out, Stderr: &errs, Dir: dir}); code != exitOK {
		t.Fatalf("build: exit %d\n%s%s", code, out.String(), errs.String())
	}
	return dir
}

// decodeRun is canon decode over args in dir.
func decodeRun(dir string, args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	code = Main(context.Background(), append([]string{cmdDecode}, args...), Env{Stdout: &out, Stderr: &errs, Dir: dir})
	return code, out.String(), errs.String()
}

// CLI.md §3.20: on success the document and nothing else, equal to the bytes emit json wrote; the path as a working-directory path, an absolute path or a display path.
func TestDecodeText(t *testing.T) {
	dir := decodeProject(t)
	want, err := os.ReadFile(filepath.Join(dir, decodeJSON))
	if err != nil {
		t.Fatal(err)
	}
	for name, arg := range map[string]string{"display": decodeCbin, "absolute": filepath.Join(dir, decodeCbin), "package": decodeCbin} {
		args := []string{arg}
		if name == "package" {
			args = append(args, "pipeline")
		}
		code, out, errs := decodeRun(dir, args...)
		if code != exitOK || out != string(want) || errs != "" {
			t.Errorf("%s: exit %d, stderr %q, stdout\n%s\nwant\n%s", name, code, errs, out, want)
		}
	}
	if code, out, _ := decodeRun(filepath.Join(dir, "out"), "potions.cbin"); code != exitOK || out != string(want) {
		t.Errorf("working-directory path: exit %d\n%s", code, out)
	}
}

// CLI.md §3.20, ADR-0028 §4 CLI-DECODE: --json is one line, `document` compacted (no whitespace outside strings); it can fail when the line keeps the document's layout.
func TestDecodeCompactJSON(t *testing.T) {
	dir := decodeProject(t)
	doc, err := os.ReadFile(filepath.Join(dir, decodeJSON))
	if err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, doc); err != nil {
		t.Fatal(err)
	}
	code, out, errs := decodeRun(dir, "--format", "json", decodeCbin)
	if code != exitOK || errs != "" {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	var line decodeLine
	if err := json.Unmarshal([]byte(out), &line); err != nil {
		t.Fatal(err)
	}
	d := line.Decode
	want := `{"decode":{"file":"` + decodeCbin + `","schema":"` + d.Schema + `","package":"pipeline","value":"potions","document":` + compact.String() + "}}\n"
	if out != want || d.Schema == "" || strings.Count(out, "\n") != 1 || bytes.Contains(compact.Bytes(), []byte("\n")) {
		t.Errorf("line\n%s\nwant\n%s", out, want)
	}
	if bytes.Equal(compact.Bytes(), bytes.TrimSuffix(doc, []byte("\n"))) {
		t.Error("the document of emit json is already compact: the pin proves nothing")
	}
}

// decodeCase is one refused file: its name, the file it is written as, and how the intact bytes are changed.
type decodeCase struct {
	name   string
	file   string
	mutate func(data []byte) []byte
	args   []string
}

func flip(at func([]byte) int, to byte) func([]byte) []byte {
	return func(data []byte) []byte {
		data = bytes.Clone(data)
		data[at(data)] = to
		return data
	}
}

func headChecksumAt(data []byte) int {
	return int(binary.LittleEndian.Uint32(data[decodeHeadSizeAt:])) - decodeChecksumLen - 1
}

func versionAt([]byte) int { return decodeVersionAt }
func magicAt([]byte) int   { return 0 }

// bigFS is the OS's file system where out/big.cbin is stat'ed as past 2^30 bytes and read never.
type bigFS struct {
	build.WriteFS
	t *testing.T
}

type bigInfo struct{ fs.FileInfo }

func (bigInfo) Size() int64 { return binwire.MaxFileBytes + decodeChecksumLen }

func (b bigFS) Stat(name string) (fs.FileInfo, error) {
	info, err := b.WriteFS.Stat(name)
	if err != nil || !strings.HasSuffix(filepath.ToSlash(name), decodeBigName) {
		return info, err
	}
	return bigInfo{info}, nil
}

func (b bigFS) ReadFile(name string) ([]byte, error) {
	if strings.HasSuffix(filepath.ToSlash(name), decodeBigName) {
		b.t.Error("the file past 2^30 bytes was read")
	}
	return b.WriteFS.ReadFile(name)
}

// CLI.md §3.20, BINARY.md §6.1 (ADR-0028 §4 CLI-DECODE, R20): the refusals `canon decode` reports, each its exit 1, its finding and no document.
func TestDecodeErrors(t *testing.T) {
	dir := decodeProject(t)
	intact, err := os.ReadFile(filepath.Join(dir, decodeCbin))
	if err != nil {
		t.Fatal(err)
	}
	cases := []decodeCase{
		{name: "notData", file: "out/notData.cbin", mutate: flip(magicAt, 0)},
		{name: "version", file: "out/version.cbin", mutate: flip(versionAt, 2)},
		{name: "length", file: decodeBigName, mutate: func([]byte) []byte { return []byte("small") }},
		{name: "headChecksum", file: "out/headChecksum.cbin", mutate: func(d []byte) []byte { return flip(headChecksumAt, d[headChecksumAt(d)]^1)(d) }},
		{name: "noValue", file: "out/noValue.cbin", mutate: func(d []byte) []byte { return d }, args: []string{"other"}},
	}
	var got strings.Builder
	for _, c := range cases {
		decodeWrite(t, dir, c.file, c.mutate(intact))
		var out, errs bytes.Buffer
		inv := &invocation{ctx: context.Background(), env: Env{Stdout: &out, Stderr: &errs, Dir: dir}, opt: newOptions(), args: append([]string{c.file}, c.args...)}
		code := inv.decodeOn(bigFS{WriteFS: build.OS(), t: t})
		got.WriteString("[" + c.name + "] exit " + strconv.Itoa(code) + "\n[stdout]\n" + out.String() + "[stderr]\n" + errs.String() + "\n")
		if code != exitErrors {
			t.Errorf("%s: exit %d", c.name, code)
		}
	}
	text := decodeTimes.ReplaceAllString(strings.ReplaceAll(got.String(), filepath.ToSlash(dir), decodeTmpMark), "(…)")
	if golden.Updating() {
		if err := os.WriteFile(decodeGolden, []byte(text), decodePerm); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(decodeGolden)
	if err != nil || string(want) != text {
		t.Errorf("%s differs (%v):\n%s\nwant\n%s", decodeGolden, err, text, want)
	}
}

// CLI.md §3.20: a display path (from a directory holding no such file), `@out/…` and a project-relative path run from elsewhere read the same bytes as emit json wrote.
func TestDecodeDisplayPaths(t *testing.T) {
	dir := decodeProject(t)
	want, err := os.ReadFile(filepath.Join(dir, decodeJSON))
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	for _, arg := range []string{decodeCbin, "@out/potions.cbin"} {
		code, out, errs := decodeRun(elsewhere, "--project", dir, arg)
		if code != exitOK || out != string(want) || errs != "" {
			t.Errorf("%s: exit %d, stderr %q", arg, code, errs)
		}
	}
}

// CLI.md §3.20: a file outside the project and every root is named by its absolute path, in the finding and in the JSON line.
func TestDecodeOutsideFile(t *testing.T) {
	dir := decodeProject(t)
	data, err := os.ReadFile(filepath.Join(dir, decodeCbin))
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	decodeWrite(t, outside, "copy.cbin", data)
	decodeWrite(t, outside, "bad.cbin", flip(magicAt, 0)(data))
	abs := filepath.ToSlash(filepath.Join(outside, "copy.cbin"))
	if code, out, _ := decodeRun(outside, "--project", dir, "--format", "json", abs); code != exitOK || !strings.HasPrefix(out, `{"decode":{"file":"`+abs+`"`) {
		t.Errorf("success: exit %d, line %.120s", code, out)
	}
	bad := filepath.ToSlash(filepath.Join(outside, "bad.cbin"))
	if code, out, _ := decodeRun(outside, "--project", dir, "bad.cbin"); code != exitErrors || !strings.Contains(out, bad+":") {
		t.Errorf("refusal: exit %d\n%s", code, out)
	}
}

// CLI.md §3.20: warnings are neither listed nor counted (text and JSON, truncated counts too) and do not fail --max-warnings 0.
func TestDecodeWarnings(t *testing.T) {
	dir := decodeProject(t)
	w1002 := string(diag.W1002.Def().Code)
	var chk, errs bytes.Buffer
	if code := Main(context.Background(), []string{"check"}, Env{Stdout: &chk, Stderr: &errs, Dir: dir}); code != exitOK || !strings.Contains(chk.String(), w1002) {
		t.Fatalf("the project has no warning of the lax package: exit %d\n%s", code, chk.String())
	}
	if code, out, e := decodeRun(dir, "--max-warnings", "0", decodeCbin); code != exitOK || e != "" || out == "" {
		t.Errorf("success with --max-warnings 0: exit %d, stderr %q", code, e)
	}
	decodeWrite(t, dir, "out/bad.cbin", []byte("not binary data at all, but over thirty-two bytes long"))
	for _, format := range []string{"text", "json"} {
		code, out, _ := decodeRun(dir, "--format", format, "out/bad.cbin")
		if code != exitErrors || strings.Contains(out, w1002) || strings.Contains(out, "warning[") || !strings.Contains(out, "0 warnings") && !strings.Contains(out, `"warnings":0`) {
			t.Errorf("%s: exit %d\n%s", format, code, out)
		}
	}
}

// CLI.md §3.20: the truncated counts of a refusal's summary hold no warnings.
func TestDecodeTruncatedWarnings(t *testing.T) {
	var out, errs bytes.Buffer
	opt := newOptions()
	opt.format = formatJSON
	inv := &invocation{ctx: context.Background(), env: Env{Stdout: &out, Stderr: &errs}, opt: opt}
	res := &canon.DecodeResult{Check: &canon.CheckResult{Summary: canon.Summary{Errors: 1, Warnings: 2, Truncated: []canon.Truncation{{Package: "a", Errors: 1, Warnings: 5}}}}}
	if code := inv.decodeFindings(res); code != exitErrors || !strings.Contains(out.String(), `"warnings":0`) || strings.Contains(out.String(), `"warnings":5`) {
		t.Errorf("exit %d\n%s", code, out.String())
	}
}

// CLI.md §3.20: a file under a declared root is named `@root/rest`, in the JSON line and in a finding; the project directory is `.`; a missing `../` path is a file that does not exist.
func TestDecodeRootAndDots(t *testing.T) {
	dir := decodeProject(t)
	roots := t.TempDir()
	rootFlag := "--root=out=" + filepath.ToSlash(roots)
	var out, errs bytes.Buffer
	if code := Main(context.Background(), []string{"build", rootFlag}, Env{Stdout: &out, Stderr: &errs, Dir: dir}); code != exitOK {
		t.Fatalf("build: exit %d\n%s%s", code, out.String(), errs.String())
	}
	good := filepath.ToSlash(filepath.Join(roots, "potions.cbin"))
	data, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	decodeWrite(t, roots, "bad.cbin", flip(magicAt, 0)(data))
	if code, line, _ := decodeRun(dir, rootFlag, "--format", "json", good); code != exitOK || !strings.Contains(line, `"file":"@out/potions.cbin"`) {
		t.Errorf("success: exit %d, line %.120s", code, line)
	}
	if code, text, _ := decodeRun(dir, rootFlag, filepath.ToSlash(filepath.Join(roots, "bad.cbin"))); code != exitErrors || !strings.Contains(text, "@out/bad.cbin:") {
		t.Errorf("refusal: exit %d\n%s", code, text)
	}
	decodeWrite(t, roots, "sub/keep.txt", []byte("x"))
	if code, _, e := decodeRun(dir, rootFlag, filepath.ToSlash(filepath.Join(roots, "sub"))); code != exitUsage || !strings.HasPrefix(e, "canon: @out/sub: ") {
		t.Errorf("a directory under a root: exit %d, stderr %q", code, e)
	}
	if code, _, e := decodeRun(dir, "."); code != exitUsage || !strings.HasPrefix(e, "canon: .: ") {
		t.Errorf("project directory: exit %d, stderr %q", code, e)
	}
	if code, _, e := decodeRun(filepath.Join(dir, "out"), "../missing.cbin"); code != exitUsage || !strings.Contains(e, "does not exist") {
		t.Errorf("missing ../ path: exit %d, stderr %q", code, e)
	}
}
