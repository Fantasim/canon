package tsgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// codedID writes the id of coded table v, of records elem, the same in every mode: its key union, <Id>Codes the one table, <Id>Members Object.keys of it, <Id>LiveMembers canonLive of them and <id>FromCode canonFromCode of it, each top-level call with its own pure mark; an id the types emit opens is <Id>Known with the open union, its tables keyed by Known, and is<Id>Known (CODEGEN.md §5.2, §5.3, §8.2; DECISIONS 362, 433, 619, 620).
func (g *gen) codedID(v *ir.Value, elem ir.Type) {
	defer g.enter(v.Name)()
	set := v.Type.Coded
	name := g.declare(idName(elem), v.Name)
	key, head := g.codedUnion(v, name, set.Keys)
	codes, members := g.declare(name+codesSuffix, v.Name), g.declare(name+membersSuffix, v.Name)
	g.declare(name+indexSuffix, v.Name) // the file's private canonIndex const, written when a lookup needs it
	live := g.declare(ir.TSLiveMembersName(name), v.Name)
	f := codeField(v)
	big := f != nil && f.BigInt
	typ := tsNumber
	if big {
		typ = tsBigint
	}
	var b strings.Builder
	b.WriteString(head)
	b.WriteString(codesRecord(codes, key, typ, codeItems(set, big)))
	fmt.Fprintf(&b, codedMembersFormat, members, key, codes)
	fmt.Fprintf(&b, codedLiveFormat, live, key, g.helper(canonLiveName), members, strings.Join(retiredKeys(set), listSep))
	b.WriteString(g.fromCode(name, key, typ, v.Name))
	if key != name {
		fmt.Fprintf(&b, openKnownFormat, g.declare(ir.TSOpenIDNames(name).IsKnown, v.Name), name, key, codes)
	}
	g.add(b.String())
	g.ownIDItems[name] = len(g.items) - 1
}

// codedUnion is the union of a coded id's keys, in entry order, and the type its tables are keyed by: the id itself, or for an id the emit opens <Id>Known, written before the open union `<Id> = <Id>Known | (string & {})` (CODEGEN.md §5.2, §5.3; DECISIONS 362).
func (g *gen) codedUnion(v *ir.Value, name string, keys []string) (key, text string) {
	members := make([]member, len(keys))
	for i, k := range keys {
		members[i] = member{wire: k}
	}
	if !ir.OpenID(g.e, v) {
		return name, g.union(name, members)
	}
	known := g.declare(ir.TSOpenIDNames(name).Known, v.Name)
	return known, g.union(known, members) + fmt.Sprintf(openUnionFormat, name, known)
}

// fromCode is `export const <x>FromCode: (code: T) => K | null = canonFromCode(<X>Codes);` of an @codes enum or a coded id named name, whose Codes are keyed by key: the member holding a code, retired ones included (CODEGEN.md §5.2, §5.3, §8.2; DECISIONS 620).
func (g *gen) fromCode(name, key, typ, origin string) string {
	from := g.declare(ir.TSFromCodeName(name), origin)
	return fmt.Sprintf(fromCodeFormat, from, typ, key, g.helper(canonFromCodeName), name+codesSuffix)
}

// codesRecord is `export const <Id>Codes: Readonly<Record<K, T>> = Object.freeze({ key: code, ... });` in entry order, `{}` with no entry.
func codesRecord(codes, key, typ string, items []string) string {
	if len(items) == 0 {
		return fmt.Sprintf(emptyRecordConstFormat, codes, key, typ)
	}
	return fmt.Sprintf(recordConstFormat, codes, key, typ, strings.Join(items, listSep))
}

// codeItems are a coded id's `key: code` properties in entry order, each code a bigint literal when big.
func codeItems(set *ir.IDSet, big bool) []string {
	items := make([]string, len(set.Keys))
	for i, k := range set.Keys {
		code := intText(set.Codes[i])
		if big {
			code = bigText(set.Codes[i])
		}
		items[i] = property(k) + keyValueSep + code
	}
	return items
}

// retiredKeys are the quoted keys of a coded id's retired entries, in entry order (DECISIONS 395).
func retiredKeys(set *ir.IDSet) []string {
	var out []string
	for i, k := range set.Keys {
		if set.Retired[i] {
			out = append(out, quote(k))
		}
	}
	return out
}

// codeField is the code field of coded table v, its record's @stable integer field (ir.CodeField); nil for a table that is not coded.
func codeField(v *ir.Value) *ir.Field {
	at, ok := ir.CodeField(v)
	if !ok {
		return nil
	}
	rec, _ := v.Type.Elem.Named.(*ir.Record)
	if rec == nil || at >= len(rec.Fields) {
		return nil
	}
	return rec.Fields[at]
}

// idMembers is the Members table of the id a ref t targets, a coded id or another package's baked or embedded table's, imported when another package's: a decoder of this package's class checks a key against it (CODEGEN.md §5.3, §5.8, §5.13).
func (g *gen) idMembers(t ir.TypeRef) string {
	name := idName(t.Ref.Elem) + membersSuffix
	if t.Ref.Pkg != g.p.Name {
		return g.importValue(t.Ref.Pkg, name)
	}
	return name
}

// closedCoded reports a ref into a coded table whose id its owner's ts emit does not open: a key the id lacks is refused (CODEGEN.md §5.3, DECISIONS 619); an opened one keeps it (DECISIONS 362).
func (g *gen) closedCoded(t ir.TypeRef) bool {
	if t.Coded == nil {
		return false
	}
	owner := g.e
	if t.Ref.Pkg != g.p.Name {
		owner = g.tsEmit(t.Ref.Pkg)
	}
	return owner == nil || owner.Mode != ir.ModeTypes || !slices.Contains(owner.Open, t.Ref.Value)
}
