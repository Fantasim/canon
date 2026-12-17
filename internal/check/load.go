package check

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// load types a `load` form (WIRE.md §6.1).
func (c *checker) load(env *env, e *syntax.LoadExpr, want types.Type) types.Type {
	if c.binaryPath(e) { // E7007 binaryData is the checker's, alone, evaluated or not, before any option is typed (WIRE.md §6.2, DECISIONS 698)
		c.refuseBinary(env, e)
		return types.ErrorType
	}
	c.loadArgs(env, e)
	if !c.literalPath(env, e) {
		return types.ErrorType
	}
	form := loadForm
	if e.Method != nil {
		form = e.Method.Name
	}
	switch form {
	case loadDefines:
		return &types.TableType{Elem: types.DefineType}
	case loadText:
		return c.loadText(env, e, want)
	}
	if want == nil {
		c.report(env, diag.E7002.At(env.span(e)))
		return types.ErrorType
	}
	if holds(want, types.Error) {
		return want
	}
	if !c.loadFits(e, form, want) {
		label := loadName
		if form != loadForm {
			label += dot + form
		}
		c.report(env, diag.E7116.At(env.span(e), label, want))
		return types.ErrorType
	}
	return want
}

// literalPath is E7008 for a load whose path is no positional string literal without interpolation,
// raw or not, at the path or, without one, at the load: the one form load reads (DECISIONS 330).
// A path holding a lexer error has the error type: not judged (DECISIONS 215).
func (c *checker) literalPath(env *env, e *syntax.LoadExpr) bool {
	if len(e.Args) == 0 || e.Args[0].Name != nil {
		c.report(env, diag.E7008.At(env.span(e)))
		return false
	}
	if c.lexError(e.Args[0].Value) {
		return false
	}
	if s, ok := e.Args[0].Value.(syntax.StrLit); ok {
		if _, literal := LiteralText(s); literal {
			return true
		}
	}
	c.report(env, diag.E7008.At(env.span(e.Args[0].Value)))
	return false
}

// loadFits reports whether a load form can build want, else E7116 (WIRE.md §6.1, §6.2, §6.5, §6.6, §5.9).
func (c *checker) loadFits(e *syntax.LoadExpr, form string, want types.Type) bool {
	switch form {
	case loadCSV:
		return types.CSVFits(hasHeader(e), want)
	case loadForm:
		k := want.Base().Kind()
		return k != types.Range && k != types.Func && types.FormatFits(c.loadFormat(e, true), hasHeader(e), want)
	default:
		return dirFits(c.loadFormat(e, false), want)
	}
}

// binaryPath reports a load whose literal path or pattern ends in .cbin, in any letter case (WIRE.md §6.2).
func (c *checker) binaryPath(e *syntax.LoadExpr) bool {
	return types.IsBinaryDataPath(c.pathText(e))
}

// pathText is the literal text of a load's positional path, empty when it is no sound literal (E7008, a lexer error).
func (c *checker) pathText(e *syntax.LoadExpr) string {
	if len(e.Args) == 0 || e.Args[0].Name != nil || c.lexError(e.Args[0].Value) {
		return ""
	}
	s, ok := e.Args[0].Value.(syntax.StrLit)
	if !ok {
		return ""
	}
	if text, literal := LiteralText(s); literal {
		return text
	}
	return ""
}

// refuseBinary is E7007 binaryData for a load of a .cbin path, shown in the display form the loader uses (WIRE.md §2.3); a path the resolver refuses (E7001, E7003) is that finding alone. Only the path is typed: the options are not judged (DECISIONS 698).
func (c *checker) refuseBinary(env *env, e *syntax.LoadExpr) {
	written := c.pathText(e)
	c.expr(env.constant(diag.KindConstValue), e.Args[0].Value, types.StringType)
	span := env.span(e)
	display := written
	if c.declaredLayout(env.pkg) != nil {
		p, ok := c.resolveOut(env, written, span, scratchBag(env))
		if !ok {
			c.emit(env, func(bag *diag.Bag) { c.resolveOut(env, written, span, bag) })
			c.counted(env)
			return
		}
		display = p.Display
	}
	c.report(env, diag.E7007.AtBinaryData(span, display))
}

// loadFormat is the format `format:` names, else when byPath its path literal's extension's (WIRE.md §6.2).
func (c *checker) loadFormat(e *syntax.LoadExpr, byPath bool) types.LoadFormat {
	for _, a := range e.Args {
		if id, ok := a.Value.(*syntax.IdentExpr); ok && a.Name != nil && a.Name.Name == optionFormat {
			return types.FormatNamed(id.Name)
		}
	}
	if !byPath || len(e.Args) == 0 || e.Args[0].Name != nil {
		return types.FormatUnknown
	}
	s, ok := e.Args[0].Value.(syntax.StrLit)
	if !ok || !interpolationFree(e.Args[0].Value) || c.lexError(e.Args[0].Value) {
		return types.FormatUnknown
	}
	return types.FormatOfPath(constText(s))
}

// dirFits is a list, keyed list or table, never an optional, of what one file of format builds with no header (WIRE.md §6.5).
func dirFits(f types.LoadFormat, t types.Type) bool {
	switch b := t.Base().(type) {
	case *types.ListType:
		return types.FormatFits(f, false, b.Elem)
	case *types.TableType:
		return types.FormatFits(f, false, b.Elem)
	default:
		return false
	}
}

// loadText is `load.text(path)`: a String, or an alias or refinement of it (WIRE.md §6.1).
func (c *checker) loadText(env *env, e *syntax.LoadExpr, want types.Type) types.Type {
	if want == nil || holds(want, types.Error) {
		return types.StringType
	}
	if want.Base().Kind() != types.String {
		c.report(env, diag.E7116.At(env.span(e), loadName+dot+loadText, want))
		return types.ErrorType
	}
	return want
}

// hasHeader reports `header: true` among a load's options.
func hasHeader(e *syntax.LoadExpr) bool {
	return slices.ContainsFunc(e.Args, func(a *syntax.Arg) bool {
		b, ok := a.Value.(*syntax.BoolLit)
		return a.Name != nil && a.Name.Name == optionHeader && ok && b.Value
	})
}

// loadArgs types the path and options of a load as constants: strings, Bool flags, and the
// format symbol, which is never resolved in scope.
func (c *checker) loadArgs(env *env, e *syntax.LoadExpr) {
	ce := env.constant(diag.KindConstValue)
	for _, a := range e.Args {
		name := ""
		if a.Name != nil {
			name = a.Name.Name
		}
		switch name {
		case optionFormat:
			if id, ok := a.Value.(*syntax.IdentExpr); ok {
				c.info.Symbols[id] = true
				c.info.Types[id] = types.StringType
				continue
			}
			c.expr(ce, a.Value, types.StringType)
		case optionPartial, optionHeader:
			c.expr(ce, a.Value, types.BoolType)
		default:
			c.expr(ce, a.Value, types.StringType)
		}
	}
}
