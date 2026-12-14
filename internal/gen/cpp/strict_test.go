package cppgen_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

const (
	shelvesFile = "shelves.json"
	itemsFile   = "items.json"
	configFile  = "config.json"
	// nestedOK arrays inside rows[0].waits (or items) make 512 levels with the file's object, rows, the row and the list.
	nestedOK  = 508
	shelvesOf = `{"$schema": "demo.shop.Shelf@0000000b", `
	// goodShelves is strict_main's dump of testdata/main/shop/good/shelves.json, unedited.
	goodShelves = "front:slots=-1,delete=7,i=30 back:slots=12,delete=8,i=31"
	// goodAnvilAir is Anvil's and Air's segments of strict_main's dump of items.json, unedited.
	goodAnvilAir = "Anvil:code=7,price=+1,weight=+150,bonus=-2,legacyMax=-1 Air:code=12,price=+0,weight=+0,bonus=0,legacyMax=0"
	// goodConfig is strict_main's dump of config.json's scale field, unedited.
	goodConfig = "config:scale=+1.5"
	// escapedShelf is a shelf whose id is WIRE.md §7.3's sample, "a<TAB>é/\"<ESC>".
	escapedShelf = `{"id": "a\t\u00e9/\"\u001b", "slots": 1, "items": [], "next": null, "delete": 8, "i": 31, "flags": 0, "waits": []}`
)

// caseMode is where a case's files come from and how the drivers load them.
type caseMode int

const (
	// shopFiles: testdata/main/shop/good, one file edited.
	shopFiles caseMode = iota
	// nestFile: testdata/main/nest/good/value.json, edited.
	nestFile
	// commaLocale: as shopFiles, loaded by the C++ driver under a locale whose decimal point is ','.
	commaLocale
)

// strictCase is a data file canon never writes, one edit from testdata/main/shop/good or
// testdata/main/nest/good (mode); want is the error after "<label>: ", dump the success line otherwise.
type strictCase struct {
	name, rule, file, old, new, want, dump string
	mode                                   caseMode
}

