package ir

import (
	"slices"
	"strings"
	"unicode"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
)

// ShellVarKind is the shape of a variable a bash or env file writes (SHELL.md SH-09, SH-11).
type ShellVarKind uint8

// ShellKeyForm is how an associative array's keys, and a _KEYS array's elements, are read from their collection (SHELL.md SH-11).
type ShellKeyForm uint8

// ShellPlan is a bash or env emit's selection and the names its file writes, with their problems (PlanShellNames).
type ShellPlan struct {
	Decls    []ShellDecl // the selection: every public const, then every public let, each by declaration order, or values' order
	p        *Package
	e        *Emit
	problems []GoNameProblem
	parts    [][]*shellPart // per declaration, the parts SH-13 refuses that its walk met, outermost first on each path (E8019, E8151)
}

// ShellDecl is one selected declaration and the names its shell form writes.
type ShellDecl struct {
	Const *Const     // a selected const, or nil
	Value *Value     // a selected let, or nil
	Vars  []ShellVar // its names in file order (SH-07); empty when its form writes nothing
}

// ShellVar is one name a file writes, with what gen/sh needs to write its lines from the declaration's value alone (SH-09-SH-12).
type ShellVar struct {
	Name   string       // the full name, prefix included (SH-14)
	Origin string       // the Canon origin E8005 and E8011 name: "<decl>" or "<decl>.<field>…"
	Outer  []int        // field positions (value.Record.Fields, declaration order) from the declaration's value to the collection, for ShellIndexed, ShellAssoc, ShellKeys, ShellLen and ShellRetired; to the leaf, for ShellScalar; empty when that is the declaration's value itself
	Inner  []int        // field positions from the collection's element record to the leaf, for ShellIndexed and ShellAssoc of a collection of records; empty otherwise
	Kind   ShellVarKind // ShellScalar, ShellIndexed, ShellAssoc, ShellKeys, ShellLen, ShellRetired (SH-09, SH-11)
	Key    ShellKeyForm // ShellAssoc and ShellKeys: ShellKeyEntry (a table's key), ShellKeyField (a keyed list's key field), ShellKeyMap (a map's key, by its key type); ShellKeyNone otherwise
}

// shellPart is a part of a type SH-13 refuses: E8019's kind pair; E8151's row (noForm), with the part's origin and its steps from the declaration's type; or a dependent type with a branch SH-09 cannot write (E8017).
type shellPart struct {
	what, way diag.Kind
	noForm    bool
	origin    string
	steps     []shellStep
	dep       *Dependent
	branch    *Branch
}

// shellRefusal is why stage E refuses a string of a bash or env file (SH-25).
type shellRefusal uint8

// PlanShellNames is the plan of p's bash or env emit e (SHELL.md SH-04, SH-07-SH-18): the selection and every name its file writes, in file order, with every problem of its names; stage E reports E8005 shell and E8011 shellName, derived and shellReserved from it, and gen/sh writes every line from it, never deriving a name.
func PlanShellNames(p *Package, e *Emit) *ShellPlan {
	pl := &ShellPlan{p: p, e: e}
	for _, d := range shellSelection(p, e) {
		w := shellWalker{env: e.Target == TargetEnv}
		w.walk(d.typeRef(), shellAt{name: e.Prefix + check.ConvertCase(d.name(), upperSnake), origin: d.name()})
		d.Vars = w.vars
		pl.Decls = append(pl.Decls, d)
		pl.parts = append(pl.parts, w.parts)
	}
	pl.problems = shellProblems(pl.Decls, e.Target)
	return pl
}

// Problems are the plan's problems, in file order, as CppNamePlan.Problems.
func (pl *ShellPlan) Problems() []GoNameProblem { return pl.problems }

// shellSelection is what e selects (SH-04): every public const, then every public let, each in declaration order, without values; else values' names in its order, each once, a name no public const or let has (check's E8009) left out.
func shellSelection(p *Package, e *Emit) []ShellDecl {
	var out []ShellDecl
	if e.Values == nil {
		for _, c := range p.Consts {
			out = append(out, ShellDecl{Const: c})
		}
		for _, v := range p.Values {
			out = append(out, ShellDecl{Value: v})
		}
		return out
	}
	for i, name := range e.Values {
		if d, ok := shellDeclNamed(p, name); ok && !slices.Contains(e.Values[:i], name) {
			out = append(out, d)
		}
	}
	return out
}

// shellDeclNamed is the public const or let of p named name.
func shellDeclNamed(p *Package, name string) (ShellDecl, bool) {
	if i := slices.IndexFunc(p.Consts, func(c *Const) bool { return c.Name == name }); i >= 0 {
		return ShellDecl{Const: p.Consts[i]}, true
	}
	if i := slices.IndexFunc(p.Values, func(v *Value) bool { return v.Name == name }); i >= 0 {
		return ShellDecl{Value: p.Values[i]}, true
	}
	return ShellDecl{}, false
}

func (d ShellDecl) name() string {
	if d.Const != nil {
		return d.Const.Name
	}
	return d.Value.Name
}

func (d ShellDecl) typeRef() TypeRef {
	if d.Const != nil {
		return d.Const.Type
	}
	return d.Value.Type
}

// item is the IR node a finding about d locates: its *Const or *Value.
func (d ShellDecl) item() any {
	if d.Const != nil {
		return d.Const
	}
	return d.Value
}

// shellProblems are the problems of decls' names for target t, in file order (SH-15-SH-17): each name's own, then a name met before, which collides with the first that wrote it.
func shellProblems(decls []ShellDecl, t Target) []GoNameProblem {
	var out []GoNameProblem
	first := map[string]int{} // a name, to the index of its first var in vars
	var vars []ShellVar
	var items []any
	for _, d := range decls {
		for _, v := range d.Vars {
			if pr, bad := shellNameProblem(d, v, t); bad {
				out = append(out, pr)
			}
			if i, seen := first[v.Name]; seen {
				out = append(out, GoNameProblem{Kind: ShellCollision, Name: v.Name, First: vars[i].Origin, Origin: v.Origin, Item: d.item(), FirstItem: items[i]})
				continue
			}
			first[v.Name] = len(vars)
			vars, items = append(vars, v), append(items, d.item())
		}
	}
	return out
}

// shellNameProblem is what is wrong with v's name in a file of target t, the first of SH-15's and SH-17's rules it breaks: a leading digit or no name comes from the declaration (shellName), another character from a wire name (derived), then the target's reserved names.
func shellNameProblem(d ShellDecl, v ShellVar, t Target) (GoNameProblem, bool) {
	pr := GoNameProblem{Name: v.Name, Origin: v.Origin, Item: d.item()}
	switch {
	case v.Name == "" || unicode.IsDigit(rune(v.Name[0])):
		pr.Kind, pr.Origin = ShellNameStart, d.name()
	case !identPattern.MatchString(v.Name):
		pr.Kind = ShellNameChar
	case shellReserved(t, v.Name):
		pr.Kind = ShellReservedName
	default:
		return pr, false
	}
	return pr, true
}

// shellReserved reports name reserved in a file of target t (SH-17): a name of its list, or one a prefix of its list starts.
func shellReserved(t Target, name string) bool {
	return slices.ContainsFunc(shellReservedNames()[t], func(r string) bool {
		return name == r || strings.HasSuffix(r, underscore) && strings.HasPrefix(name, r)
	})
}
