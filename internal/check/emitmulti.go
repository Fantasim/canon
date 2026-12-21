package check

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
)

// emitWords are an emit's one-word options, defaulted, compared as a whole: the mode, Go's package, C++'s namespace, C's prefix and header (CODEGEN.md §2.1).
type emitWords struct {
	mode, pkg, ns, prefix, header string
}

// emitSignature is an emit's options but out, defaulted, values and open as sorted sets (CODEGEN.md §2.1).
type emitSignature struct {
	emitWords
	values, open []string
}

// emitGroupRule is one E8002 rule over the emits of one code target, in order; it marks the emits
// it refuses, which no later rule compares.
type emitGroupRule func(c *checker, group []emitSite, refused []bool)

// checkEmitGroups judges the emits of each target together (E8002), recording those it refuses (CODEGEN.md §2.1, DECISIONS 612).
func (c *checker) checkEmitGroups(sites []emitSite) {
	for _, group := range byTarget(sites) {
		refused := make([]bool, len(group))
		switch target := group[0].target; {
		case oneEmitTargets[target] || target == TargetView:
			c.emitsOnce(group, refused)
		default:
			for _, rule := range codeGroupRules {
				rule(c, group, refused)
			}
		}
		for i, s := range group {
			if refused[i] {
				c.info.RefusedEmits[s.decl] = true
			}
		}
	}
}

// byTarget are the sites grouped by target, each group in the sites' order, the groups in the
// order of their first emit.
func byTarget(sites []emitSite) [][]emitSite {
	var groups [][]emitSite
	for _, s := range sites {
		i := slices.IndexFunc(groups, func(g []emitSite) bool { return g[0].target == s.target })
		if i < 0 {
			groups = append(groups, nil)
			i = len(groups) - 1
		}
		groups[i] = append(groups[i], s)
	}
	return groups
}

// emitsOnce is E8002 `once` (json, bin, text) or `view` at each emit after the first (CODEGEN.md §2.1, WIRE.md §8.6).
func (c *checker) emitsOnce(group []emitSite, refused []bool) {
	for i, s := range group[1:] {
		at, pkg := s.env.span(s.decl.Target), s.env.pkg.path
		if s.target == TargetView {
			c.report(s.env, diag.E8002.AtView(at, pkg))
		} else {
			c.report(s.env, diag.E8002.AtOnce(at, pkg, s.target))
		}
		refused[i+1] = true
	}
}

// heldRoot is the first copy under an owning root, and the index of its emit.
type heldRoot struct {
	display string
	emit    int
}

// emitsShareRoot is E8002 `root` at a copy under a root another emit's copy holds; one emit's are `outRoot`'s (CODEGEN.md §2.1, DECISIONS 270).
func (c *checker) emitsShareRoot(group []emitSite, refused []bool) {
	first := map[string]heldRoot{}
	for i, s := range group {
		for _, cp := range c.copyRoots(s.env, s.target, s.out) {
			prev, held := first[cp.owner]
			switch {
			case !held:
				first[cp.owner] = heldRoot{display: cp.display, emit: i}
			case prev.emit != i:
				c.report(s.env, diag.E8002.AtRoot(s.env.span(cp.at), prev.display, cp.display, RootLabel(c.proj, cp.owner), s.target))
				refused[i] = true
			}
		}
	}
}

// emitsSameOptions is E8002 `options` at an emit whose defaulted options equal an earlier one's (CODEGEN.md §2.1).
func (c *checker) emitsSameOptions(group []emitSite, refused []bool) {
	var kept []emitSignature
	for i, s := range group {
		if refused[i] {
			continue
		}
		sig, known := c.defaultedOptions(s)
		switch {
		case !known:
		case slices.ContainsFunc(kept, sig.equal):
			c.report(s.env, diag.E8002.AtOptions(s.env.span(s.decl.Target), s.env.pkg.path, s.target))
			refused[i] = true
		default:
			kept = append(kept, sig)
		}
	}
}