// strictCases are the rules of the decoders' shared vocabulary, each with a failing file.
func strictCases() []strictCase {
	deep := func(key string, n int) string {
		return `"` + key + `": [` + strings.Repeat("[", n) + strings.Repeat("]", n) + `]`
	}
	return append([]strictCase{
		{"good", "CODEGEN.md §7.6", shelvesFile, `"i": 30`, `"i": 30`, "", goodShelves, shopFiles},
		{"bom", "WIRE.md §3.1", shelvesFile, `{`, "\xef\xbb\xbf{", "", goodShelves, shopFiles},
		{"dupid", "WIRE.md §5.7, log-2026-09-24 loader parity (duplicate row ids)", shelvesFile,
			`"id": "back"`, `"id": "front"`, `$.rows[1].id: duplicate id "front" (first at $.rows[0])`, "", shopFiles},
		{"dupescaped", "WIRE.md §5.7, §7.3, log-2026-09-24 loader parity (an escaped key's token)", shelvesFile, "",
			shelvesOf + `"rows": [` + escapedShelf + `, ` + escapedShelf + `]}`,
			`$.rows[1].id: duplicate id "a\té/\"\u001b" (first at $.rows[0])`, "", shopFiles},
		{"reloadgood", "log-2026-09-24 loader parity (dump: every field, optionals, Config)", itemsFile,
			`"$schema": "demo.shop.Item@0000000a"`, `"$schema": "demo.shop.Item@0000000a"`, "",
			"Sword:code=300,price=+12.5,weight=+3.25,bonus=none,legacyMax=9 " + goodAnvilAir + " " + goodConfig, shopFiles},
		{"negzerofloat", "WIRE.md §5.1, log-2026-09-24 loader parity (-0 Float reads as +0)", itemsFile,
			`"price": 12.5`, `"price": -0`, "",
			"Sword:code=300,price=+0,weight=+3.25,bonus=none,legacyMax=9 " + goodAnvilAir + " " + goodConfig, shopFiles},
		{"negzerofloat32", "WIRE.md §5.1, log-2026-09-24 loader parity (-0.0 Float32 reads as +0)", itemsFile,
			`"weight": 3.25`, `"weight": -0.0`, "",
			"Sword:code=300,price=+12.5,weight=+0,bonus=none,legacyMax=9 " + goodAnvilAir + " " + goodConfig, shopFiles},
		{"float32round", "WIRE.md §5.1, log-2026-09-24 loader parity (Float32 rounds once, from the token)", itemsFile,
			`"weight": 3.25`, `"weight": 1.000000059604644775400625`, "",
			"Sword:code=300,price=+12.5,weight=+1.00000012,bonus=none,legacyMax=9 " + goodAnvilAir + " " + goodConfig, shopFiles},
		{"negzeroexp", "WIRE.md §5.1, log-2026-09-24 loader parity (-0e5 Float reads as +0)", itemsFile,
			`"price": 12.5`, `"price": -0e5`, "",
			"Sword:code=300,price=+0,weight=+3.25,bonus=none,legacyMax=9 " + goodAnvilAir + " " + goodConfig, shopFiles},
		{"negunderflow", "WIRE.md §5.1, log-2026-09-24 loader parity (a negative underflow reads as +0)", itemsFile,
			`"weight": 3.25`, `"weight": -1e-400`, "",
			"Sword:code=300,price=+12.5,weight=+0,bonus=none,legacyMax=9 " + goodAnvilAir + " " + goodConfig, shopFiles},
		{"case", "CODEGEN.md §5.13 (unknown keys are ignored: a key differing only in letter case is unknown, the field missing)", shelvesFile, `"slots": -1`, `"Slots": -1`, `$.rows[0].slots: missing`, "", shopFiles},
		{"cases", "DOCTRINE §5, CODEGEN.md §5.13 (the first missing field in declaration order)", shelvesFile, `"slots": -1, "items": ["sword", "anvil"], "next": "back", "b0": "warning", "v0": 3, "b1": "info", "v1": 5, "delete": 7, "i": 30`,
			`"Slots": -1, "items": ["sword", "anvil"], "next": "back", "b0": "warning", "v0": 3, "b1": "info", "v1": 5, "DELETE": 7, "I": 30`,
			`$.rows[0].slots: missing`, "", shopFiles},
		{"longs", "log-2026-09-24 loader parity (ASCII case rule)", shelvesFile, `"slots": -1`, "\"\u017flots\": -1", `$.rows[0].slots: missing`, "", shopFiles},
		{"dup", "WIRE.md §3.2", shelvesFile, `"i": 30`, `"i": 30, "i": 31`, `$.rows[0].i: duplicate key`, "", shopFiles},
		{"dupschema", "WIRE.md §3.2", shelvesFile, `"rows": [`, `"$schema": "demo.shop.Shelf@0000000b", "rows": [`, `$.$schema: duplicate key`, "", shopFiles},
		{"envrows", "CODEGEN.md §5.13 (unknown keys are ignored: a key differing only in letter case is unknown, the field missing)", shelvesFile, `"rows"`, `"ROWS"`, `$.rows: missing`, "", shopFiles},
		{"notobject", "WIRE.md §3.1, CODEGEN.md §5.13 (the top level is the record)", shelvesFile, "", `[]`, `$: expected an object`, "", shopFiles},
		{"trailing", "WIRE.md §3.1, CODEGEN.md §5.13 (a syntax error names its byte)", shelvesFile, "", shelvesOf + `"rows": []} {}`, "invalid JSON at byte 52", "", shopFiles},
		{"nultrailing", "WIRE.md §3.1, CODEGEN.md §5.13, DECISIONS 431 (a NUL ends no text)", shelvesFile, "", shelvesOf + `"rows": []}` + "\x00junk", "invalid JSON at byte 51", "", shopFiles},
		{"nulspace", "WIRE.md §3.1, CODEGEN.md §5.13, DECISIONS 431 (a NUL ends no text)", shelvesFile, "", shelvesOf + `"rows": []} ` + "\x00", "invalid JSON at byte 52", "", shopFiles},
		{"utf8", "WIRE.md §3.1", shelvesFile, `"id": "front"`, "\"id\": \"fr\xffont\"", `$.rows[0].id: not UTF-8`, "", shopFiles},
		{"surrogate", "WIRE.md §3.2", shelvesFile, `"id": "front"`, `"id": "\ud800"`, `$.rows[0].id: unpaired surrogate`, "", shopFiles},
		{"hugenum", "WIRE.md §3.3, CODEGEN.md §5.13 (a number token valid by JSON is refused at its field)", shelvesFile, `"delete": 7`, `"delete": 1e400`, `$.rows[0].delete: expected an integer`, "", shopFiles},
		{"deep", "WIRE.md §3.1", shelvesFile, `"waits": [1, 2]`, deep("waits", nestedOK+1),
			`$.rows[0].waits` + strings.Repeat("[0]", nestedOK+1) + `: nested deeper than 512 levels`, "", shopFiles},
		{"deepest", "WIRE.md §3.1", shelvesFile, `"items": ["sword", "anvil"]`, deep("items", nestedOK), `$.rows[0].items[0]: expected a string`, "", shopFiles},
		{"rowsnull", "log-2026-09-24 null envelope", shelvesFile, "", shelvesOf + `"rows": null}`, `$.rows: null`, "", shopFiles},
		{"rowsmissing", "log-2026-09-24 null envelope", shelvesFile, "", `{"$schema": "demo.shop.Shelf@0000000b"}`, `$.rows: missing`, "", shopFiles},
		{"rowskind", "log-2026-09-24 loader parity (kind)", shelvesFile, "", shelvesOf + `"rows": {}}`, `$.rows: expected an array`, "", shopFiles},
		{"valuenull", "log-2026-09-24 null envelope", configFile, "", `{"$schema": "demo.shop.Config@0000000c", "value": null}`, `$.value: null`, "", shopFiles},
		{"valuekind", "log-2026-09-24 loader parity (kind)", configFile, "", `{"$schema": "demo.shop.Config@0000000c", "value": []}`, `$.value: expected an object`, "", shopFiles},
	}, fieldCases()...)
}

