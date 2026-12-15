package tsgen

import (
	"fmt"
	"regexp"
)

// A read is closed when its text is a call or an index of a name and `$c` is the only `$` name in it.
var (
	binClosedStart = regexp.MustCompile(binClosedPat)
	binDollarName  = regexp.MustCompile(binDollarPat)
)

// binConst is the name of the module constant holding text, made once per text under prefix: `const <name><typ> = <text>;`.
func (g *gen) binConst(prefix, typ, text string) string {
	key := prefix + text
	if name, ok := g.hoisted[key]; ok {
		return name
	}
	name := fmt.Sprintf(binConstName, prefix, len(g.hoisted))
	g.hoisted[key] = name
	g.add(fmt.Sprintf(binConstFormat, name, typ, text))
	return name
}

// binBitList is one array argument of bit indices: `, $bitsN`, the array a constant of the module so that no row builds it (BINARY.md §6.3).
func (g *gen) binBitList(bits []string) string {
	return listSep + g.binConst(binBitsPrefix, binBitsType, lbracket+joinArgs(bits)+rbracket)
}

// binRead is c as a lambda: a read that holds nothing of its row (no statement, only its cursor among the `$` names) is a constant of the module, made once, not a closure per value.
func (g *gen) binRead(c binCode) string {
	if len(c.stmts) > 0 || !binClosedStart.MatchString(c.expr) {
		return c.lambda()
	}
	for _, name := range binDollarName.FindAllString(c.expr, -1) {
		if name != binCursorArg {
			return c.lambda()
		}
	}
	return g.binConst(binReadPrefix, "", fmt.Sprintf(binTypedLambda, c.expr))
}
