package cppgen_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdForeignFiles are the generated files of game.tone, game.core, game.world and game.camp in data mode, by path, and the driver DriverSource writes for each of pkgs (the data packages): a map of files per driver, since every driver has its own main.
func bdForeignFiles(t *testing.T, pkgs, drivers []*ir.Package) []map[string][]byte {
	t.Helper()
	common := map[string][]byte{}
	for _, p := range pkgs {
		for _, f := range generate(t, p) {
			common[path.Join(cppEmit(p).Dir, f.Path)] = f.Content
		}
	}
	var out []map[string][]byte
	for _, p := range drivers {
		name, text, err := bdDriverOf(p)
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{path.Join(cppEmit(p).Dir, name): []byte(text)}
		maps.Copy(files, common)
		out = append(out, files)
	}
	return out
}

// CODEGEN.md §2.8, §5.8, §5.9, DECISIONS 323; BINARY.md §6, §6.3: the driver of a package whose rows hold another package's records, refs into its keyed list, equals binwire.Verdict with the held set bindiff.HeldOf gives; a file whose key names no element of that list is refused `noEntry` by C++ (BINARY.md §6, DECISIONS 688), each such file named, and no other file is: the list keyed by a String, and keyed by an id enum.
func TestBinDriverForeign(t *testing.T) {
	t.Parallel()
	t.Run("String key", bdForeignString)
	t.Run("id enum key", bdForeignIDKey)
}

// bdForeignString: the driver of game.world, whose rows hold game.core's records, refs into its keyed list kinds (a String key) and into its baked table (held ids), and maps and lookups keyed by them, and of game.camp, on the good files and on the five bad ones; the four whose key names no kind are refused `noEntry` (DECISIONS 688).
func bdForeignString(t *testing.T) {
	t.Parallel()
	tone, core, world, camp := emberTone(), emberCoreFor(ir.ModeData), emberWorld(ir.ModeData)(), emberCamp()
	pkgs := []*ir.Package{tone, core, world, camp}
	drivers := bdForeignFiles(t, pkgs, []*ir.Package{world, camp})
	dir := t.TempDir()
	emberFiles(t, dir)
	var worldFiles, campFiles []bdFile
	add := func(list *[]bdFile, p *ir.Package, name, value string) {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)+binExt))
		if err != nil {
			t.Fatal(err)
		}
		v := bvValue(t, p, value)
		held := bindiff.HeldOf(pkgs, p, cppEmit(p))
		r, err := bindiff.Reference(p, v, data, binwire.Strict, held)
		if err != nil {
			t.Fatal(err)
		}
		*list = append(*list, bdFile{name, value, data, r})
	}
	for _, n := range []string{"zones", "bands", "start"} {
		add(&worldFiles, world, n, n)
	}
	add(&worldFiles, world, "bad/bands", "bands")
	var exempt []string
	for _, b := range emberBads {
		add(&worldFiles, world, "bad/"+b.name, "zones")
		exempt = append(exempt, "bad/"+b.name)
	}
	add(&campFiles, camp, "camp", camp.Values[0].Name)
	for i, c := range []struct {
		files  []bdFile
		exempt []string
	}{{worldFiles, exempt}, {campFiles, nil}} {
		bins, bdir, err := bdBuildFiles(t, drivers[i], bdBuildOpts{})
		if err != nil {
			t.Fatal(err)
		}
		accepted, refused := bdCompare(t, bdRun(t, bins, bdir, c.files), c.files, c.exempt...)
		if accepted == 0 || i == 0 && refused == 0 {
			t.Errorf("driver %d: %d files accepted, %d refused", i, accepted, refused)
		}
	}
}

// bdIDKeySources are a foreign keyed list keyed by an id enum: package kl, baked, whose perks are keyed by an id of its table items, none for axe, and whose Vault refs them in a field, a list, a map's keys and a stored result, which kl's hook resolves; package kh, in data mode, holds a Vault.
var bdIDKeySources = map[string]string{
	"kl/kl.canon": `/// Items and their perks, baked.
package kl

/// An item.
record Item {
  /// Its rank.
  rank: Int
}

/// The items.
let items: table Item = {
  sword { rank: 1 }
  shield { rank: 2 }
  axe { rank: 3 }
}

/// A perk of an item.
record Perk {
  /// Its item.
  item: ref items
  /// Its weight.
  w: Int
}

/// Perks, none for axe.
let perks: [Perk] keyed by item = [{ item: shield, w: 2 }, { item: sword, w: 1 }]

/// A vault, whose refs kl's hook resolves.
record Vault {
  /// A perk.
  perk: ref perks
  /// Perks.
  many: [ref perks]
  /// Counts by perk.
  by: {ref perks: Int}
  /// Its perk, stored.
  export fn best(self) -> ref perks { return self.perk }
}

emit cpp { out: "@out/cpp/kl", namespace: "bk::kl", mode: baked }
`,
	"kh/kh.canon": `/// A data package holding kl's Vault.
package kh

import kl

/// A holder.
record Hold {
  /// Its vault.
  vault: kl.Vault
}

/// The holder.
let hold: Hold = { vault: { perk: sword, many: [shield, sword], by: { sword: 1, shield: 2 } } }

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/kh", namespace: "bk::kh", mode: data }
`,
}