// fieldCases break one field, key or row of a canon-written file.
func fieldCases() []strictCase {
	return append([]strictCase{
		{"nullfield", "WIRE.md §5.4", shelvesFile, `"slots": -1`, `"slots": null`, `$.rows[0].slots: null`, "", shopFiles},
		{"narrow", "TYPES.md §7.2", shelvesFile, `"slots": -1`, `"slots": 300`, `$.rows[0].slots: expected an integer from -128 to 127`, "", shopFiles},
		{"fraction", "WIRE.md §5.1", shelvesFile, `"slots": -1`, `"slots": 1.5`, `$.rows[0].slots: expected an integer from -128 to 127`, "", shopFiles},
		{"int", "WIRE.md §5.1", shelvesFile, `"delete": 7`, `"delete": "7"`, `$.rows[0].delete: expected an integer`, "", shopFiles},
		{"gap", "WIRE.md §5.14", shelvesFile, `"b0": "warning", "v0": 3, `, ``, `$.rows[0].b1: pairs slot after an empty one`, "", shopFiles},
		{"incomplete", "WIRE.md §5.14", shelvesFile, `"v0": 3, `, ``, `$.rows[0].b0: incomplete pairs slot`, "", shopFiles},
		{"incompletev", "WIRE.md §5.14", shelvesFile, `"b0": "warning", `, ``, `$.rows[0].v0: incomplete pairs slot`, "", shopFiles},
		{"nullslot", "WIRE.md §5.14", shelvesFile, `"v0": 3`, `"v0": null`, `$.rows[0].b0: null in a pairs slot`, "", shopFiles},
		{"nullslotk", "WIRE.md §5.14", shelvesFile, `"b0": "warning"`, `"b0": null`, `$.rows[0].b0: null in a pairs slot`, "", shopFiles},
		{"bits", "WIRE.md §5.3", shelvesFile, `"flags": 5`, `"flags": 13`, `$.rows[0].flags: unknown bits 0x8`, "", shopFiles},
		{"negbits", "WIRE.md §5.3", shelvesFile, `"flags": 5`, `"flags": -1`, `$.rows[0].flags: expected an integer from 0 to 9223372036854775807`, "", shopFiles},
		{"nullelem", "WIRE.md §5.4", shelvesFile, `"waits": [1, 2]`, `"waits": [1, null]`, `$.rows[0].waits[1]: null`, "", shopFiles},
		{"nullref", "WIRE.md §5.4", shelvesFile, `"items": ["sword", "anvil"]`, `"items": ["sword", null]`, `$.rows[0].items[1]: null`, "", shopFiles},
		{"nullrow", "WIRE.md §5.4", shelvesFile, `"rows": [`, `"rows": [null, `, `$.rows[0]: null`, "", shopFiles},
		{"rowkind", "log-2026-09-24 loader parity (kind)", shelvesFile, `"rows": [`, `"rows": [3, `, `$.rows[0]: expected an object`, "", shopFiles},
		{"int01", "WIRE.md §5.2", itemsFile, `"isTradable": 1`, `"isTradable": 2`, `$.rows[0].isTradable: expected an integer from 0 to 1`, "", shopFiles},
		{"float32", "WIRE.md §5.1", itemsFile, `"weight": 3.25`, `"weight": 1e39`, `$.rows[0].weight: expected a number that fits Float32`, "", shopFiles},
		{"float", "log-2026-09-24 loader parity (kind)", itemsFile, `"price": 12.5`, `"price": "x"`, `$.rows[0].price: expected a number`, "", shopFiles},
		{"uint64", "TYPES.md §7.2", itemsFile, `"amount": 9000000000`, `"amount": -1`, `$.rows[1].reward.amount: expected an integer from 0 to 9223372036854775807`, "", shopFiles},
		{"code", "WIRE.md §5.3", itemsFile, `"element": 300`, `"element": 5`, `$.rows[0].element: unknown value 5`, "", shopFiles},
		{"coderange", "WIRE.md §5.3", itemsFile, `"element": 300`, `"element": 70000`, `$.rows[0].element: expected an integer from 0 to 65535`, "", shopFiles},
		{"enum", "WIRE.md §5.3", itemsFile, `"tone": "series-1"`, `"tone": "loud"`, `$.rows[0].tone: unknown value loud`, "", shopFiles},
		{"enumkind", "log-2026-09-24 loader parity (kind)", itemsFile, `"tone": "series-1"`, `"tone": 3`, `$.rows[0].tone: expected a string`, "", shopFiles},
		{"order", "CODEGEN.md §7.6 (declaration order)", itemsFile, `"code": 300, "label": "Sword"`, `"label": 3, "code": "x"`, `$.rows[0].code: expected an integer from 0 to 65535`, "", shopFiles},
		{"orderconv", "CODEGEN.md §7.6 (declaration order)", itemsFile, `"tone": "series-1", "element": 300`, `"tone": "loud", "element": "x"`, `$.rows[0].tone: unknown value loud`, "", shopFiles},
	}, keyCases()...)
}

