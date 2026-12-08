package tsgen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binCheck is a value its record or case judges at its end (BINARY.md §6.3): the wire paths in the record its arguments read that can read none (noneArg); for a dependent value whose discriminant is a path in the record, that path, which its tag must equal (armMismatch); its site.
type binCheck struct {
	nones [][]string
	disc  []string
	site  binSite
}

// binNest is where a dependent type's reader numbers the values of its arms that their record judges (BINARY.md §6.3): from its parameter `$k`, in reading order, each dependent one followed by its own; next is the next number's offset.
type binNest struct{ next int }

// id is the next value's number, and the number its own dependent reader starts at; it takes 1 + size of them.
func (n *binNest) id(size int) (id, base string) {
	off := n.next
	n.next += 1 + size
	return binNestParam + plusSep + strconv.Itoa(off), binNestParam + plusSep + strconv.Itoa(off+1)
}

// binPos is a value of a dependent type's arm its record judges: one whose type an argument reading none makes Never, or a dependent one; levels are its site's steps from the dependent value.
type binPos struct {
	t      ir.TypeRef
	dep    *ir.Dependent
	levels []binwire.Level
}

// binArmPositions are those values of d's arms, in reading order (the order its reader numbers them); none for a dependent type whose arms hold itself, whose numbers could not be bounded.
func binArmPositions(d *ir.Dependent) []binPos {
	var out []binPos
	for _, b := range d.Branches {
		binWalkPositions(b.Type, nil, &out)
	}
	if binHoldsItself(out, map[*ir.Dependent]bool{d: true}) {
		return nil
	}
	return out
}

// binHoldsItself reports positions that reach a dependent type of open through their arms.
func binHoldsItself(ps []binPos, open map[*ir.Dependent]bool) bool {
	for _, p := range ps {
		if p.dep == nil {
			continue
		}
		if open[p.dep] {
			return true
		}
		var inner []binPos
		for _, b := range p.dep.Branches {
			binWalkPositions(b.Type, nil, &inner)
		}
		open[p.dep] = true
		held := binHoldsItself(inner, open)
		delete(open, p.dep)
		if held {
			return true
		}
	}
	return false
}

// binWalkPositions adds the positions in a value of t, its own first, then those of its elements, keys and values, but not those of a record's or variant's, which judges its own.
func binWalkPositions(t ir.TypeRef, levels []binwire.Level, out *[]binPos) {
	if len(t.NoneArgs) > 0 {
		*out = append(*out, binPos{t: t, levels: levels})
	}
	down := func(e *ir.TypeRef, l binwire.Level) {
		if e != nil {
			binWalkPositions(*e, append(slices.Clone(levels), l), out)
		}
	}
	switch t.Kind {
	case types.TypeApp:
		d, _ := t.Named.(*ir.Dependent)
		*out = append(*out, binPos{t: t, dep: d, levels: levels})
	case types.List:
		down(t.Elem, binwire.LevelElem)
	case types.Map, types.DepMap:
		down(t.Key, binwire.LevelKey)
		down(t.Elem, binwire.LevelValue)
	case types.Optional, types.LitUnion:
		if t.Elem != nil {
			binWalkPositions(*t.Elem, levels, out)
		}
	default:
	}
}

// binNestSize is how many numbers d's reader takes for its arms' values.
func binNestSize(d *ir.Dependent) int {
	n := 0
	for _, p := range binArmPositions(d) {
		n++
		if p.dep != nil {
			n += binNestSize(p.dep)
		}
	}
	return n
}

// pathIn is the wire path in the current record that argument i of args reads (BINARY.md §6.3), binds the arguments of the dependent values enclosing it in that record, innermost last: a field's own; a parameter of the enclosing dependent type's followed to its argument; anything else leaves the record.
func pathIn(binds [][]*ir.Source, args []*ir.Source, i int) ([]string, bool) {
	var path []string
	for level := len(binds); i >= 0 && i < len(args); {
		s := args[i]
		path = append(slices.Clone(s.WirePath), path...)
		if s.From == types.ArgField {
			return path, true
		}
		if s.From != types.ArgParam || level == 0 {
			break
		}
		level--
		args, i = binds[level], s.Param
	}
	return nil, false
}

