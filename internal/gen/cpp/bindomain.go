package cppgen

import (
	"cmp"
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/bin/domain_ids.txt
	binDomainIDsText string
	//go:embed text/bin/domain_cells.txt
	binDomainCellsText string
	//go:embed text/bin/domain_same.txt
	binDomainSameText string
	//go:embed text/bin/domain_codes_open.txt
	binDomainCodesOpenText string
	//go:embed text/bin/domain_codes_close.txt
	binDomainCodesCloseText string
	//go:embed text/bin/cells_perm.txt
	binCellsPermText string
)

// binDomains reads the domains a lookup's file writes, at the lookup's level, before its cells (BINARY.md §4.12, §6.3): nothing for an enum or a Bool; for a table id, another package's (CODEGEN.md §5.10), its count, then its keys, each one level below, a coded id's as codes (within the code type, `intRange`, then held by a member, `unknownValue`, as it is read); then the cells' bound (`cells`, the product of the counts, 0 as soon as one is 0), then each id's keys strictly increasing (`domainOrder`) and equal to the build's, sorted (`domain`), as binwire.Verdict judges them.
func (g *gen) binDomains(a binAt, doms []domain) {
	var counts []string
	ids := false
	for i, d := range doms {
		switch {
		case d.id:
			ids = true
			counts = append(counts, fmt.Sprintf(binU64Format, fmt.Sprintf(binDomainCountFormat, a.n+i)))
		default:
			counts = append(counts, fmt.Sprintf(binU64Format, fmt.Sprint(len(d.keys))))
		}
	}
	if !ids {
		return
	}
	g.c.linef(a.depth, binDomainStartFormat, a.n)
	for i, d := range doms {
		switch {
		case d.coded != nil:
			g.binDomainCodes(a, a.n+i, d)
		case d.id:
			g.binDomainRead(a.depth, a.n+i, d.keys)
		}
	}
	g.c.textf(a.depth, binDomainCellsText, strings.Join(counts, listSep), types.MaxLookupCells, a.n)
	site := quote(a.site.text())
	for i, d := range doms {
		if d.id {
			g.c.textf(a.depth, binDomainSameText, a.n+i, g.siteTemplate(binVariantDomainOrder), site, g.siteTemplate(binVariantDomain))
		}
	}
}

// binDomainRead reads id domain k, keeping nothing of it but the first key out of order and whether it equals keys, the build's, in increasing byte order: no buffer is sized by its count (BINARY.md §7).
func (g *gen) binDomainRead(depth, k int, keys []string) {
	sorted := slices.Sorted(slices.Values(keys))
	quoted := make([]string, len(sorted))
	for i, s := range sorted {
		quoted[i] = quote(s)
	}
	same := ""
	if len(sorted) > 0 { // an empty domain is the same only when the file's is empty: no index to compare
		same = fmt.Sprintf(binDomainSameFormat, k)
	}
	g.c.textf(depth, binDomainIDsText, k, len(sorted), strings.Join(quoted, listSep), same)
}

// binDomainCodes reads coded id domain k, each key a code as a coded ref writes it (BINARY.md §4.9, §4.12): a svarint for a signed code type, else a uvarint, within the code type, then held by a member through its detail::<Id>OrdinalOfCode, keeping nothing but the first code out of order and whether the codes equal the build's, in increasing order (domainOrder, domain).
func (g *gen) binDomainCodes(a binAt, k int, d domain) {
	codes := slices.Sorted(slices.Values(domainCodes(d)))
	want := make([]string, len(codes))
	for i, c := range codes {
		want[i] = intLit(c)
	}
	g.c.textf(a.depth, binDomainCodesOpenText, k, len(codes), strings.Join(want, listSep))
	b := codeBasic(d.coded)
	lo, hi, _ := b.Limits()
	read := binCodedSignedText
	if !d.coded.Signed {
		read = binCodedUnsignedText
	}
	in := a.depth + binDomainCodeDepth
	g.c.textf(in, read, k, intLit(lo), intLit(hi), quote(b.String()))
	code := intType(ir.TypeRef{Kind: types.Int, Bits: d.coded.Bits, Signed: d.coded.Signed})
	g.c.textf(a.depth, binDomainCodesCloseText, k, d.ofCode, code, len(d.coded.Codes), g.siteTemplate(binVariantUnknownValue), quote(a.site.text()))
}

// domainCodes are the codes of a coded id domain's keys, in its key order.
func domainCodes(d domain) []int64 {
	out := make([]int64, 0, len(d.keys))
	for _, k := range d.keys {
		if i := slices.Index(d.coded.Keys, k); i >= 0 && i < len(d.coded.Codes) {
			out = append(out, d.coded.Codes[i])
		}
	}
	return out
}

// binCellIndex is where a lookup's cell read i-th from the file is stored: at i, or, when an id domain's file order (its keys' or codes' increasing order, BINARY.md §4.12) is not its entry order, at the place its getter looks it up, the ids' entry ordinals (CODEGEN.md §5.10), through dp<n>, each file position's index.
func (g *gen) binCellIndex(depth, n int, doms []domain) string {
	perm := cellPerm(doms)
	if perm == nil {
		return fmt.Sprintf(binCellIndexFormat, n)
	}
	text := make([]string, len(perm))
	for i, p := range perm {
		text[i] = strconv.Itoa(p)
	}
	g.c.textf(depth, binCellsPermText, n, len(perm), strings.Join(text, listSep))
	return fmt.Sprintf(binCellPermFormat, n)
}

// cellPerm is, for each cell in file order, its index in the domains' entry order, the first parameter varying slowest; nil when every domain's two orders agree.
func cellPerm(doms []domain) []int {
	orders := make([][]int, len(doms))
	moved := false
	for i, d := range doms {
		orders[i] = fileOrder(d)
		moved = moved || !slices.IsSorted(orders[i])
	}
	if !moved {
		return nil
	}
	out := make([]int, cells(doms))
	for f := range out {
		rest, at, stride := f, 0, 1
		for _, order := range slices.Backward(orders) {
			size := len(order)
			at += order[rest%size] * stride
			rest, stride = rest/size, stride*size
		}
		out[f] = at
	}
	return out
}

// fileOrder is the entry index of each of a domain's values in the order the file writes them: a table id's by key, a coded id's by code; any other domain's own order.
func fileOrder(d domain) []int {
	order := make([]int, len(d.keys))
	for i := range order {
		order[i] = i
	}
	switch {
	case d.coded != nil:
		codes := domainCodes(d)
		slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(codes[a], codes[b]) })
	case d.id:
		slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(d.keys[a], d.keys[b]) })
	}
	return order
}