// keyCases break a row's `$` key, a variant, a path or a list.
func keyCases() []strictCase {
	return []strictCase{
		{"tag", "WIRE.md §5.6", itemsFile, `"type": "item", "itemId": "II_GEM"`, `"type": "gem", "itemId": "II_GEM"`, `$.rows[0].reward.type: unknown case gem`, "", shopFiles},
		{"nulltag", "WIRE.md §5.6", itemsFile, `"type": "item", "itemId": "II_GEM"`, `"type": null, "itemId": "II_GEM"`, `$.rows[0].reward.type: null`, "", shopFiles},
		{"notag", "WIRE.md §5.6", itemsFile, `"type": "item", "itemId": "II_GEM"`, `"itemId": "II_GEM"`, `$.rows[0].reward.type: missing`, "", shopFiles},
		{"nullrecord", "WIRE.md §5.4", itemsFile, `{"x": 3, "y": 4}]`, `null]`, `$.rows[0].path[1]: null`, "", shopFiles},
		{"recelem", "log-2026-09-24 loader parity (kind)", itemsFile, `"path": [{"x": 1, "y": 2}, {"x": 3, "y": 4}]`, `"path": [1]`, `$.rows[0].path[0]: expected an object`, "", shopFiles},
		{"list", "log-2026-09-24 loader parity (kind)", itemsFile, `"tags": ["sharp", "metal"]`, `"tags": "x"`, `$.rows[0].tags: expected an array`, "", shopFiles},
		{"elem", "log-2026-09-24 loader parity (kind)", itemsFile, `"tags": ["sharp", "metal"]`, `"tags": ["sharp", 3]`, `$.rows[0].tags[1]: expected a string`, "", shopFiles},
		{"tablerow", "WIRE.md §5.4", itemsFile, `"rows": [`, `"rows": [null, `, `$.rows[0]: null`, "", shopFiles},
		{"nullpath", "WIRE.md §5.5.3", itemsFile, `"legacy": {"max": 9}`, `"legacy": null`, `$.rows[0].legacy: null`, "", shopFiles},
		{"pathkind", "WIRE.md §5.5.3", itemsFile, `"legacy": {"max": 9}`, `"legacy": 3`, `$.rows[0].legacy: expected an object`, "", shopFiles},
		{"pathcase", "WIRE.md §5.5.3, CODEGEN.md §5.13 (unknown keys are ignored: a key differing only in letter case is unknown, the field missing)", itemsFile, `"legacy": {"max": 9}`, `"legacy": {"MAX": 9}`, `$.rows[0].legacy.max: missing`, "", shopFiles},
		{"nopath", "WIRE.md §5.5.3", itemsFile, `"legacy": {"max": 9}, `, ``, `$.rows[0].legacy.max: missing`, "", shopFiles},
		{"tagcase", "WIRE.md §5.6, CODEGEN.md §5.13 (unknown keys are ignored: a key differing only in letter case is unknown, the field missing)", itemsFile, `{"type": "item", "itemId": "II_GEM"`, `{"Type": "item", "itemId": "II_GEM"`, `$.rows[0].reward.type: missing`, "", shopFiles},
		{"casefield", "WIRE.md §5.6, CODEGEN.md §5.13 (unknown keys are ignored: a key differing only in letter case is unknown, the field missing)", itemsFile, `"itemId": "II_GEM"`, `"ItemId": "II_GEM"`, `$.rows[0].reward.itemId: missing`, "", shopFiles},
		{"inlinecase", "WIRE.md §5.6, CODEGEN.md §5.13 (unknown keys are ignored: a key differing only in letter case is unknown, the field missing)", configFile, `"itemId": "II_KEY"`, `"itemID": "II_KEY"`, `$.value.itemId: missing`, "", shopFiles},
	}
}

