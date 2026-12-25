# Binary data

A package in `data` mode keeps its values out of the program: `emit bin` writes each of them to a
binary file (`<value>.cbin`), and the generated reader checks the file and builds the rows from it.
This topic chooses between the modes, moves a `@text` file and a `baked` package to `data`, gives
two copies of one target two modes, loads the file in C++, Go, C and TypeScript, checks the move with
`canon decode`, and lists the mistakes. The options of each emit are in `canon guide emit`.

## 1. Which mode

| Mode | The program gets | Take it when |
|---|---|---|
| `baked` (default) | the values compiled in | the data is small and changes only with the program |
| `data` | a reader and the file `emit bin` writes | the data is large, or changes more often than the program: a value change rebuilds only the file |
| `types` + `@text` | types and a decoder; the program reads its own plain file | a format outside Canon fixes the file (`canon guide port`, `canon guide emit`) |

A `data` file is binary, never text: `canon decode` prints it as JSON (section 6), and `.gitattributes`
marks it `binary` (`*.cbin binary`). A `data` emit reads only tables, keyed lists and records (`E8015`).

## 2. Moving a `@text` + `types` file to binary

Before: the `@text` fn computes the file, and the program reads it through a `types` decoder.

```canon fragment
/// The text file the runtime reads.
@text("items.json")
export fn itemsFile() -> table Item {
  return {
    club { name: "Club", price: 5, tags: ["blunt"] }
    dagger { name: "Dagger", price: 40, material: iron, tags: ["sharp", "small"] }
    crown { name: "Crown", price: 900, material: gold }
  }
}

emit text { out: "out/text/" }
emit go { out: "out/go/", package: "binarydata", mode: types }
```

The move, in four steps:

1. The body of the fn becomes a `let`.
2. The fn returns the `let`. The `let` holds the values and the fn only returns it, never the other
   way round: calling a `@text` fn is `E8021`.
3. `emit bin` writes the `let`, and a `data` emit with `values:` reads it.
4. The text file is unchanged: the fn returns the same value, so `emit text` writes the same bytes. The
   example below leaves `emit text` out to show only the new outputs; keep it while a program
   still reads the file.

```canon project.canon
project guide {
  canon: "0.2"
  languages: [en, fr]
  roots {
    guide_bin_go: "guide/binarydata/out/go"
    guide_bin_web: "guide/binarydata/out/web"
  }
  go_module {
    guide_bin_go: "example.com/binarydata"
  }
}
```

The fence is a minimal project; `examples/project.canon` declares the same two roots among many
others. `guide_bin_web` is the root of the data copy of the TypeScript (section 4); `guide_bin_go`
and its `go_module` give the Go copy under `out/go/` its import path, `example.com/binarydata`.

```canon guide/binarydata/items.canon
/// A shop's items, moved from a `@text` file read at run time to binary data. `canon guide binary`
/// walks through it.
package guide.binarydata

/// What an item is made of.
enum Material { wood, iron, gold }

/// One item of the shop.
record Item {
  /// Shown name.
  name: String(1..)
  /// Price in gold.
  price: Int(0..) = 0
  /// What it is made of.
  material: Material = wood
  /// Free words the search looks in.
  tags: [String] = []
}

/// Every item. The data file `emit bin` writes holds it, and so does the text file.
let items: table Item = {
  club { name: "Club", price: 5, tags: ["blunt"] }
  dagger { name: "Dagger", price: 40, material: iron, tags: ["sharp", "small"] }
  crown { name: "Crown", price: 900, material: gold }
}

/// The text file the old runtime reads: it returns the `let`, whose values it writes unchanged.
@text("items.json")
export fn itemsFile() -> table Item { return items }

emit json { out: "out/data/", values: [items] }
emit bin { out: "out/data/", values: [items] }
emit cpp { out: "out/cpp/", mode: data, values: [items] }
emit go { out: "out/go/", package: "binarydata", mode: data, values: [items] }
emit ts { out: "out/ts/items.ts" }
emit ts { out: "@guide_bin_web/items.ts", mode: data, values: [items] }
```

