package binwire_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// heldChainDir holds refs whose chain ends at lib's table items: hc.link's into another value, zones, and zones' own into itself, each keyed by an item.
const heldChainDir = "testdata/heldchain"

// heldChainRef is the first ref of a file naming axe: its length byte and its bytes.
var heldChainRef = []byte("\x03axe")

// heldChainCase is a file of a value of hc whose first ref naming axe names key instead, read with held: the refusal's variant, at that ref and naming key, "" for a file read.
type heldChainCase struct {
	name, value, key string
	held             binwire.Held
	variant          string
}

// heldAll and heldNoAxe hold lib's items: all three, and all but axe.
var (
	heldAll   = binwire.Held{"lib.items": {"sword": true, "axe": true, "bow": true}}
	heldNoAxe = binwire.Held{"lib.items": {"sword": true, "bow": true}}
)

// heldChainCases: a ref into another value whose chain ends at a held id names a member, else `unknownValue`; a ref into the file's own value names a member, else `unknownValue`, and only then a key of its key column, else `noEntry`. An own key no member has is refused at the first ref naming it, before its row is. A held set naming the ref's own target, a list, still looks the key up there (the Go and C++ drivers' model of DECISIONS 688).
var heldChainCases = []heldChainCase{
	{name: "another value, a member", value: "link", key: "axe", held: heldAll},
	{name: "another value, no member", value: "link", key: "axe", held: heldNoAxe, variant: "unknownValue"},
	{name: "another value, its own target held", value: "link", key: "axe", held: binwire.Held{"hc.zones": {"sword": true}}, variant: "unknownValue"},
	{name: "own value, a member and a key", value: "zones", key: "axe", held: heldAll},
	{name: "own value, a key and no member", value: "zones", key: "axe", held: heldNoAxe, variant: "unknownValue"},
	{name: "own value, a member and no key", value: "zones", key: "bow", held: heldAll, variant: "noEntry"},
	{name: "own value, neither", value: "zones", key: "zzz", held: heldAll, variant: "unknownValue"},
	{name: "own value, neither, nothing held", value: "zones", key: "zzz", variant: "noEntry"},
}

// BINARY.md §6.3 "A ref" (BIN-24), DECISIONS 689: a ref whose chain ends at a table whose closed id the reader holds names a member of that id, else `unknownValue` at the ref; only then does a ref into the file's own value name a key of its key column, else `noEntry`: the order a coded ref has. Decode and Verdict agree, in both modes, the text naming the ref's site and its key's wire text.
func TestHeldChain(t *testing.T) {
	pkgs := analyze(t, heldChainDir, nil)
	for _, c := range heldChainCases {
		p, v := valueIn(t, pkgs, "hc", c.value)
		file, err := binwire.Encode(inputOf(t, p, v))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		at := bytes.Index(file[headSize(file):], heldChainRef)
		if at < 0 {
			t.Fatalf("%s: no ref names axe", c.name)
		}
		at += headSize(file)
		copy(file[at+1:], c.key)
		file = bindiff.Reseal(file)
		_, err = throughVerdict(file, p, v, c.held)
		_, tsErr := binwire.Verdict(p, v, file, binwire.Reader{Mode: binwire.TypeScript, Held: c.held})
		want := heldChainText(c, v.Name, int64(at))
		for _, m := range []struct {
			mode string
			err  error
		}{{"strict", err}, {"TypeScript", tsErr}} {
			mode, err := m.mode, m.err
			var r *binwire.RefusalError
			switch {
			case want == "" && err != nil:
				t.Errorf("%s, %s: %v, want the file read", c.name, mode, err)
			case want != "" && (!errors.As(err, &r) || r.Variant != c.variant || r.Text(v.Name+".cbin") != want):
				t.Errorf("%s, %s: %v, want %s", c.name, mode, err, want)
			}
		}
	}
}

// heldChainText is the refusal c's file must meet, at the ref at, "" for none.
func heldChainText(c heldChainCase, value string, at int64) string {
	site := map[string]string{"link": "Link.to", "zones": "Zone.next"}[c.value]
	switch c.variant {
	case "unknownValue":
		return diag.E8154.TextUnknownValue(value+".cbin", at, site, c.key)
	case "noEntry":
		return diag.E8154.TextNoEntry(value+".cbin", at, site, c.key)
	}
	return ""
}
