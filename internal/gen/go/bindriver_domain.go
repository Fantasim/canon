package gogen

import (
	"cmp"
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The loops over a lookup parameter's domain (BINARY.md §4.12).
var (
	//go:embed text/bin_driver_lookup_format.txt
	binDriverLookupFormat string
	//go:embed text/bin_driver_count_format.txt
	binDriverCountFormat string
	//go:embed text/bin_driver_loop_format.txt
	binDriverLoopFormat string
	//go:embed text/bin_driver_loop_ref_format.txt
	binDriverLoopRefFormat string
	//go:embed text/bin_driver_loop_bool_format.txt
	binDriverLoopBoolFormat string
)

// domain is lookup parameter i's domain, which arg ranges over: the statement dumping its head, and the loop that wraps what reads each cell (CONFORMANCE.md §9.2 `record`): an enum's or a Bool's count; a ref's keys in the order the file writes them.
func (d *driver) domain(fn *ir.ExportFn, i int, t ir.TypeRef, arg string) (head string, loop func(string) string) {
	switch {
	case t.Kind == types.Bool:
		return d.text("2;"), func(in string) string { return fmt.Sprintf(binDriverLoopBoolFormat, arg, in) }
	case t.Kind == types.Enum:
		return d.enumDomain(t, arg)
	case t.Kind == types.Ref && i < len(fn.Domains):
		return d.refDomain(fn.Domains[i], t, arg)
	}
	d.g.failf(ErrMalformed, driverDomainFormat, d.g.at, kindText(t.Kind))
	return "", func(in string) string { return in }
}

// enumDomain is an enum parameter's domain: every member, in ordinal order.
func (d *driver) enumDomain(t ir.TypeRef, arg string) (string, func(string) string) {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		d.g.failf(ErrMalformed, driverDomainFormat, d.g.at, kindText(t.Kind))
		return "", func(in string) string { return in }
	}
	members := d.q(e.Pkg, d.g.names.MembersName(d.g.names.TypeName(e)))
	count := fmt.Sprintf(binDriverCountFormat, d.tmp(), members)
	return count, func(in string) string { return fmt.Sprintf(binDriverLoopFormat, arg, members+lparen+rparen, in) }
}

// refDomain is a ref parameter's domain: the keys of dom, in the order the file writes them (BINARY.md §4.12), each dumped followed by `,`.
func (d *driver) refDomain(dom []value.Value, t ir.TypeRef, arg string) (string, func(string) string) {
	leaf := ir.RefLeaf(t)
	keys := refFileOrder(leaf, refDomainKeys(dom))
	var head strings.Builder
	quotedKeys := make([]string, len(keys))
	for i, k := range keys {
		head.WriteString(wireKey(k))
		quotedKeys[i] = strconv.Quote(k)
	}
	parse := d.q(leaf.Ref.Pkg, d.g.names.ParseName(d.g.names.IDTypeName(leaf.Ref.Elem)))
	loop := func(in string) string {
		return fmt.Sprintf(binDriverLoopRefFormat, d.tmp(), strings.Join(quotedKeys, listSep), arg, parse, in)
	}
	return d.text(head.String() + ";"), loop
}

// wireKey is a key's dump followed by `,`: `s` and its bytes in hex.
func wireKey(k string) string { return fmt.Sprintf("s%x,", k) }

// refDomainKeys are the keys a ref domain's values hold.
func refDomainKeys(dom []value.Value) []string {
	keys := make([]string, 0, len(dom))
	for _, v := range dom {
		if r, ok := v.(*value.Ref); ok {
			keys = append(keys, r.Key.Text())
		}
	}
	return keys
}

// refFileOrder is a ref domain's keys in the order the file writes them (BINARY.md §4.12): a coded table's by code, any other's by bytes.
func refFileOrder(leaf ir.TypeRef, keys []string) []string {
	file := slices.Clone(keys)
	if leaf.Coded == nil {
		slices.Sort(file)
		return file
	}
	codes := map[string]int64{}
	for j, k := range leaf.Coded.Keys {
		codes[k] = leaf.Coded.Codes[j]
	}
	slices.SortStableFunc(file, func(a, b string) int { return cmp.Compare(codes[a], codes[b]) })
	return file
}