// bdIDKey is the project of bdIDKeySources.
var bdIDKey = bdProject{name: "kh", sources: bdIDKeySources, pkg: "kh", libcxx: true, values: []string{"hold"}}

// bdIDKeyBads are files of hold whose Vault names axe, an item no perk has, at each position it refs perks at: their name and the vault in the notation.
var bdIDKeyBads = []struct{ name, vault string }{
	{"field", `{"perk": "axe", "many": [], "by": {}, "$best": "sword"}`},
	{"list", `{"perk": "sword", "many": ["shield", "axe"], "by": {}, "$best": "sword"}`},
	{"map key", `{"perk": "sword", "many": [], "by": {"sword": 1, "axe": 2}, "$best": "sword"}`},
	{"stored result", `{"perk": "sword", "many": [], "by": {}, "$best": "axe"}`},
}

// bdHeldChain are hold's hostile files and mutants whose key no item has: C++ holds a ref into perks as kl's closed item id, the chain's leaf, and refuses `unknownValue` there, where binwire.Verdict, which holds no chain yet, reads on (DECISIONS 689, owed 121).
var bdHeldChain = []string{
	"hold: count.set", "hold: truncated.set", "hold: truncated.dup", "hold: mutant 24 [interesting]",
	"hold: mutant 31 [splice splice]", "hold: mutant 33 [splice]", "hold: mutant 36 [splice]", "hold: mutant 54 [interesting]",
}

// bdUnknownValue is the E8154 variant of a key no member of a held closed id has (BINARY.md §6.3).
const bdUnknownValue = "unknownValue"

// bdHeldChainWant is the verdict C++ must give f, one of bdHeldChain: binwire.Verdict's with perks held as kl's items, which must be `unknownValue` on a key no item has, before binwire's own first fault or where binwire accepts the file.
func bdHeldChainWant(t *testing.T, p *ir.Package, v *ir.Value, f bdFile, held binwire.Held) bindiff.Result {
	t.Helper()
	chain := maps.Clone(held)
	chain["kl.perks"] = held["kl.items"]
	refusal := func(h binwire.Held) *binwire.RefusalError {
		_, err := binwire.Verdict(p, v, f.data, binwire.Reader{Mode: binwire.Strict, Held: h})
		var r *binwire.RefusalError
		if errors.As(err, &r) {
			return r
		}
		return nil
	}
	at, own := refusal(chain), refusal(held)
	switch {
	case at == nil || at.Variant != bdUnknownValue || held["kl.items"][fmt.Sprint(at.Args[len(at.Args)-1])]:
		t.Errorf("%s: %+v with the chain held, want unknownValue on a key no item has", f.name, at)
	case own != nil && own.Offset <= at.Offset:
		t.Errorf("%s: binwire's own fault at byte %d is not after the key at byte %d", f.name, own.Offset, at.Offset)
	}
	return bdWant(t, p, v, f.data, chain)
}

// bdForeignIDKey: the driver of kh, whose row holds kl's Vault, refs into kl's keyed list perks keyed by an id enum, on its good file, its directed hostile set, its mutants and one file per position of the ref. The four whose key, a member of the id, names no perk are refused `noEntry` by every compiler (DECISIONS 688); each of bdHeldChain gives bdHeldChainWant's verdict; every other file binwire.Verdict's.
func bdForeignIDKey(t *testing.T) {
	t.Parallel()
	b := bdProjectOf(t, bdIDKey)
	bins, dir := bdBinaries(t, bdIDKey, nil)
	p, v := b.value(t, bdIDKey.pkg, "hold")
	held := brHeld(b.pkgs, p, nil)
	files := bdFiles(t, b, bdIDKey.pkg, bdIDKey.values, bdMutants)
	chained := 0
	for i, f := range files {
		if slices.Contains(bdHeldChain, f.name) {
			files[i].want, chained = bdHeldChainWant(t, p, v, f, held), chained+1
		}
	}
	if chained != len(bdHeldChain) {
		t.Errorf("%d files of bdHeldChain read, want all %d", chained, len(bdHeldChain))
	}
	var exempt []string
	for _, bad := range bdIDKeyBads {
		name, data := "bad "+bad.name, bvFile(t, p, v, `{"vault": `+bad.vault+`}`)
		files = append(files, bdFile{name, v.Name, data, bdWant(t, p, v, data, held)})
		exempt = append(exempt, name)
		if !files[len(files)-1].want.OK {
			t.Errorf("%s: binwire refuses it: a bad file must be a C++-only noEntry", name)
		}
	}
	bdCompare(t, bdRun(t, bins, dir, files), files, exempt...)
}
