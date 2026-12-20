package cppgen_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/memo"
)

const (
	// binFuzzExample is the acceptance package's directory (ADR-0028 section 10.2), relative to this package.
	binFuzzExample = "../../../examples/features/binary"
	// binFuzzPrefix is the acceptance package's directory under its project's root.
	binFuzzPrefix = "features/binary"
	// binFuzzProjectFile and binFuzzProjectText are the fuzz project's own project file: the acceptance package's asset type reads the resource root, which holds the one asset it names.
	binFuzzProjectFile = "project.canon"
	binFuzzProjectText = "project st {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n    resource: \"resource\"\n  }\n}\n"
	// binFuzzAsset is the committed fixture the package's asset type finds under the resource root, relative to this package and under it.
	binFuzzAsset = "Icon/Item/Itm_FaeryExperience.dds"
	// binFuzzAssets is the fixtures' resource directory.
	binFuzzAssets = "../../../examples/_fixtures/resource"
	// binFuzzSegmentSplit are the characters a hostile file's path is split at into segments.
	binFuzzSegmentSplit = "/._-"
	// binFuzzPkg is the package whose generated reader is fuzzed.
	binFuzzPkg = "features.binary"
	// binFuzzHostile is the acceptance package's hostile set, read when it exists (GOLDEN-BINVERDICT writes it).
	binFuzzHostile = "hostile"
	// binFuzzMutants is how many seeded mutants of each good file seed the corpus (ADR-0028 section 9.6).
	binFuzzMutants = 16
	// binFuzzRound is what -max_len is rounded up to a multiple of: it is the largest seed, the chunked file's, and its room.
	binFuzzRound = 4096
	// binFuzzEntry is the libFuzzer entry's template under testdata/binfuzz.
	binFuzzEntry = "entry.txt"
	// binFuzzMainOld and binFuzzMainNew rename the driver's main, which libFuzzer's own replaces.
	binFuzzMainOld = "int main(int argc, char** argv) {"
	binFuzzMainNew = "int CanonDriverMain(int argc, char** argv) {"
)

// binFuzzSkipped are the example's directories the fuzz project leaves out: its expected outputs, the stale-dependency package and the functions package.
var binFuzzSkipped = []string{"expected/", "staledep/", "fns/", "out/"}

// binFuzzOut matches an emit's output directory of the cpp target, relative to its file.
var binFuzzOut = regexp.MustCompile(`out: "(?:\.\./)?out/cpp/`)

// binFuzzEdit keeps of one source of the acceptance package what the reader fuzz needs: its bin and cpp emits (the cpp output under @out/cpp/, which brProject keeps) and no other emit.
func binFuzzEdit(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "emit ") && !strings.HasPrefix(line, "emit bin") && !strings.HasPrefix(line, "emit cpp") {
			continue
		}
		out = append(out, binFuzzOut.ReplaceAllString(line, `out: "@out/cpp/`))
	}
	return strings.Join(out, "\n")
}

// binFuzzSources are the acceptance package's sources by path under the project's root (features/binary/...), the skipped directories left out and each edited (binFuzzEdit), read once; the error of a file that cannot be read.
var binFuzzSources = sync.OnceValues(func() (map[string]string, error) {
	asset, err := os.ReadFile(filepath.Join(binFuzzAssets, filepath.FromSlash(binFuzzAsset)))
	if err != nil {
		return nil, err
	}
	out := map[string]string{binFuzzProjectFile: binFuzzProjectText, path.Join("resource", binFuzzAsset): string(asset)}
	err = filepath.WalkDir(binFuzzExample, func(p string, d fs.DirEntry, err error) error {
		rel, relErr := filepath.Rel(binFuzzExample, p)
		if err != nil || relErr != nil || d.IsDir() || path.Ext(p) != ".canon" && path.Ext(p) != ".json" {
			return errors.Join(err, relErr)
		}
		if slices.ContainsFunc(binFuzzSkipped, func(s string) bool { return strings.HasPrefix(filepath.ToSlash(rel), s) }) {
			return nil
		}
		data, err := os.ReadFile(p)
		if path.Ext(p) == ".canon" {
			data = []byte(binFuzzEdit(string(data)))
		}
		out[path.Join(binFuzzPrefix, filepath.ToSlash(rel))] = string(data)
		return err
	})
	return out, err
})

