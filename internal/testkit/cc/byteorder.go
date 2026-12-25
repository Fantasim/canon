package cc

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
)

// ByteOrderPattern is one way of reading a file's bytes that a generated C reader has none of: Samples are texts it
// finds in a generated file, Fine texts it leaves alone there.
type ByteOrderPattern struct {
	Name          string
	Samples, Fine []string
	re, allowed   *regexp.Regexp
	// spared is allowed only in a file whose base name sparedIn matches.
	spared, sparedIn *regexp.Regexp
}

// finds are the matches in the code of the file name that no allowed form, anchored at a match's start, covers.
func (p ByteOrderPattern) finds(name, code string) []string {
	var out []string
	sparing := p.sparedIn != nil && p.sparedIn.MatchString(name)
	for _, loc := range p.re.FindAllStringIndex(code, -1) {
		at := code[loc[0]:]
		if p.allowed != nil && p.allowed.MatchString(at) || sparing && p.spared.MatchString(at) {
			continue
		}
		out = append(out, p.Name+": "+strings.TrimSpace(code[loc[0]:loc[1]]))
	}
	return out
}

// ByteOrderFaults are what ByteOrderPatterns find in the C text of the file at path (ADR-0031 §5.4).
func ByteOrderFaults(path, text string) []string {
	code := cppruntime.Code(text)
	var out []string
	for _, p := range ByteOrderPatterns {
		out = append(out, p.finds(filepath.Base(path), code)...)
	}
	return out
}

// PlantWideRead is header with its shared 32-bit read replaced by each of WideReads, none when header lacks it.
func PlantWideRead(header string) []string {
	if !strings.Contains(header, sharedRead) {
		return nil
	}
	out := slices.Clone(WideReads)
	for i, wrong := range out {
		out[i] = strings.Replace(header, sharedRead, wrong, 1)
	}
	return out
}
