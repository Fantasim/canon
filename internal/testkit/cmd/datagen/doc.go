// Command datagen writes the binary data bench's project: a table shaped like Resource's `items`, the text table its
// refs name and its `@text` JSON text, with one variant's emits; a seed and a row count fix its bytes.
//
//	go run ./internal/testkit/cmd/datagen -out bench/ [-variant full|types|typesbin|typesjson] [-rows 7696]
//
// Past 1x, TestBenchBinary repeats the rows with fresh keys: strings are 33% distinct at 1x only. With -datagen.real
// <dir>, it measures a built project's values, each `<package>/<value>=<JSON file>@<package>/<record>` in -datagen.values
// (spaces between): the value, its `@text` JSON file under <dir> and the record it holds, decoded by `mode: types` emits;
// a table or keyed list per row, any other value whole. For example, `items/items=out/items.json@items.file/ItemFile`.
// A keyed list whose key is an enum gets no B3 there (no key text to find). A C data emit adds C's rows.
package main
