package check

import (
	"regexp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
)

var (
	cPrefixRe   = regexp.MustCompile(cPrefixPattern)
	cReservedRe = regexp.MustCompile(cReservedPattern)
)

// cPrefixForm reports a prefix of CN-01's form: words of letters and digits joined by _, starting with a letter, neither canon nor beginning with canon_, nor beginning with a shape C17 §7.31 reserves (CODEGEN.md §3.3, DECISIONS 722).
func cPrefixForm(p string) bool {
	return cPrefixRe.MatchString(p) && p != canonWord && !strings.HasPrefix(p, canonWord+underscore) && !cReservedRe.MatchString(p)
}

// defaultCPrefix is the prefix of an emit c that writes none: the package path with . → _ (CODEGEN.md §3.3 CN-01).
func defaultCPrefix(pkg string) string { return strings.ReplaceAll(pkg, dot, underscore) }

// cPrefixFinding is E8009 `cPrefix` at at for a prefix CN-01 refuses, written or the default (CODEGEN.md §3.3, DECISIONS 734).
func (c *checker) cPrefixFinding(env *env, at syntax.Node, prefix string) {
	if !cPrefixForm(prefix) {
		c.report(env, diag.E8009.AtCPrefix(env.span(at), prefix))
	}
}

// defaultCPrefixFinding judges the default prefix of an emit c as a written one, at its target word, its value the derived prefix (CODEGEN.md §3.3 CN-01, DECISIONS 734).
func (c *checker) defaultCPrefixFinding(env *env, e *syntax.EmitDecl) {
	c.cPrefixFinding(env, e.Target, defaultCPrefix(env.pkg.path))
}

// emitHeader is `header: word`, inline or stable (E8009 `cHeader`): a bare word never looked up in scope, as mode (E8009 `kind` with HeaderName otherwise; CODEGEN.md §2.1, DECISIONS 734).
func (c *checker) emitHeader(env *env, fi *syntax.FieldItem, target string) {
	id, ok := fi.Value.(*syntax.IdentExpr)
	if !ok {
		c.report(env, diag.E8009.AtKind(env.span(fi.Value), fi.Name.Name, target, diag.KindHeaderName))
		return
	}
	if !slices.Contains(cHeaders, id.Name) {
		c.report(env, diag.E8009.AtCHeader(env.span(id), id.Name))
	}
}

// emitHeaderWord is an emit's header, inline when absent; false for a value that is no header word (E8009 there).
func emitHeaderWord(e *syntax.EmitDecl) (string, bool) {
	opt := EmitOption(e, OptCHeader)
	if opt == nil {
		return headerInline, true
	}
	id, ok := opt.(*syntax.IdentExpr)
	if !ok || !slices.Contains(cHeaders, id.Name) {
		return "", false
	}
	return id.Name, true
}

// emitPrefix is a c emit's prefix: written, or the package path with . → _; false for a written value check does not read.
func (c *checker) emitPrefix(s emitSite) (string, bool) {
	if x := EmitOption(s.decl, OptPrefix); x != nil {
		return c.writtenString(x)
	}
	return defaultCPrefix(s.env.pkg.path), true
}

// cOptions are a c emit's prefix and header, defaulted, for E8002 `options` (CODEGEN.md §2.1); false when either is not read.
func (c *checker) cOptions(s emitSite) (string, string, bool) {
	prefix, prefixKnown := c.emitPrefix(s)
	header, headerKnown := emitHeaderWord(s.decl)
	return prefix, header, prefixKnown && headerKnown
}

// emitsSharePrefix is E8002 `prefix` at a c emit whose prefix, written or the default, an earlier one uses: a program linking both would hold two definitions of one symbol; a prefix CN-01 refuses is not compared, as a namespace E8009 refuses (CODEGEN.md §2.1, §8a.1 CS-03, DECISIONS 736).
func (c *checker) emitsSharePrefix(group []emitSite, refused []bool) {
	used := map[string]bool{}
	for i, s := range group {
		if refused[i] || s.target != TargetC {
			continue
		}
		prefix, known := c.emitPrefix(s)
		switch {
		case !known || !cPrefixForm(prefix):
		case used[prefix]:
			c.report(s.env, diag.E8002.AtPrefix(s.env.span(s.decl.Target), s.env.pkg.path, prefix))
			refused[i] = true
		default:
			used[prefix] = true
		}
	}
}
