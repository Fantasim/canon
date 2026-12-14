package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The dump function of each class (CONFORMANCE.md §9.2).
var (
	//go:embed text/bin_driver_record.txt
	binDriverRecordText string
	//go:embed text/bin_driver_variant.txt
	binDriverVariantText string
	//go:embed text/bin_driver_dependent.txt
	binDriverDependentText string
)

// need writes, once, the dump function of the class t names: a record, a variant, a dependent type.
func (d *driver) need(t ir.Type) {
	switch x := t.(type) {
	case *ir.Record:
		d.class(d.g.typeName(x), x.Fields, x.Methods)
	case *ir.Variant:
		d.variant(x)
	case *ir.Dependent:
		d.dependent(x)
	default:
		d.g.malformed(fmt.Sprintf(typeFormat, t), d.g.at)
	}
}

// declare reports whether name has no dump function yet, and declares it: a class is written once, however many fields hold it.
func (d *driver) declare(name string) bool {
	if d.seen[name] {
		return false
	}
	d.seen[name] = true
	d.decls = append(d.decls, fmt.Sprintf("template <class O>\nvoid Dump(O& o, const %s& v);", name))
	return true
}

// class is the dump function of a record or case: each field the file writes, then each stored result (CONFORMANCE.md §9.2 `record, case fields`).
func (d *driver) class(name string, fields []*ir.Field, fns []*ir.ExportFn) {
	if !d.declare(name) {
		return
	}
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(d.fieldStmt(f))
	}
	lead := "    o += '|';\n"
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			b.WriteString(lead + d.storedStmt(fn))
			lead = ""
		}
	}
	fmt.Fprintf(&d.defs, binDriverRecordText, name, b.String())
}

// fieldStmt dumps field f of the record r: nothing for an input; `~` for an optional of no value; its getter's value, a `bits` field in code order.
func (d *driver) fieldStmt(f *ir.Field) string {
	leave := d.g.enter(d.g.at + qnameSep + f.Name)
	defer leave()
	switch {
	case f.Input != nil:
		return ""
	case f.Type.Kind == types.Never && f.Optional:
		return cellStmt("o += '~'", "", false)
	}
	fn := d.shape(f.Type)
	if f.Enc == types.EncBits {
		fn = "kBits"
	}
	return cellStmt(fn, getCall(d.g.getterName(f)), f.Optional)
}

// getCall is the call of the getter name on the record r.
func getCall(name string) string { return "r." + name + callSuffix }

// cellStmt dumps get with fn, then the space that follows every cell.
func cellStmt(fn, get string, optional bool) string {
	return fmt.Sprintf("    %s;\n    o += ' ';\n", cellExpr(fn, get, optional))
}

// cellExpr is the call dumping get with fn: `~` or fn of the value for an optional; get empty, fn is the whole statement.
func cellExpr(fn, get string, optional bool) string {
	switch {
	case get == "":
		return fn
	case optional:
		return "Opt(o, " + get + ", " + fn + ")"
	}
	return fn + "(o, " + get + ")"
}

// storedStmt dumps a stored result as its getter gives it, or a lookup over each parameter's domain (CONFORMANCE.md §9.2 `record`; a lookup's domain is its count, enum and Bool alone, ADR-0028 §9.6 gap 3).
func (d *driver) storedStmt(fn *ir.ExportFn) string {
	name, _ := d.g.pl.StoredGetter(fn)
	t, optional := resultType(fn.Result)
	cell := d.shape(t)
	if len(fn.Params) == 0 {
		return cellStmt(cell, getCall(name), optional)
	}
	var counts, loops, args []string
	for i, p := range fn.Params {
		members, count := d.domain(p.Type)
		arg := fmt.Sprintf("m%d", i)
		counts = append(counts, count)
		loops = append(loops, fmt.Sprintf("for (const auto %s : %s) ", arg, members))
		args = append(args, arg)
	}
	call := fmt.Sprintf("r.%s(%s)", name, strings.Join(args, listSep))
	return fmt.Sprintf("    o += \"F[\";\n    %s\n    %s{\n        %s; o += ' ';\n    }\n    o += \"] \";\n", strings.Join(counts, " "), strings.Join(loops, ""), cellExpr(cell, call, optional))
}

// domain is the members a lookup parameter of type t ranges over, in domain order, and the statement writing its count followed by `;`.
func (d *driver) domain(t ir.TypeRef) (members, count string) {
	if e, ok := t.Named.(*ir.Enum); ok && t.Kind == types.Enum {
		members = d.g.enumHelpers(e).Members
		return members, fmt.Sprintf("o.Num(%s.size()); o += ';';", members)
	}
	if t.Kind == types.Bool {
		return "std::initializer_list<bool>{false, true}", fmt.Sprintf("o += %s;", quote(fmt.Sprintf("%d;", boolMembers)))
	}
	d.g.malformed(kindText(t.Kind), d.g.at)
	return "", ""
}

// variant is the dump function of a variant: `<`, its case's ordinal, `>` and the case's fields; a case with no fields is `{}`.
func (d *driver) variant(v *ir.Variant) {
	name := d.g.typeName(v)
	if !d.declare(name) {
		return
	}
	var b strings.Builder
	for i, c := range v.Cases {
		if len(c.Fields) == 0 {
			fmt.Fprintf(&b, "    case %d: o += \"{}\"; break;\n", i)
			continue
		}
		d.class(d.g.caseName(v, c), c.Fields, c.Methods)
		fmt.Fprintf(&b, "    case %d: Dump(o, *v.%s()); break;\n", i, d.g.pl.AsName(c))
	}
	fmt.Fprintf(&d.defs, binDriverVariantText, name, b.String())
}

// dependent is the dump function of a dependent type: `D`, the branch's index among those that are not Never, and the branch's value (CONFORMANCE.md §9.2 `dependent value`).
func (d *driver) dependent(dep *ir.Dependent) {
	name := d.g.typeName(dep)
	if !d.declare(name) {
		return
	}
	n := d.g.pl.Dependent(dep)
	var b strings.Builder
	for i, br := range dep.Branches {
		fmt.Fprintf(&b, "    case %d: %s(o, *d.%s()); break;\n", i, d.shape(br.Type), n.Branches[i].As)
	}
	fmt.Fprintf(&d.defs, binDriverDependentText, name, n.GetBranch, b.String())
}
