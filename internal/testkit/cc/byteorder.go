package cc

import (
	"regexp"
	"slices"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
)

// ByteOrderPattern is one way of reading a file's bytes that a generated C reader has none of: Samples are texts it
// finds, Fine texts it leaves alone.
type ByteOrderPattern struct {
	Name          string
	Samples, Fine []string
	re, allowed   *regexp.Regexp
}

// finds are the matches in code that the allowed form, anchored at a match's start, does not cover.
func (p ByteOrderPattern) finds(code string) []string {
	var out []string
	for _, loc := range p.re.FindAllStringIndex(code, -1) {
		if p.allowed == nil || !p.allowed.MatchString(code[loc[0]:]) {
			out = append(out, p.Name+": "+strings.TrimSpace(code[loc[0]:loc[1]]))
		}
	}
	return out
}

// ByteOrderFaults are what the C text, comments aside, holds of ByteOrderPatterns, by pattern (ADR-0031 §5.4).
func ByteOrderFaults(text string) []string {
	code := cppruntime.Code(text)
	var out []string
	for _, p := range ByteOrderPatterns {
		out = append(out, p.finds(code)...)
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