`emit bin` is the data form. `emit json` stays only to check the move (section 6).

## 3. Moving a `baked` package

A `baked` package has the values compiled into every copy. Moving it is two edits: an `emit bin`
that writes the values, and `mode: data` on each copy that loads them at run time.

```canon fragment
emit go { out: "out/go/", package: "binarydata" }
emit cpp { out: "out/cpp/" }
emit c { out: "out/c/" }
emit ts { out: "out/ts/items.ts" }
```

becomes

```canon fragment
emit bin { out: "out/data/" }
emit go { out: "out/go/", package: "binarydata", mode: data }
emit cpp { out: "out/cpp/", mode: data }
emit c { out: "out/c/", mode: data }
emit ts { out: "out/ts/items.ts", mode: data }
```

- A `data` emit whose value `emit bin` does not write is `E8153`: add the value to `values:` of
  `emit bin`, or leave `values:` out of both.
- A copy that does not load stays `baked`. Section 4 keeps both in one package.
- `data` refuses a package-level precomputed fn (no parameter) and a lookup fn (finite parameters
  with at most 8,192 combinations, or a `ref` into a table): `E8013`. A `@text` fn is not one, and a
  translated fn (`export fn twice(x: Int) -> Int`) is accepted. Keep the others in a `baked` package.
- C reads `data` too. Switching from `baked` changes your source where it uses a field getter, a
  record list's `At`, a record map's `ValueAt`, or `Get(v, id)` for a ref into a table of the
  same package that is not coded (`canon guide c`).

## 4. A copy that chooses its mode

A package may have several `go`, `cpp` or `ts` emits, so that one copy takes a mode of its own.
The example's two `ts` emits are one target in two modes: the first copy is `baked` (types and
values inside the file), the second is `data` and writes under the root `guide_bin_web`, the web
copy that fetches the file.

- The roots of the copies must differ: two copies of two emits under one owning root are `E8002`
  (`root`). The first copy has no root of its own, so it belongs to the project; the second
  names one. A package that imports this one uses the copy under its own root, or the only copy.
- The options of two emits must differ too (mode, `values`, Go's `package`, C++'s `namespace`): two
  emits that differ in nothing but `out` are `E8002` (`options`). Write one emit whose `out` lists
  both places.
- Two `cpp` emits (neither in `defines` mode) need two namespaces, `E8002` (`namespace`): one
  program that links both would hold two definitions of one class.
- `json`, `bin`, `view` and `text` stay one emit per package (`E8002`).

## 5. Loading in C++, Go, C and TypeScript

C++ `Items::Open(data, size, error)` takes bytes and does no I/O, `Items::Load(path, error)` reads a
file; Go has `OpenItems(b)` and `LoadItems(path)`. Both check the whole file and read every row at
open, and keep nothing of its bytes: the caller may free or reuse them. Getters cannot fail, and a
row never moves while the container lives (DECISIONS 401). A refusal is a null container with
`error` set in C++, an `error` in Go, and carries the `E8154` text of the first failure.

```c
std::string error;
auto items = guide::binarydata::Items::Load("items.cbin", error);
if (!items) { std::cerr << error << "\n"; return 1; }
if (const guide::binarydata::Item* dagger = items->Find("dagger")) {  // nullptr when absent
    std::cout << dagger->GetPrice() << "\n";
}
```

```text
items, err := binarydata.LoadItems("items.cbin")
if err != nil {
	return err
}
if dagger, ok := items.Find("dagger"); ok {
	fmt.Println(dagger.Price())
}
```

C (`emit c { out: "out/c/", mode: data, values: [items] }` beside the others, `canon guide c`,
"Data files") takes bytes too and does no I/O: the
caller reads, maps or links the file, and the bytes stay alive and unchanged while the container
is used. A row is read whole into a view. A value that takes a scratch has two more arguments
and a `ScratchSize`; `items` here takes none. A refusal is `false`, with the same text from
`canon_bin_render`.

