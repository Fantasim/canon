package cgen

import (
	_ "embed"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The opening of a list the tests print.
var (
	//go:embed text/driver/put_list_open.txt
	putListOpen string
)

// DeclaredBlocks are p's type blocks as an importer writes and hashes them (DECISIONS 756 (1), 757), their stamps
// written: what p's own header must hold, byte for byte.
func DeclaredBlocks(p *ir.Package, e *ir.Emit) ([]string, error) {
	g := newGen(p, e, map[string]*foreignPkg{})
	f, err := g.typeBlocksOf(p, e)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(f.types))
	for _, t := range f.types {
		text := t.text
		for _, s := range f.stamps {
			text = strings.ReplaceAll(text, s.zero, s.real)
		}
		out = append(out, text)
	}
	return out, nil
}

// Fault is one probe of an integer lookup's entry checks (CS-26): its name, and its arguments, each a domain position
// (#n) or an integer (=n).
type Fault struct{ Name, Args string }

// faultArg parses one of a Fault's arguments.
var faultArg = regexp.MustCompile(`^([#=])(-?\d+)$`)

// DumpSource is a driver of p's baked emit e, its header included as header, that prints beside every value its list
// and map constants and its package fns (CT-01, CT-05): a precomputed result, a lookup's cells in domain order, then
// each of the lookup's faults: the cell read, the first code, whether a text is kept and the signal count.
func DumpSource(p *ir.Package, e *ir.Emit, header string, faults map[string][]Fault) (string, error) {
	d, err := newDriver(p, e)
	if err != nil {
		return "", err
	}
	pl := d.g.pl
	var items []driverItem
	for _, c := range p.Consts {
		if c.Type.Kind == types.List || c.Type.Kind == types.Map {
			items = append(items, driverItem{v: &ir.Value{Name: c.Name, Type: c.Type, V: c.V}, root: c.Name, bare: true})
		}
	}
	for _, v := range p.Values {
		items = append(items, d.valueItem(v))
	}
	for _, fn := range p.Fns {
		switch r := ir.FnResult(fn); {
		case fn.Kind == ir.FnLookup && fn.Table != nil:
			cells := &ir.Value{Name: fn.Name, Type: ir.TypeRef{Kind: types.List, Elem: &fn.Result}, V: &value.List{Elems: fn.Table.Cells}}
			items = append(items, driverItem{v: cells, container: pl.ResultContainer(fn), acquire: pl.ResultAcquire(fn), root: pl.ResultPosition(fn),
				body: func(d *driver) string { return d.lookupCells(fn) }})
			for _, f := range faults[fn.Name] {
				items = append(items, driverItem{v: &ir.Value{Name: fn.Name + "!" + f.Name}, body: func(d *driver) string { return d.faultCall(fn, f.Args) }})
			}
		case fn.Kind == ir.FnPrecomputed && r != nil:
			items = append(items, driverItem{v: r, container: pl.ResultContainer(fn), acquire: pl.ResultAcquire(fn), root: pl.ResultPosition(fn)})
		case fn.Kind == ir.FnPrecomputed:
			items = append(items, driverItem{v: &ir.Value{Name: fn.Name, Type: fn.Result, V: fn.Value}, acquire: pl.FnName(fn)})
		}
	}
	return d.source(header, items)
}

// intParams reports a lookup taking canon_eval: an integer parameter (CS-26).
func intParams(fn *ir.ExportFn) bool {
	return slices.ContainsFunc(fn.Params, func(p *ir.Param) bool { return p.Type.Kind == types.Int })
}

// The texts of the lookup reads only a test prints: a fault's cell and the canon_eval it reports to (CS-26).
const (
	faultDomain = "#"
	faultEval   = "    put(\" \"); put(ev.code != NULL ? ev.code : \"-\"); put(ev.text != NULL ? \" t \" : \" - \"); put_i((long long)ev.signals); put(\";\"); }\n"
	evalFail    = "    if (ev.signals != 0u || ev.code != NULL) fail(\"!ev\");\n"
	resultBind  = "    const %s *v = %s(); (void)v;\n"
)

// lookupArgs are a call's arguments at the domain positions combo, an index of over giving its integer instead: ev
// first when the lookup takes it (CS-26).
func (d *driver) lookupArgs(fn *ir.ExportFn, combo []int, over map[int]int64) string {
	var args []string
	if intParams(fn) {
		args = append(args, evArg)
	}
	for k, p := range fn.Params {
		if x, ok := over[k]; ok {
			args = append(args, intMacro(bits64, true, x))
			continue
		}
		args = append(args, d.paramValue(p, combo[k], fn.Domains[k]))
	}
	return strings.Join(args, argSep)
}

// lookupCells prints a lookup's cells in domain order through the function, each as DumpValue prints a list's element (CS-25; DECISIONS 747 (4)).
func (d *driver) lookupCells(fn *ir.ExportFn) string {
	var b strings.Builder
	b.WriteString(blockOpenLine)
	if ir.FnResult(fn) != nil {
		fmt.Fprintf(&b, resultBind, d.container, d.acquire)
	}
	if intParams(fn) {
		b.WriteString(indent + evalDecl + newline)
	}
	b.WriteString(putListOpen)
	ctype, show := d.typed(&fn.Result, d.root)
	for _, combo := range combos(fn.Domains) {
		args := d.lookupArgs(fn, combo, nil)
		if fn.Result.Kind == types.Optional {
			x := d.fresh(optVar)
			b.WriteString(fmt.Sprintf(optElemFormat, ctype, x, d.g.pl.FnName(fn), args, show(x)))
		} else {
			b.WriteString(show(fmt.Sprintf(callFormat, d.g.pl.FnName(fn), args)))
		}
		b.WriteString(putSpace)
	}
	b.WriteString(putListClose)
	if intParams(fn) {
		b.WriteString(evalFail)
	}
	b.WriteString(blockCloseLine)
	return b.String()
}

// faultCall prints a fault probe of fn at args: the cell read, the first code, whether a text is kept, the signal count
// (CS-26); args that are no Fault's malformed.
func (d *driver) faultCall(fn *ir.ExportFn, args string) string {
	combo, over := make([]int, len(fn.Params)), map[int]int64{}
	for k, a := range strings.Split(args, listSep) {
		m := faultArg.FindStringSubmatch(a)
		if m == nil || k >= len(combo) {
			d.malformed(args)
			return ""
		}
		n, err := strconv.ParseInt(m[2], decimalBase, bits64)
		if err != nil {
			d.malformed(args)
			return ""
		}
		if m[1] == faultDomain {
			combo[k] = int(n)
		} else {
			over[k] = n
		}
	}
	_, show := d.typed(&fn.Result, "")
	return blockOpenLine + indent + evalDecl + newline + show(fmt.Sprintf(callFormat, d.g.pl.FnName(fn), d.lookupArgs(fn, combo, over))) + faultEval
}

// NilMaps are the maps a gen of p's emit e is made without.
func NilMaps(p *ir.Package, e *ir.Emit) []string {
	var out []string
	g := reflect.ValueOf(newGen(p, e, map[string]*foreignPkg{})).Elem()
	for i := range g.NumField() {
		if f := g.Field(i); f.Kind() == reflect.Map && f.IsNil() {
			out = append(out, g.Type().Field(i).Name)
		}
	}
	return out
}