// noneable are the paths in c that srcs read, through binds, and that can read none: to an optional field, through records.
func (c *binClass) noneable(binds [][]*ir.Source, srcs []*ir.Source) [][]string {
	var out [][]string
	for i := range srcs {
		if path, inside := pathIn(binds, srcs, i); inside {
			if _, _, f := c.pathTo(path); f != nil && f.Optional {
				out = append(out, path)
			}
		}
	}
	return out
}

// discPath is the path in c to the discriminant of a dependent value of t read through binds, nil when it leaves the record or reads no enum or Bool.
func (c *binClass) discPath(binds [][]*ir.Source, t ir.TypeRef, d *ir.Dependent) []string {
	path, inside := pathIn(binds, t.Args, d.DiscParam)
	if !inside {
		return nil
	}
	path = append(path, d.DiscPath...)
	if _, _, f := c.pathTo(path); f != nil && (f.Type.Kind == types.Bool || f.Type.Kind == types.Enum) {
		return path
	}
	return nil
}

// noneCheck records, at the end of c, a value whose type srcs make Never when one reads none (TYPES.md §11.6): its check's number, false when no source can read none in c (a source through a ref, a record parameter, a map key).
func (c *binClass) noneCheck(srcs []*ir.Source, s binSite) (int, bool) {
	if c == nil {
		return 0, false
	}
	nones := c.noneable(nil, srcs)
	if len(nones) == 0 {
		return 0, false
	}
	c.checks = append(c.checks, binCheck{nones: nones, site: s})
	return len(c.checks) - 1, true
}

// depCheck records a dependent value of t read in c, then the values of its arms its reader numbers, each judged through the arguments binding it (BINARY.md §4.11, §6.3); its number, false when nothing is judged.
func (c *binClass) depCheck(t ir.TypeRef, s binSite) (int, bool) {
	d, ok := t.Named.(*ir.Dependent)
	if c == nil || !ok {
		return 0, false
	}
	check := binCheck{nones: c.noneable(nil, t.Args), disc: c.discPath(nil, t, d), site: s}
	nested := binNestSize(d)
	if check.disc == nil && len(check.nones) == 0 && nested == 0 {
		return 0, false
	}
	c.checks = append(c.checks, check)
	k := len(c.checks) - 1
	c.nestChecks(d, [][]*ir.Source{t.Args}, s)
	return k, true
}

// nestChecks records the values of d's arms in its reader's order, through binds.
func (c *binClass) nestChecks(d *ir.Dependent, binds [][]*ir.Source, s binSite) {
	for _, p := range binArmPositions(d) {
		site := s
		site.levels = append(slices.Clone(s.levels), p.levels...)
		if p.dep == nil {
			c.checks = append(c.checks, binCheck{nones: c.noneable(binds, p.t.NoneArgs), site: site})
			continue
		}
		c.checks = append(c.checks, binCheck{nones: c.noneable(binds, p.t.Args), disc: c.discPath(binds, p.t, p.dep), site: site})
		c.nestChecks(p.dep, append(slices.Clone(binds), p.t.Args), site)
	}
}

// binChecks is the loop at c's end that judges, in reading order, each value recorded for it (BINARY.md §6.3), then forgets them; "" when nothing is recorded.
func (g *gen) binChecks(c *binClass) string {
	if len(c.checks) == 0 {
		return ""
	}
	var cases strings.Builder
	arm := false
	for k, check := range c.checks {
		var lines strings.Builder
		for _, p := range check.nones {
			expr, guards, _ := c.pathTo(p)
			fmt.Fprintf(&lines, binCheckFailFormat, binFail(strings.Join(append(guards, expr+binIsNull), andSep), binCheckAt, binNoneArg, check.site))
		}
		if mismatch := g.binMismatch(c, check); mismatch != "" {
			fmt.Fprintf(&lines, binCheckFailFormat, mismatch)
			arm = true
		}
		if lines.Len() > 0 {
			fmt.Fprintf(&cases, binCheckCaseFormat, k)
			cases.WriteString(lines.String() + binBreakLine)
		}
	}
	if cases.Len() == 0 {
		return indent + binForgetStmt + newline
	}
	tag := ""
	if arm {
		tag = binTagLine
	}
	return fmt.Sprintf(binChecksFormat, tag, cases.String())
}