```c fragment
#include <stdio.h>
#include "binarydata.gen.h"

static bool print_dagger(const uint8_t *bytes, size_t len) {
    guide_binarydata_Items items;
    guide_binarydata_ItemsRow row;
    guide_binarydata_ItemView item;
    canon_bin_error err;
    if (!guide_binarydata_Items_Open(&items, bytes, len, &err)) {
        char text[256];
        canon_bin_render(&err, "items.cbin", text, sizeof text);
        fprintf(stderr, "%s\n", text);
        return false;
    }
    if (guide_binarydata_Items_Find(&items, canon_str_of("dagger"), &row)) {
        guide_binarydata_Items_Read(&items, row, &item);
        printf("%lld\n", (long long)item.price);
    }
    return true;
}
```

TypeScript reads lazily and never reads a file. `openItems(bytes)` checks the head of the file.
`canonFetchHead(fetchRange)` gets that head in one request of its first 65,536 bytes (a second
one only when the head is longer). Then `load(fetchRange, keys?)` makes one request for each chunk
(256 rows) that holds one of the keys, or for every chunk not held when it has no keys;
`attach(chunk, bytes)` hands a chunk in from elsewhere. A read that needs a chunk not held throws,
naming it.

```text
const fetchRange: CanonFetchRange = async (start, end) => {
  const res = await fetch(url, { headers: { Range: `bytes=${start}-${end - 1}` } });
  return new Uint8Array(await res.arrayBuffer());
};
const items = openItems(await canonFetchHead(fetchRange));
await items.load(fetchRange, ["dagger"]);
const price = items.find("dagger")?.price;
```

For a lazy text table that a browser reads, use a table keyed by text id, never a
record holding a map: a record is one chunk, read whole at open.

## 6. Checking the move

`canon decode` prints the value a data file holds as the JSON document `emit json` writes, byte for
byte. After the move, the document of the data file is the document of the JSON the build wrote:

```sh binary
canon build
canon decode guide/binarydata/out/data/items.cbin
```

```text out/guide/binarydata/out/data/items.json
{
  "$schema": "guide.binarydata.Item@6c78573a",
  "rows": [
    {"$id": "club", "name": "Club", "price": 5, "material": "wood", "tags": ["blunt"]},
    {"$id": "dagger", "name": "Dagger", "price": 40, "material": "iron", "tags": ["sharp", "small"]},
    {"$id": "crown", "name": "Crown", "price": 900, "material": "gold", "tags": []}
  ]
}
```

A file built from other sources is refused with its schema text (`E8154`), such as the file of an
older build whose `Item` had another field (`stock`), decoded against the sources above:

```text
guide/binarydata/items.cbin: guide.binarydata.Item@21f9872e is the schema of no value an emit bin of the selected packages writes: select the package that emits it, or rebuild the file
```

## 7. Mistakes

| Mistake | Result |
|---|---|
| calling the `@text` fn from a value or a fn (a `test` block may) | `E8021` (`called`): read the `let` it returns |
| a `data` emit with no `values:` while the package has a public `let` of a list, a map or a scalar | `E8015`: that `let` is selected too; name the tables in `values:` |
| a `let` that is a list or a map | `E8015`: wrap it in a record, or make it a table |
| a package-level precomputed or lookup fn in a `data` package | `E8013`: keep that fn in a `baked` package (a translated fn is accepted) |
| a `data` emit with no `emit bin` for its value | `E8153` (`notWritten`): add the value to `emit bin` |
| code and data from different builds | the reader refuses the file at open: `built from schema <got>, this binary expects <want>. Rebuild the data or deploy the matching binary` |
| a server with no `Range` support, or one that compresses a `.cbin` | the reader refuses the bytes (`fetchLength`, or a length or checksum failure): serve the file with identity coding, or split it at deploy by `rangeOf` (the head, then one object per chunk). A file of at most 64 KiB served whole is read |
| `*.cbin` not marked `binary` in `.gitattributes` | under a `text` rule (such as a blanket `text eol=lf`) a checkout may rewrite it; the reader refuses it (`notData`) |
