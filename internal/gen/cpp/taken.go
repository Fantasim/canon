package cppgen

import (
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// takenNames are the names the generated unit declares that a translated body can see, and those every body may write unqualified: a local of one gets a temporary's name (CODEGEN.md §3.4, §5.10). What a body does write is read from its text (translateBody), so a name missing here is still never hidden.
func (g *gen) takenNames() map[string]bool {
	if g.taken != nil {
		return g.taken
	}
	m := map[string]bool{}
	for _, n := range ir.CppWrittenIdents() {
		m[n] = true
	}
	for _, t := range g.p.Types {
		g.typeNames(t, m)
	}
	g.tableNames(m)
	for _, c := range g.p.Consts {
		m[g.pl.ConstName(c)] = true
	}
	for _, fn := range g.p.Fns {
		m[g.pl.FnName(fn)] = true
	}
	for _, me := range g.methods {
		m[g.pl.PureName(g.className(me.class), me.fn)] = true
	}
	m[g.pl.Upper()] = true
	g.taken = m
	return m
}

// typeNames adds a type's class, kind enum, enumerators and helpers.
func (g *gen) typeNames(t ir.Type, m map[string]bool) {
	name := g.pl.TypeName(t)
	m[name] = true
	switch x := t.(type) {
	case *ir.Enum:
		for _, e := range x.Members {
			m[g.pl.Enumerator(e)] = true
		}
		h := g.pl.EnumHelpers(name)
		for _, n := range []string{h.Members, h.FromWire, h.FromCode, h.Ordinal} {
			m[n] = true
		}
	case *ir.Variant:
		m[g.pl.KindName(x)] = true
		for _, c := range x.Cases {
			m[g.pl.CaseName(x, c)] = true
			m[g.pl.KindMember(c)] = true
			m[g.pl.AsName(c)] = true
		}
	case *ir.Record:
		m[g.pl.RowName(x)] = true
	}
}

// tableNames adds each container's class and, in a baked emit, each table's id enum and its FromWire (CODEGEN.md §5.3, §5.9).
func (g *gen) tableNames(m map[string]bool) {
	for _, v := range g.values {
		if ir.IsContainer(v) {
			m[g.pl.ContainerName(v)] = true
		}
	}
	if !g.baked() {
		return
	}
	for _, it := range g.idTables() {
		name := g.pl.IDName(it.rec)
		m[name] = true
		m[g.pl.EnumHelpers(name).FromWire] = true
	}
}

// bareNames are the identifiers lines write unqualified: outside string and character literals and comments, not after `::` or `.`, not a label (CODEGEN.md §3.4). A name after `->` counts: a body writes `->` only before a lambda's return type.
func bareNames(lines []string) map[string]bool {
	out := map[string]bool{}
	for _, l := range lines {
		for i := 0; i < len(l); {
			i = scanToken(l, i, out)
		}
	}
	return out
}

// scanToken reads the token of line l at i, adds it to out when it is a name written bare, and returns where the next one starts; a number is one token with its suffix (`1e5f`).
func scanToken(l string, i int, out map[string]bool) int {
	switch c := l[i]; {
	case c == '"' || c == '\'':
		return quotedEnd(l, i)
	case strings.HasPrefix(l[i:], commentStart):
		return len(l)
	case wordByte(c):
		j := wordEnd(l, i)
		if !digitByte(c) && !qualifiedBefore(l[:i]) && !labelAt(l[:i], l[j:]) {
			out[l[i:j]] = true
		}
		return j
	default:
		return i + 1
	}
}

// quotedEnd is where the literal opening at l[i] ends, past its closing quote.
func quotedEnd(l string, i int) int {
	for j := i + 1; j < len(l); j++ {
		switch l[j] {
		case '\\':
			j++
		case l[i]:
			return j + 1
		}
	}
	return len(l)
}

// wordEnd is where the word or number starting at l[i] ends; a `'` between a number's digits is a separator (`1'000`), not a character literal.
func wordEnd(l string, i int) int {
	j := i + 1
	for j < len(l) && (wordByte(l[j]) || digitByte(l[i]) && l[j] == '\'' && j+1 < len(l) && wordByte(l[j+1])) {
		j++
	}
	return j
}

func wordByte(c byte) bool {
	return c == '_' || digitByte(c) || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

func digitByte(c byte) bool { return '0' <= c && c <= '9' }

// qualifiedBefore reports a name that follows `::` or `.`: C++ does not look it up where the body stands.
func qualifiedBefore(before string) bool {
	b := strings.TrimRight(before, space)
	return strings.HasSuffix(b, scopeSep) || strings.HasSuffix(b, memberAccess)
}

// labelAt reports a label, after `goto` or, at a statement's start, before one `:`: labels have a namespace of their own.
func labelAt(before, after string) bool {
	return afterGoto(before) || statementStart(before) && strings.HasPrefix(after, labelMark) && !strings.HasPrefix(after, scopeSep)
}

// afterGoto reports a `goto` word, not the end of a longer name, last in before.
func afterGoto(before string) bool {
	b := strings.TrimRight(before, space)
	if !strings.HasSuffix(b, gotoWord) {
		return false
	}
	k := len(b) - len(gotoWord)
	return k == 0 || !wordByte(b[k-1])
}

// statementStart reports nothing, or the end of a statement or a block, last in before.
func statementStart(before string) bool {
	b := strings.TrimRight(before, space)
	return b == "" || strings.HasSuffix(b, ";") || strings.HasSuffix(b, "{") || strings.HasSuffix(b, "}")
}