// binFuzzProject is the acceptance package, built in data mode; the test fails with the error of a source that cannot be read.
func binFuzzProject(t *testing.T) bdProject {
	t.Helper()
	sources, err := binFuzzSources()
	if err != nil {
		t.Fatal(err)
	}
	return bdProject{name: "fbin", sources: sources, pkg: binFuzzPkg, warn: true}
}

// binFuzzValues are the values the fuzz target picks among by its first byte: the acceptance package's, by name.
func binFuzzValues(t *testing.T) []string {
	t.Helper()
	return slices.Sorted(maps.Keys(bdProjectOf(t, binFuzzProject(t)).bins))
}

// binFuzzFiles are the seed files: for each value its good file, its directed hostile files (strict mode) and its mutants, each with binwire's verdict, and the files of the package's hostile directory when it exists.
func binFuzzFiles(t *testing.T) []bdFile {
	t.Helper()
	binFuzzSeedMemo.Do(t, "the seeds", func() {
		b, values := bdProjectOf(t, binFuzzProject(t)), binFuzzValues(t)
		binFuzzSeedFiles = append(bdFiles(t, b, binFuzzPkg, values, binFuzzMutants), binFuzzHostileFiles(t, b, values)...)
	})
	return binFuzzSeedFiles
}

// binFuzzSeedMemo and binFuzzSeedFiles memoise binFuzzFiles: the seeds' verdicts are computed once per test binary.
var (
	binFuzzSeedMemo  memo.Memo[struct{}]
	binFuzzSeedFiles []bdFile
)

// binFuzzHostileFiles are the .cbin files under binFuzzExample/hostile, at any depth (GOLDEN-BINVERDICT's layout is flat: `<package path>.<value>.<variant>.<operator>.cbin`; TestBinFuzzHostilePairing pins it), each read as the values its path names: a path segment, split at '/', '.', '_' and '-', that is a value's name; as every value when it names none. Each has binwire's verdict. The verdicts.txt `==` lines are not used.
func binFuzzHostileFiles(t *testing.T, b *brProject, values []string) []bdFile {
	t.Helper()
	dir := filepath.Join(binFuzzExample, binFuzzHostile)
	var out []bdFile
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != binExt {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		for _, name := range binFuzzNamed(values, filepath.ToSlash(rel)) {
			out = append(out, binFuzzFile(t, b, name, filepath.ToSlash(rel), data))
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return out
}

// binFuzzNamed are the values a hostile file's relative path names, or all of values when it names none.
func binFuzzNamed(values []string, rel string) []string {
	segments := strings.FieldsFunc(rel, func(r rune) bool { return strings.ContainsRune(binFuzzSegmentSplit, r) })
	var named []string
	for _, v := range values {
		if slices.Contains(segments, v) {
			named = append(named, v)
		}
	}
	if len(named) == 0 {
		return values
	}
	return named
}

// binFuzzFile is data read as value name of the fuzzed package, with binwire's verdict given the reader's held set.
func binFuzzFile(t *testing.T, b *brProject, name, label string, data []byte) bdFile {
	t.Helper()
	p := bdPackage(t, b, binFuzzPkg)
	_, v := b.value(t, binFuzzPkg, name)
	return bdFile{fmt.Sprintf("%s: %s", name, label), name, data, bdWant(t, p, v, data, brHeld(b.pkgs, p, nil))}
}

// binFuzzSelect is the fuzz input of a file: the value's position among values as one byte, then the file.
func binFuzzSelect(values []string, f bdFile) []byte {
	return append([]byte{byte(slices.Index(values, f.value))}, f.data...)
}

// binFuzzSplit is a fuzz input read as the entry reads it: the value its first byte picks and the file; false for an empty input.
func binFuzzSplit(values []string, in []byte) (value string, data []byte, ok bool) {
	if len(in) == 0 {
		return "", nil, false
	}
	return values[int(in[0])%len(values)], in[1:], true
}

// binFuzzValuesText is the C array body of the entry's values: each name quoted.
func binFuzzValuesText(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(quoted, ", ")
}