// emitsShareNamespace is E8002 `namespace` at a cpp emit outside defines mode declaring an earlier one's namespace (CODEGEN.md §2.1).
func (c *checker) emitsShareNamespace(group []emitSite, refused []bool) {
	declared := map[string]bool{}
	for i, s := range group {
		if refused[i] || s.target != TargetCpp || definesMode(s.decl, s.target) {
			continue
		}
		ns, known := c.emitNamespace(s)
		switch {
		case !known || !cppNamespace(ns) || reservedNamespace(ns) || cLibraryName(ns):
		case declared[ns]:
			c.report(s.env, diag.E8002.AtNamespace(s.env.span(s.decl.Target), s.env.pkg.path, ns))
			refused[i] = true
		default:
			declared[ns] = true
		}
	}
}

// defaultedOptions is s's signature: mode baked when absent, values every public let when absent,
// Go's package from out, C++'s namespace and C's prefix from the package path, C's header inline; a defines emit takes out and mode
// alone. False when an option's value is not one check reads (E8009 or E1132 there).
func (c *checker) defaultedOptions(s emitSite) (emitSignature, bool) {
	mode, known := emitModeWord(s.decl, s.target)
	if !known || definesMode(s.decl, s.target) {
		return emitSignature{emitWords: emitWords{mode: mode}}, known
	}
	values, valuesKnown := c.valueSet(s)
	open, openKnown := nameSet(EmitOption(s.decl, OptOpen))
	sig := emitSignature{emitWords: emitWords{mode: mode}, values: values, open: open}
	nameKnown := true
	switch s.target {
	case TargetGo:
		sig.pkg, nameKnown = c.emitPackage(s)
	case TargetCpp:
		sig.ns, nameKnown = c.emitNamespace(s)
	case TargetC:
		sig.prefix, sig.header, nameKnown = c.cOptions(s)
	}
	return sig, valuesKnown && openKnown && nameKnown
}

// equal reports two signatures alike.
func (a emitSignature) equal(b emitSignature) bool {
	return a.emitWords == b.emitWords && slices.Equal(a.values, b.values) && slices.Equal(a.open, b.open)
}

// valueSet is the set an emit's values select: the names listed, or every public let when absent.
func (c *checker) valueSet(s emitSite) ([]string, bool) {
	x := EmitOption(s.decl, OptValues)
	if x == nil {
		return slices.Compact(slices.Sorted(slices.Values(publicLetNames(s.env.pkg)))), true
	}
	return nameSet(x)
}

// nameSet is the sorted set of the bare words of a list option; an absent option is the empty set,
// and false for anything but a list of words.
func nameSet(x syntax.Expr) ([]string, bool) {
	if x == nil {
		return nil, true
	}
	list, ok := x.(*syntax.ListLit)
	if !ok {
		return nil, false
	}
	names := make([]string, 0, len(list.Elems))
	for _, el := range list.Elems {
		id, isName := el.(*syntax.IdentExpr)
		if !isName {
			return nil, false
		}
		names = append(names, id.Name)
	}
	slices.Sort(names)
	return slices.Compact(names), true
}

// emitPackage is a go emit's package: written, or the last element of its first entry that
// resolves; false when neither is known (an out that does not resolve is the resolver's, DECISIONS 215).
func (c *checker) emitPackage(s emitSite) (string, bool) {
	if x := EmitOption(s.decl, OptPackage); x != nil {
		return c.writtenString(x)
	}
	for _, en := range s.out.entries {
		if name, known := c.lastElement(s.env, en.text); known {
			return name, true
		}
	}
	return "", false
}

// emitNamespace is a cpp emit's namespace: written, or the package path with . → ::.
func (c *checker) emitNamespace(s emitSite) (string, bool) {
	if x := EmitOption(s.decl, OptNamespace); x != nil {
		return c.writtenString(x)
	}
	return strings.ReplaceAll(s.env.pkg.path, dot, cppScope), true
}

// writtenString is the text of a constant string option; false for any other value and for a
// literal whose text a lexical error made up (DECISIONS 215).
func (c *checker) writtenString(x syntax.Expr) (string, bool) {
	s, ok := x.(syntax.StrLit)
	if !ok || c.lexError(x) || !interpolationFree(x) {
		return "", false
	}
	return constText(s), true
}
