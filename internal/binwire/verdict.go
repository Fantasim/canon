package binwire

import (
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// Mode is the mode of a reader's verdict (BINARY.md §6): Strict, Go's, C++'s and `canon decode`'s; TypeScript, a TypeScript reader's given the whole file (§6.4).
type Mode uint8

// Reader is the reader whose verdict Verdict gives (BINARY.md §6; ADR-0028 §9.1): its label, the `file` of its refusal texts (§6.5); its mode; the tables whose closed ids it holds, each with its keys (§6.3, adjudication R23), nil holding none; and the collections of other files it looks refs up in, Across, named `<package>.<let>` each with its keys' wire texts, as Held is: the values of a snapshot (§6, CODEGEN.md §8a.12 CBR-14, DECISIONS 688, 774). A ref that names one of them itself, no `let` path and not the one its chain ends at, is `noEntry` when that collection lacks its key, where a ref into the file's own value is judged (§6.3); the file's own value is never looked up there. 688's other refusal is not Across's: a Go or C++ reader looks a ref up in another package's keyed list only where a class of that package holds the ref (CODEGEN.md §2.8), and a collection's name says nothing of the class.
type Reader struct {
	Label  string
	Mode   Mode
	Held   Held
	Across Held
}

// Verdict is the verdict reader r gives on file, a binary data file of value v of package p (BINARY.md §6; ADR-0028 §9.1, CONFORMANCE §9.1): the file's verdict dump when r accepts it, else the first failure in §6's total order, a *RefusalError, whose text is err.Text(r.Label). TypeScript mode adds §6.3's `tsUnsafe` and §6.4's readings of a whole file (`headShort`, `wholeFile`, `notAttached`). Another error is a Go error: a value with no binary form, or no value.
func Verdict(p *ir.Package, v *ir.Value, file []byte, r Reader) (string, error) {
	doc, err := decode(reading{file: file, n: int64(len(file)), p: p, v: v, held: r.Held, across: r.Across, ts: r.Mode == TypeScript})
	if err != nil {
		return "", err
	}
	return doc.dump(), nil
}

// dump is the file's verdict dump (ADR-0028 §9.2 (CONFORMANCE §9.2)), one line each: each row's dump, in row order; for kinds 2 and 3, `K:` then each key's dump (a coded table's key its entry's, a String); for kind 3, `R:` and a 1 or a 0 per row, retired or not; with package functions, `$fns ` and each one's dump followed by a space.
func (d *Doc) dump() string {
	var b strings.Builder
	dumpLines(&b, d.Rows)
	if d.Kind == KindKeyed || d.Kind == KindTable {
		b.WriteString(dmKeys + dmLine)
		dumpLines(&b, d.Keys)
	}
	if d.Kind == KindTable {
		b.WriteString(dmRows)
		for _, gone := range d.Retired {
			b.WriteString(retiredMark(gone))
		}
		b.WriteString(dmLine)
	}
	if len(d.fns) > 0 {
		b.WriteString(dmFns)
		for _, f := range d.Fns {
			dumpStored(&b, f)
			b.WriteString(dmSpace)
		}
		b.WriteString(dmLine)
	}
	return b.String()
}

// dumpLines writes each node's dump on a line of its own.
func dumpLines(b *strings.Builder, nodes []Node) {
	for _, n := range nodes {
		dumpNode(b, n)
		b.WriteString(dmLine)
	}
}

// retiredMark is a row's mark after `R:`: 1 retired, 0 live.
func retiredMark(gone bool) string {
	if gone {
		return dmGone
	}
	return dmLive
}
