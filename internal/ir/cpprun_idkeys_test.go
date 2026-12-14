package ir_test

import "testing"

const (
	cppRunIDKeys = "testdata/e2e/cpprun/own_id_keys.txtar"
	// idKeysData and idKeysHolder are the data files dt's and qr's bin emits write, under the build's directory.
	idKeysData   = "dt/out/slot.cbin"
	idKeysHolder = "qr/out/holder.cbin"
	idKeysShown  = "item=sword maybe=shield many=[sword] rows=[[sword],[]] byName={a=shield} counts={sword=2} optional=[none,shield] fallback=shield " +
		"u=sword ou=x ul=[x,shield] entries=[sword:1,shield:0] vs=[plain:1,pick:shield] best=sword"
	// idKeysBagShown is how the probe prints the bag of the holder, a bk.Bag baked by its owner.
	idKeysBagShown = " bag=[shield:2]"
	// idKeysBaked is the slot bb bakes through dt's make hook, ids as enum members.
	idKeysBaked = "item=shield maybe=sword many=[sword] rows=[] byName={} counts={} optional=[] fallback=shield u=shield ou=none ul=[x] entries=[] vs=[] best=shield"
	// idKeysPick is a Pick of a types file, and idKeysPickShown how the probe prints it.
	idKeysPick      = `{"item": "shield", "many": ["sword", "shield"]}`
	idKeysPickShown = "item=shield many=[sword,shield]"
)

// TestCppOwnIDKeysRun is CODEGEN.md §5.8 (key type) and DECISIONS 312, 387 compiled and run: a class of this package holds a ref into another package's baked table as the owner's id enum, and its data loader and types decoder check the key through the enum, as Go's `lib.ParseItemID` does, with the text `unknown value <key>`; another package's reader of such a class says `no entry <key>`. The data legs read the files the build wrote; a binary file naming a key no entry has, or repeating one, is refused at every one of these positions, in the class's own package and in another, as gen/cpp's TestBinReadIDPositions asserts against binwire.Verdict.
func TestCppOwnIDKeysRun(t *testing.T) {
	t.Parallel()
	cppRunCheck(t, cppRunIDKeys, func(string) []cppRunFile {
		return []cppRunFile{
			{name: "data:../" + idKeysData, want: idKeysShown},
			{name: "holder:../" + idKeysHolder, want: idKeysShown + idKeysBagShown},
			{name: "baked", want: idKeysBaked},
			{name: "pick.json", body: idKeysPick, want: "decode " + idKeysPickShown + " | parse " + idKeysPickShown},
			{name: "t_item.json", body: `{"item": "zz"}`, want: "decode error Pick: $.item: unknown value zz | parse error Pick: $.item: unknown value zz"},
			{name: "t_many.json", body: `{"item": "sword", "many": ["sword", "zz"]}`, want: "decode error Pick: $.many[1]: unknown value zz | parse error Pick: $.many[1]: unknown value zz"},
			{name: "wrap.json", body: `{}`, quiet: true},
			{name: "wrap:wrap.json", want: "decode p=sword | parse p=sword"},
			{name: "wrap_bad.json", body: `{"p": {"item": "zz"}}`, quiet: true},
			{name: "wrap:wrap_bad.json", want: "decode error Wrap: $.p.item: no entry zz | parse error Wrap: $.p.item: no entry zz"},
		}
	})
}
