package binwire

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// headSizeVariant is BINARY.md §6.1 step 5's refusal of H: in TypeScript mode, an H that is a multiple of 8 and at least 32 but past the bytes given is `headShort` (§6.4), else `headSize`.
func (d *decoder) headSizeVariant(h int64) string {
	if d.ts && h%align == 0 && h >= MinHeadBytes {
		return vHeadShort
	}
	return vHeadSize
}

// headSizeFailure is the refusal headSizeVariant names.
func (d *decoder) headSizeFailure(h int64) *RefusalError {
	if d.headSizeVariant(h) == vHeadShort {
		return refuse(vHeadShort, noOffset, h, d.n)
	}
	return refuse(vHeadSize, headSizeAt, h)
}

// endLimit is the largest end a directory entry may hold (BINARY.md §6.1 step 12): the file's length, or 2^30 in TypeScript mode, whose reader may be given a prefix (§6.4).
func (d *decoder) endLimit() int64 {
	if d.ts {
		return MaxFileBytes
	}
	return d.n
}

// trails reports a last directory end that is `trailing` (BINARY.md §6.1 step 12): any but the file's length, in TypeScript mode one below it (§6.4).
func (d *decoder) trails(last int64) bool {
	if d.ts {
		return last < d.n
	}
	return last != d.n
}

// heldChunk judges chunk c, from s to e, before it is read: a chunk that does not end within the bytes given is not held (BINARY.md §6.4), `wholeFile` for a file of kind 0 or 1, its size the last end, before its first chunk, else `notAttached`, when it is read. A strict reader holds every chunk: step 12 bounded each end by the file's length.
func (d *decoder) heldChunk(c, s, e int) error {
	last := int64(d.ends[len(d.ends)-1])
	switch {
	case (d.kind == KindValue || d.kind == KindList) && last > d.n && kept(vWholeFile):
		return refuse(vWholeFile, noOffset, last, d.n)
	case int64(e) <= d.n || !kept(vNotAttached):
		return nil
	}
	return refuse(vNotAttached, noOffset, int64(c), int64(s), int64(e))
}

// afterRange is an integer item's failure, its range's (err) first, then, in TypeScript mode, `tsUnsafe` at at for n outside ±(2^53 − 1) where the position read is not a bigint one (BINARY.md §6.3).
func (d *decoder) afterRange(at int, n int64, err error) error {
	if err != nil || !d.ts || d.site.big || safe(n) || !kept(vTsUnsafe) {
		return err
	}
	return refuseAt(vTsUnsafe, int64(at), d.site.text())
}

// unsafeKey is, in TypeScript mode, `tsUnsafe` at the key at off for an integer key or code n of the key column outside ±(2^53 − 1) whose key is not a bigint position, the site the value's name, right after `keyRange` (BINARY.md §6.4).
func (d *decoder) unsafeKey(off int, n int64) error {
	if !d.ts || safe(n) || columnBig(&d.v.Type) || !kept(vTsUnsafe) {
		return nil
	}
	return refuseAt(vTsUnsafe, int64(off), d.v.Name)
}

// safe reports an integer a TypeScript number holds exactly.
func safe(n int64) bool { return n >= -maxSafe && n <= maxSafe }

// refBig makes the position read a bigint one exactly when the key of a ref of type t is, for the items of that key, and is the flag it replaces, which restoreBig puts back: a ref takes its target key's form, not its field's (CODEGEN.md §4.1).
func (d *decoder) refBig(t *ir.TypeRef) bool {
	outer := d.site.big
	d.site.big = refKeyBig(t)
	return outer
}

func (d *decoder) restoreBig(big bool) { d.site.big = big }

// refKeyBig reports a ref of type t whose key TypeScript holds as a bigint: a coded ref's code when its table's code field has @ts(bigint) (CODEGEN.md §5.3), another ref's key when the key field at its chain's leaf has it (DECISIONS 278, 456).
func refKeyBig(t *ir.TypeRef) bool {
	leaf := ir.RefLeaf(*t)
	if leaf.Coded != nil && leaf.Ref != nil {
		rec, _ := leaf.Ref.Elem.(*ir.Record)
		return codeFieldBig(rec)
	}
	return t.Ref != nil && t.Ref.BigInt
}

// codeFieldBig reports a coded table's record whose code field (isCodeField, a written one) has @ts(bigint).
func codeFieldBig(rec *ir.Record) bool {
	if rec == nil {
		return false
	}
	i := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Input == nil && isCodeField(f) })
	return i >= 0 && rec.Fields[i].BigInt
}

// columnBig reports a key column whose integer keys TypeScript holds as bigints (BINARY.md §6.4): a coded table's codes by its code field, a keyed list's keys by its key field, a ref key field by its target's key.
func columnBig(t *ir.TypeRef) bool {
	if t.Elem == nil {
		return false
	}
	if t.KeyedBy == nil {
		rec, _ := t.Elem.Named.(*ir.Record)
		return codeFieldBig(rec)
	}
	f := keyFieldOf(t)
	switch {
	case f == nil:
		return false
	case f.Type.Kind == types.Ref:
		return refKeyBig(&f.Type)
	}
	return f.BigInt
}
