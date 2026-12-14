package progen_test

import (
	"path"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/progen"
)

const (
	dupDir      = "zzdup"       // the directory under another root a planted copy writes to
	outOption   = "out"         // the emit option naming where it writes
	pathSep     = "/"           // separates the elements of an out
	rootOpen    = "@"           // starts an out written under a named root
	extraValues = ", values: [" // opens the `values` option a planted emit adds
	extraEnd    = "]"           // closes it
	dupMinLets  = 2             // public lets a package needs for one emit to list a proper subset
)

// otherRoots are the roots a planted copy moves to, each mapped to a Go module (CODEGEN.md §2.8).
func otherRoots() []string { return []string{"features", "sovcommon"} }

// onceTarget tells a target of which a package declares one emit (CODEGEN.md §2.1, WIRE.md §8.6).
func onceTarget(name string) bool {
	return slices.Contains([]string{kindJSON, kindBin, kindText, emitViewTarget}, name)
}

// codeTarget tells a target of which a package may declare several emits (CODEGEN.md §2.1, DECISIONS 612).
func codeTarget(name string) bool { return slices.Contains([]string{kindGo, kindCpp, kindTS}, name) }

// CODEGEN.md §2.1, WIRE.md §8.6
func duplicateOnce(tg target) []progen.Site {
	return sitesOf(tg, func(d *syntax.EmitDecl) bool { return onceTarget(d.Target.Name) && aloneOnLine(tg, d) }, func(d *syntax.EmitDecl) progen.Site {
		_, e := span(tg, d)
		ts, te := span(tg, d.Target)
		return keeping(tg, repeatEmit(tg, d, ts, te, string(tg.src[te:e])), d.Target)
	})
}

// repeatEmit is a site writing a copy of d on a line after it, the focus being the copy of
// [fs, fe) and tail what follows that in the copy.
func repeatEmit(tg target, d *syntax.EmitDecl, fs, fe int, tail string) progen.Site {
	s, e := span(tg, d)
	return seq(1, insert(e, "\n"+string(tg.src[s:fs])), insert(e, string(tg.src[fs:fe])), insert(e, tail))
}

// CODEGEN.md §2.1, DECISIONS 612
func duplicateRoot(tg target) []progen.Site {
	return sitesOf(tg, func(d *syntax.EmitDecl) bool {
		return codeTarget(d.Target.Name) && option(d, outOption) != nil && aloneOnLine(tg, d)
	}, func(d *syntax.EmitDecl) progen.Site {
		out := option(d, outOption).Value
		_, e := span(tg, d)
		vs, ve := span(tg, out)
		return keeping(tg, repeatEmit(tg, d, vs, ve, string(tg.src[ve:e])), out)
	})
}

// CODEGEN.md §2.1, DECISIONS 612
func duplicateOptions(tg target) []progen.Site {
	return movedCopies(tg, "", func(d *syntax.EmitDecl) bool { return codeTarget(d.Target.Name) })
}

// CODEGEN.md §2.1, DECISIONS 612
func duplicateNamespace(tg target) []progen.Site {
	lets := publicLets(tg)
	if len(lets) < dupMinLets {
		return nil
	}
	return movedCopies(tg, extraValues+lets[0]+extraEnd, func(d *syntax.EmitDecl) bool {
		return d.Target.Name == kindCpp && option(d, "values") == nil && optionText(tg, d, "mode") != modeDefines
	})
}

// movedCopies are the sites repeating each emit keep accepts under a root no emit of its target
// uses, with extra written after the new out.
func movedCopies(tg target, extra string, keep func(*syntax.EmitDecl) bool) []progen.Site {
	return sitesOf(tg, func(d *syntax.EmitDecl) bool {
		return keep(d) && aloneOnLine(tg, d) && movedOut(tg, d) != ""
	}, func(d *syntax.EmitDecl) progen.Site {
		_, e := span(tg, d)
		ts, te := span(tg, d.Target)
		vs, ve := span(tg, option(d, outOption).Value)
		return keeping(tg, repeatEmit(tg, d, ts, te, string(tg.src[te:vs])+movedOut(tg, d)+extra+string(tg.src[ve:e])), d.Target)
	})
}

// movedOut is d's out written under a root no emit of d's target in its package uses, ending in
// the same element (the default Go package, the TS file); "" when d's out is no path under a root,
// or every root is used.
func movedOut(tg target, d *syntax.EmitDecl) string {
	if option(d, outOption) == nil {
		return ""
	}
	used, ok := usedRoots(tg, d.Target.Name)
	_, rest, found := strings.Cut(optionText(tg, d, outOption), pathSep)
	last := path.Base(rest)
	if !ok || !found || last == "." || last == pathSep {
		return ""
	}
	if strings.HasSuffix(rest, pathSep) {
		last += pathSep
	}
	for _, root := range otherRoots() {
		if !used[root] {
			return `"` + rootOpen + root + pathSep + dupDir + pathSep + last + `"`
		}
	}
	return ""
}

// usedRoots are the roots tg's package emits of kind write under (X for @X/..., as the harness gives each root its own directory); false on any other out.
func usedRoots(tg target, kind string) (map[string]bool, bool) {
	used := map[string]bool{}
	for _, p := range peers(tg) {
		for _, d := range emitsOf(p, kind) {
			root, _, ok := strings.Cut(strings.TrimPrefix(optionText(p, d, outOption), rootOpen), pathSep)
			if !strings.HasPrefix(optionText(p, d, outOption), rootOpen) || !ok {
				return nil, false
			}
			used[root] = true
		}
	}
	return used, true
}
