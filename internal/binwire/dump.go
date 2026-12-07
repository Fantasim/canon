package binwire

import (
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

// DumpNode is a decoded value's verdict dump (ADR-0028 §9.2 (CONFORMANCE §9.2)): strings and floats in hex, a dependent value `D` and its arm's index among the arms that are not Never, stored results without `?`.
func DumpNode(n Node) string {
	var b strings.Builder
	dumpNode(&b, n)
	return b.String()
}

// nodeDumpers write a node per its form (the rows of ADR-0028 §9.2 (CONFORMANCE §9.2)).
var nodeDumpers [formDomainRef + 1]func(*strings.Builder, Node)

func init() {
	nodeDumpers[formNone], nodeDumpers[formSome] = dumpNone, dumpSome
	nodeDumpers[formBool], nodeDumpers[formInt] = dumpBool, dumpInt
	nodeDumpers[formDur], nodeDumpers[formF32] = dumpDur, dumpFloat
	nodeDumpers[formF64], nodeDumpers[formStr] = dumpFloat, dumpStr
	nodeDumpers[formEnum], nodeDumpers[formRef] = dumpEnum, dumpRef
	nodeDumpers[formRecord], nodeDumpers[formVariant] = dumpRecord, dumpVariant
	nodeDumpers[formBits], nodeDumpers[formList] = dumpBits, dumpList
	nodeDumpers[formTable], nodeDumpers[formMap] = dumpTable, dumpMap
	nodeDumpers[formUnion], nodeDumpers[formDep] = dumpUnion, dumpDep
	nodeDumpers[formLookup], nodeDumpers[formDomainCount] = dumpLookup, dumpDomainCount
	nodeDumpers[formDomainInt], nodeDumpers[formDomainRef] = dumpDomainInt, dumpDomainRef
}

func dumpNode(b *strings.Builder, n Node) {
	if int(n.form) < len(nodeDumpers) && nodeDumpers[n.form] != nil {
		nodeDumpers[n.form](b, n)
	}
}

func dumpNone(b *strings.Builder, _ Node) { b.WriteString(dmNone) }

func dumpSome(b *strings.Builder, n Node) {
	b.WriteString(dmSome)
	dumpNode(b, n.kids[0])
}

func dumpBool(b *strings.Builder, n Node) {
	if n.n == 1 {
		b.WriteString(dmTrue)
		return
	}
	b.WriteString(dmFalse)
}

func dumpInt(b *strings.Builder, n Node) { b.WriteString(strconv.FormatInt(n.n, decimalBase)) }

func dumpDur(b *strings.Builder, n Node) {
	b.WriteString(strconv.FormatInt(n.n, decimalBase) + dmMillis)
}

// dumpFloat is `f` and the float's IEEE bits in lowercase hex, most significant digit first.
func dumpFloat(b *strings.Builder, n Node) {
	raw := []byte(n.s)
	slices.Reverse(raw)
	b.WriteString(dmFloat + hex.EncodeToString(raw))
}

func dumpStr(b *strings.Builder, n Node) { b.WriteString(dmString + hex.EncodeToString([]byte(n.s))) }

func dumpEnum(b *strings.Builder, n Node) {
	b.WriteString(dmEnum + strconv.FormatInt(n.n, decimalBase))
}

func dumpRef(b *strings.Builder, n Node) {
	b.WriteString(dmRef)
	dumpNode(b, n.kids[0])
}

// dumpRecord is `{`, each written field followed by a space, then, with stored functions, `|` and each one's data
// followed by a space, then `}`.
func dumpRecord(b *strings.Builder, n Node) {
	b.WriteString(dmOpen)
	for i, k := range n.kids {
		if i == int(n.n) {
			b.WriteString(dmStored)
		}
		dumpStored(b, k)
		b.WriteString(dmSpace)
	}
	b.WriteString(dmClose)
}

// dumpStored is a field or stored result: an optional's value without `?`.
func dumpStored(b *strings.Builder, n Node) {
	if n.form == formSome {
		n = n.kids[0]
	}
	dumpNode(b, n)
}

func dumpVariant(b *strings.Builder, n Node) {
	b.WriteString(dmCaseOpen + strconv.FormatInt(n.n, decimalBase) + dmCaseClose)
	dumpNode(b, n.kids[0])
}

// dumpBits is `B` and each member's `#ordinal,` in code order.
func dumpBits(b *strings.Builder, n Node) {
	b.WriteString(dmBits)
	for _, k := range n.kids {
		dumpNode(b, k)
		b.WriteString(dmComma)
	}
}

func dumpList(b *strings.Builder, n Node) {
	b.WriteString(dmListOpen)
	eachElem(n, func(e Node) {
		dumpNode(b, e)
		b.WriteString(dmSpace)
	})
	b.WriteString(dmListClose)
}

// eachElem calls f with each of a list's n elements, an optional one as none or some, a Bool from the bit set.
func eachElem(n Node, f func(Node)) {
	set, at := []byte(n.s), 0
	for i := range int(n.n) {
		switch n.elem {
		case elemBool:
			f(boolNode(bitAt(set, i)))
		case elemOpt:
			if !bitAt(set, i) {
				f(noneNode())
				continue
			}
			f(some(n.kids[at]))
			at++
		default:
			f(n.kids[i])
		}
	}
}

// dumpTable is `T[`, each entry as its key, `!` when retired, `:`, its record and a space, then `]`.
func dumpTable(b *strings.Builder, n Node) {
	b.WriteString(dmTable)
	count, retired := int(n.n), []byte(n.s)
	for i := range count {
		dumpNode(b, n.kids[i])
		if bitAt(retired, i) {
			b.WriteString(dmRetired)
		}
		b.WriteString(dmColon)
		dumpNode(b, n.kids[count+i])
		b.WriteString(dmSpace)
	}
	b.WriteString(dmListClose)
}

// dumpMap is `M[`, each entry as key `=` value and a space, in file order, then `]`.
func dumpMap(b *strings.Builder, n Node) {
	b.WriteString(dmMap)
	count := int(n.n)
	vals := Node{form: formList, elem: n.elem, n: n.n, s: n.s, kids: n.kids[count:]}
	i := 0
	eachElem(vals, func(v Node) {
		dumpNode(b, n.kids[i])
		b.WriteString(dmEquals)
		dumpNode(b, v)
		b.WriteString(dmSpace)
		i++
	})
	b.WriteString(dmListClose)
}

// dumpUnion is `L` and the selector, or `U` and the base.
func dumpUnion(b *strings.Builder, n Node) {
	if n.n > 0 {
		b.WriteString(dmLiteral + strconv.FormatInt(n.n, decimalBase))
		return
	}
	b.WriteString(dmBase)
	dumpNode(b, n.kids[0])
}

func dumpDep(b *strings.Builder, n Node) {
	b.WriteString(dmDep + strconv.FormatInt(n.n, decimalBase))
	dumpNode(b, n.kids[0])
}

// dumpLookup is `F[`, each domain followed by `;`, its cells each followed by a space (stored results, without `?`),
// then `]`.
func dumpLookup(b *strings.Builder, n Node) {
	b.WriteString(dmLookup)
	last := len(n.kids) - 1
	for _, dom := range n.kids[:last] {
		dumpNode(b, dom)
		b.WriteString(dmSemicolon)
	}
	eachElem(n.kids[last], func(c Node) {
		dumpStored(b, c)
		b.WriteString(dmSpace)
	})
	b.WriteString(dmListClose)
}

func dumpDomainCount(b *strings.Builder, n Node) { b.WriteString(strconv.FormatInt(n.n, decimalBase)) }

func dumpDomainInt(b *strings.Builder, n Node) {
	b.WriteString(strconv.FormatInt(n.n, decimalBase) + dmColon + strconv.FormatInt(n.kids[0].n, decimalBase))
}

// dumpDomainRef is each key's dump followed by `,`.
func dumpDomainRef(b *strings.Builder, n Node) {
	for _, k := range n.kids {
		dumpNode(b, k.kids[0])
		b.WriteString(dmComma)
	}
}