// label is the decoder that reads the case's file, its errors' label (CODEGEN.md §5.13).
func (c strictCase) label() string {
	switch {
	case c.mode == nestFile:
		return holderDoc
	case c.file == shelvesFile:
		return shelfRows
	case c.file == configFile:
		return configDoc
	}
	return itemRows
}

// write writes the case's files under dir and returns the drivers' argument and expected line:
// the dump of the decoded values, or the decoder's error after its label.
func (c strictCase) write(t *testing.T, dir string) (arg, want string) {
	t.Helper()
	caseDir := filepath.Join(dir, c.name)
	path := filepath.Join(caseDir, c.file)
	c.writeFiles(t, caseDir)
	want = c.dump
	if c.want != "" {
		want = c.label() + ": " + c.want
	}
	switch {
	case c.mode == nestFile:
		return "nested=" + path, want
	case c.file == shelvesFile:
		return "shelves=" + path, want
	case c.mode == commaLocale:
		return "reload:" + commaLocaleName + "=" + caseDir, want
	}
	return "reload=" + caseDir, want
}

// writeFiles copies shelves.json alone, items.json and config.json together, or (nested)
// demo.nest's single value.json, into caseDir, applying the case's one edit to c.file.
func (c strictCase) writeFiles(t *testing.T, caseDir string) {
	t.Helper()
	if c.mode == nestFile {
		copyFile(t, filepath.Join("testdata", "main", "nest", "good", c.file), filepath.Join(caseDir, c.file), func(b []byte) []byte {
			return c.applyEdit(t, b)
		})
		return
	}
	files := []string{itemsFile, configFile}
	if c.file == shelvesFile {
		files = []string{shelvesFile}
	}
	for _, f := range files {
		copyFile(t, filepath.Join("testdata", "main", "shop", "good", f), filepath.Join(caseDir, f), func(b []byte) []byte {
			if f != c.file {
				return b
			}
			return c.applyEdit(t, b)
		})
	}
}

// applyEdit is the case's one edit: old "" replaces the whole file with new.
func (c strictCase) applyEdit(t *testing.T, b []byte) []byte {
	t.Helper()
	switch {
	case c.old == "":
		return []byte(c.new)
	case !bytes.Contains(b, []byte(c.old)):
		t.Fatalf("%s: %s holds no %s", c.name, c.file, c.old)
	}
	return bytes.Replace(b, []byte(c.old), []byte(c.new), 1)
}
