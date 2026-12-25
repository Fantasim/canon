# C: `emit c`

This page is for a C programmer who has never seen Canon. Canon is a configuration language.
You write values in `.canon` files. The compiler `canon` checks them once, then writes C that
holds them. Your program links that C and reads the values. It never parses a file and never
checks a value again. (In `data` mode, below, the values are in a binary file instead, which the
generated C checks and reads.)

## Ask for C

A package is a group of `.canon` files. An `emit` line says what the compiler writes for it:

```canon fragment
emit c { out: "out/c/shop/", prefix: "shop" }
```

`out` is a directory. `prefix` starts every C name. Then run `canon build`.

## The files

| File | What it holds |
|---|---|
| `<last>.gen.h` | types, inline readers, constants. `<last>` is the last word of the package name |
| `<last>.gen.c` | the data and the readers that are not inline. Compile it |
| `canon_c.h` | the runtime: `canon_str`, the trap, bit readers. One per output directory |
| `<last>.defines.gen.h` | only when a declaration has `@cpp(defines:)` |
| `canon_c_bin.h`, `canon_c_bin.c` | `data` mode only: the reader of binary files (below) |

The examples on this page come from `examples/features/c`. Its package is `features.c`, so
the files are `c.gen.h` and `c.gen.c`. It imports a second package, `features.c.zoo`, whose
files are in the directory beside it. Compile every `.gen.c` you need:

```sh
cc -std=c99 -I out/c/shop main.c out/c/shop/c.gen.c out/c/zoo/zoo.gen.c -o main
```

The code is C99. It also compiles as C11, C17, C23 and, inside `extern "C"`, as C++17 and C++20.
It allocates nothing and needs no initialisation. The data is `const`.

The code blocks below are one program. Read them in order.

```c fragment
#include <stdio.h>
#include "c.gen.h"

/* A canon_str is a length and a pointer. It has no terminating NUL. */
static void print_str(const char *label, canon_str s) {
    printf("%s=%.*s\n", label, (int)s.len, s.ptr);
}
```

## Read a table

The sections from here to "Data files" describe `baked` mode, the default.

Every value has a container, `const shop_Items *`, that `shop_Get<Value>()` returns. A table is a
list of rows, each with a key. A row is a small handle, `shop_ItemsRow`. You pass the container
and the row to a getter.

```c fragment
static void read_table(void) {
    const shop_Items *items = shop_GetItems();
    shop_ItemsRow row;
    uint32_t i;
    for (i = 0; i < shop_Items_Len(items); ++i) {
        row = shop_Items_At(items, i);
        print_str("key", shop_Items_Key(items, row));
        print_str("name", shop_Items_GetName(items, row));
    }
    if (shop_Items_Find(items, canon_str_of("herb"), &row))
        printf("herb code=%u cheap=%d\n", (unsigned)shop_Items_GetCode(items, row), (int)shop_Items_IsCheap(items, row));
}
```

- `Find` looks a row up by its key. It returns `false` when there is none.
- `shop_Items_Get(items, id)` looks a row up by id. An id is an enum: `shop_ItemId_sword`.
- A table with a `@stable` integer field has a coded id. The enum values are those codes, so you
  may store them. `shop_ItemId_FromCode` and `shop_Items_FindByCode` go from a code to an id or a
  row.
- Other ids are positions. Store `shop_..._ToWire(id)`, a string, not the number.
- A getter's name says where it reads. `shop_Items_Price_GetGold` reads the price inside an item.
  A row handle of one place does not compile in another place's getter.

## Follow a ref

A `ref` names an entry of another table. The getter returns that table's id. You look the row up
with the target table's `Get`.

```c fragment
static void read_ref(void) {
    const shop_Items *items = shop_GetItems();
    const zoo_Monsters *monsters = zoo_GetMonsters();
    shop_ItemsRow sword = shop_Items_Get(items, shop_ItemId_sword);
    zoo_MonsterId buyer;
    if (shop_Items_GetSellTo(items, sword, &buyer))
        print_str("buyer", zoo_Monsters_GetName(monsters, zoo_Monsters_Get(monsters, buyer)));
}
```

## Read a list

A list inside a row is a handle, `canon_list`. Read it by index with `Len` and `At`. Or walk it
with a cursor: `Begin`, then `Next` until it returns `false`. A cursor is the loop to write: it
is the same in `data` mode, where `At` is slow.

```c fragment
static void read_list(void) {
    const shop_Items *items = shop_GetItems();
    shop_ItemsRow sword = shop_Items_Get(items, shop_ItemId_sword);
    canon_list tags = shop_Items_GetTags(items, sword);
    canon_cursor c;
    canon_str tag;
    shop_Items_Tags_Begin(items, tags, &c);
    while (shop_Items_Tags_Next(items, &c, &tag)) print_str("tag", tag);
    printf("tags=%u\n", (unsigned)shop_Items_Tags_Len(items, tags));
}
```

A map (`{K: V}`) is a `canon_map` with `KeyAt`, `ValueAt` and `Find`.

## Read an optional field

An optional field may have no value. Its getter returns `bool` and writes the value through a
pointer. It is `false` when there is none, and the output is then zero. Always test the `bool`.

```c fragment
static void read_optional(void) {
    const shop_Items *items = shop_GetItems();
    shop_ItemsRow sword = shop_Items_Get(items, shop_ItemId_sword);
    canon_str note;
    float discount;
    if (shop_Items_GetNote(items, sword, &note)) print_str("note", note);
    if (!shop_Items_Price_GetDiscount(items, shop_Items_GetPrice(items, sword), &discount)) puts("no discount");
}
```

## Read a variant

A variant is a value that is one of several cases, each with its own fields. Ask which case it
is with `GetKind`, or ask for one case with `As<Case>`. A field whose type depends on another
field works alike: `shop_Items_GetTargetBranch`, then `shop_Items_GetTargetAsFine`.

```c fragment
static void read_variant(void) {
    const shop_Items *items = shop_GetItems();
    shop_ItemsRow sword = shop_Items_Get(items, shop_ItemId_sword);
    canon_list effects = shop_Items_GetEffects(items, sword);
    uint32_t i;
    for (i = 0; i < shop_Items_Effects_Len(items, effects); ++i) {
        shop_Items_EffectsRow effect = shop_Items_Effects_At(items, effects, i);
        shop_Items_Effects_HealRow heal;
        print_str("effect", shop_EffectKind_ToName(shop_Items_Effects_GetKind(items, effect)));
        if (shop_Items_Effects_AsHeal(items, effect, &heal))
            printf("hp=%lld\n", (long long)shop_Items_Effects_Heal_GetHp(items, heal));
    }
}
```

## Read a whole record at once

`Read` fills a view: a plain struct with one member per field. An optional member ends in `_`
and is read with `Get`. Do not read a `_` member yourself.

```c fragment
static void read_view(void) {
    const shop_Items *items = shop_GetItems();
    shop_ItemView view;
    canon_str note;
    shop_Items_Read(items, shop_Items_Get(items, shop_ItemId_herb), &view);
    print_str("view", view.name);
    if (shop_ItemView_GetNote(&view, &note)) print_str("view note", note);
}
```

## Copy a string

A `canon_str` points into the program's read-only data. It has no NUL at the end. Print it with
`%.*s`. When a function needs a C string, copy it with `canon_str_copy`. It writes at most
`cap - 1` bytes and a NUL. It returns the whole length, so a result of `cap` or more means the
copy was cut. Compare two strings with `canon_str_eq`.

```c fragment
static void copy_string(void) {
    const shop_Shop *shop = shop_GetShop();
    canon_str name = shop_Shop_GetName(shop);
    char buf[8];
    size_t n = canon_str_copy(name, buf, sizeof buf);
    printf("copy=%s cut=%d\n", buf, (int)(n >= sizeof buf));
}
```

## Call a lookup

An `export fn` whose inputs are few (enums, `Bool`, refs, a bounded integer) is computed at
build time for every input. C reads the stored answer. A method with no input is stored too:
`shop_Items_IsCheap` above.

```c fragment
static void call_lookup(void) {
    canon_eval ev = {NULL, NULL, 0};
    int64_t price;
    printf("priceOf=%lld\n", (long long)shop_PriceOf(shop_Rarity_rare, shop_Element_WIND));
    price = shop_Bulk(&ev, 3);
    printf("bulk=%lld signals=%llu\n", (long long)price, (unsigned long long)ev.signals);
    price = shop_Bulk(&ev, 9);
    printf("bulk=%lld code=%s signals=%llu\n", (long long)price, ev.code, (unsigned long long)ev.signals);
}

int main(void) {
    read_table();
    read_ref();
    read_list();
    read_optional();
    read_variant();
    read_view();
    copy_string();
    call_lookup();
    return 0;
}
```

The program prints:

```text fragment
key=sword
name=Sword
key=shield
name=Shield
key=herb
name=Herb
herb code=20 cheap=1
buyer=Bear
tag=sharp
tag=steel
tags=2
note=Forged in Rinn.
no discount
effect=heal
hp=5
effect=buff
view=Herb
view note=Green.
copy=Rinn's  cut=1
priceOf=42
bulk=90 signals=0
bulk=10 code=E3204 signals=1
```

A lookup with an integer input takes a `canon_eval *` first. An input outside the range does not
stop the program. The call records `E3204` in `ev`, counts it in `signals`, and answers for the
lowest input. Zero `ev` before use. With `NULL` for `ev`, the call traps.

## The trap

A read that cannot answer stops the program. These are bugs, not data errors: `At` past `Len`,
an id no member holds, a parameter no member holds. The getters that return `bool` never stop it.

The stop is `CANON_C_TRAP()`. It is `abort()` in a hosted program and `__builtin_trap()` in a
freestanding GCC or Clang build. You may define your own before `canon_c.h` is read. It must not
return. Define it the same way for every file, so put it in one header and add it to every
compile:

```c fragment
/* trap.h */
#include <stdlib.h>
static inline void app_trap(void) { exit(3); }
#define CANON_C_TRAP() app_trap()
```

```sh
cc -std=c99 -include trap.h -I out/c/shop main.c out/c/shop/c.gen.c out/c/zoo/zoo.gen.c -o main
```

## Inline or `header: stable`

By default the header holds the readers, `static inline`, and they are fast. A data change can
change the header, so you rebuild every file that includes it. A program built with an old header
against new data fails to link. It never reads wrong bytes. A constant (`shop_MAX_STACK`) or an
enum value is compiled into your code, as any C constant is, so rebuild after you change one.

`header: stable` puts only prototypes in the header and the code in `.gen.c`. The example's
`zoo` package does this. Edit a value without adding, removing or reordering table entries, and
the header does not change. Separate programs and libraries can then share it. The price: every
read is a function call.

```canon fragment
emit c { out: "../out/c/zoo/", prefix: "zoo", header: stable }
```

## Leave out what you do not read

The data of each column is its own object. These flags drop what your program never reads:

```sh
cc -std=c99 -ffunction-sections -fdata-sections -Wl,--gc-sections -I out/c/shop main.c out/c/shop/c.gen.c out/c/zoo/zoo.gen.c -o main
```

## The prefix

C has no namespaces. `prefix` starts every name: `shop_Items_At`. Without it, the prefix is the
package name with `.` as `_`: `features.c` gives `features_c`. Give each
package its own: two packages with one prefix build only while no two of their names meet. A prefix is letters and digits in `_`-joined words, starting with a letter.
It may not be `canon`, start with `canon_`, or look like a C library name (`E` then a capital or
a digit; `is`, `to`, `str`, `mem` or `wcs` then a lower-case letter). When a derived name
collides or is reserved, rename it with `@c(name: "...")`.

## What C refuses

The compiler says so at build time, and each message names the way out.

| C does not take | Way out |
|---|---|
| `mode: embedded` | `baked`; or `data` over the `.cbin` linked into the program |
| an `export fn` translated to code (an unbounded input) | make its inputs few (at most 8,192 cells), or give the package no C emit |
| an `input` field | keep those fields in a package without a C emit |
| a `String` constant over 4,095 bytes | shorten it, or make it a `let` |
| a list or map constant of records or collections | make it a `let` |
| a ref parameter or result whose C type is not an id | emit the target table's package `baked`, or pass the key |
| a type of a package with no C emit | give that package `emit c` |
| a C and a C++ emit in one directory | use two directories |
| a `data` value that is not a table, keyed list or record (`E8015`) | wrap it in a record |
| a `data` value no `emit bin` writes (`E8153`) | add it to `values:` of `emit bin` |
| package functions, a method with a ref parameter or a key read of a value in `data` mode (`E8013`) | `baked`, or pass what it reads as a parameter |

`canon guide errors` lists the codes. `mode: types` writes the constants, enums, ids and view
structs, and no values.

## Baked C or data files

Both modes give the same containers and view structs. What differs is where the values are, and
that `data` has no field getters.

| | `baked` | `data` |
|---|---|---|
| Values are | constant data in the program; no RAM until touched | a `.cbin` file you read, map or link in |
| Start | none | `Open`, which checks every byte |
| One field of one row | a getter, 0.5 to 3.6 ns | `Find`, then `Read` of the whole row, 0.1 to 0.35 µs |
| 3 fields of every row | about 10 µs | 3 to 5 ms |
| A value change | rebuild the program | replace the file; a change of shape is refused at `Open` |
| Data you do not trust | not applicable | every byte is checked before any read |

The figures are for tables of 7,696 rows, x86-64, `-O2`, gcc 15 and clang 21, on a shared 24-core machine under load. The two columns were measured on different tables: compare orders of
magnitude only. The `data` table is a 1.1 MB file, whose `Open` takes 6 to 9 ms and a `Read` of
every row 5 to 7 ms. The reader keeps 40 bytes for a table and allocates nothing.

Choose `baked` when the values ship with the program and hot loops read its fields. Choose
`data` when the values change apart from the program, come from outside (a download, a patch,
a mod), should not be in the program image, or already sit in flash or a mapped file. When a
loop reads a few fields of every row many times, copy those fields into an array of your own
once, at start: the same three fields from such an array take 3 to 10 µs.

## Data files: `emit c { mode: data }`

In `data` mode the program holds no values. `canon build` writes each value to `<value>.cbin`,
and the generated C checks that file and reads it. Ask for both:

```canon guide/cdata/shop.canon
/// A shop that a C program reads from binary data files. `canon guide c` walks through it.
package guide.cdata

/// What an item is made of.
enum Material { wood, iron, gold }

/// Something a chest holds.
record Drop {
  /// What it is.
  name: String
  /// How many.
  count: UInt8 = 1
}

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
  /// Other names; an entry may be empty.
  aliases: [String?] = []
  /// What it gives.
  drops: [Drop] = []
  /// Numbers by name.
  stats: {String: Int} = {}
  /// A line for the shop window.
  note: String?
  /// The item it becomes.
  next: ref items?
}

/// Every item.
let items: table Item = {
  club { name: "Club", price: 5, tags: ["blunt"], next: dagger }
  dagger {
    name: "Dagger"
    price: 40
    material: iron
    tags: ["sharp", "small"]
    aliases: ["knife", none]
    stats: { "damage": 7 }
    note: "Light."
  }
  chest { name: "Chest", price: 900, material: gold, drops: [{ name: "coin", count: 20 }] }
}

/// What the server may change while it runs.
record Limits {
  /// The largest stack.
  maxStack: Int(1..) = 99
}

/// The limits in force.
@reload
let limits: Limits = { maxStack: 50 }

emit bin { out: "out/data/" }
emit c { out: "out/c/", mode: data, prefix: "app" }
```

Compile the package's `.gen.c` and one `canon_c_bin.c` per program, however many data packages it
has (every data directory gets the same copy):

```sh
cc -std=c99 -I out/c main.c out/c/cdata.gen.c out/c/canon_c_bin.c -o main
```

A `#define` from a `.defines.gen.h` that has the name of a view member rewrites that member:
include the defines header after the generated headers.

### Open

A container is a variable of yours. `Open` fills it from bytes you give:

- `app_Items_Open(&items, bytes, len, ..., &err)` checks the whole file, then returns `true`.
  A refused file returns `false`, sets `err` and leaves the container empty.
- `canon_bin_render(&err, "items.cbin", text, sizeof text)` writes the reason. `err.code` and
  `err.offset` say the same as numbers.
- A value whose rows hold a map, a keyed list, a nested table or a recursive type may take a
  **scratch**: `ScratchSize` says how many bytes this file needs (never more than 4 for each byte
  of the file, plus a fixed part for recursive types, as the header states beside `Open`). The buffer is free again when `Open`
  returns, and `Open` allocates nothing. Too small a scratch is refused (`CANON_BIN_SCRATCH`).
  Other values have no scratch parameters and no `ScratchSize`.
- **The bytes must stay alive and unchanged while you use the container.** Strings, lists and
  maps point into them, and reads after `Open` trust them. Never write into a mapped
  file: deploy a new file and `rename` it over the old one.

`Open` takes the bytes, not a path. Read the file into memory, map it, or link it into the
program. The program below reads it:

```c fragment
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "cdata.gen.h"

/* The whole file in memory of the program's own. A failed read gives a length of 0, which Open refuses. */
static uint8_t *read_file(const char *path, size_t *len) {
    FILE *f = fopen(path, "rb");
    uint8_t *bytes = NULL;
    long size;
    *len = 0u;
    if (f == NULL) return NULL;
    if (fseek(f, 0, SEEK_END) == 0 && (size = ftell(f)) > 0 && fseek(f, 0, SEEK_SET) == 0) {
        bytes = malloc((size_t)size);
        if (bytes != NULL && fread(bytes, 1u, (size_t)size, f) == (size_t)size) *len = (size_t)size;
    }
    fclose(f);
    return bytes;
}

static void print_refusal(const canon_bin_error *err, const char *file) {
    char text[256];
    canon_bin_render(err, file, text, sizeof text);
    printf("refused: %s\n", text);
}

/* items has a map, so its Open works in a scratch: ScratchSize says how many bytes this file needs. */
static uint32_t scratch[1024];
static bool open_items(app_Items *items, const uint8_t *bytes, size_t len) {
    canon_bin_error err;
    size_t need;
    if (!app_Items_ScratchSize(bytes, len, &need, &err)) {
        print_refusal(&err, "items.cbin");
        return false;
    }
    if (need > sizeof scratch) return false;
    if (!app_Items_Open(items, bytes, len, scratch, sizeof scratch, &err)) {
        print_refusal(&err, "items.cbin");
        return false;
    }
    return true;
}
```

A mapped file costs no private memory and its pages are reclaimable:

```c fragment
/* map.c */
#define _POSIX_C_SOURCE 200809L
#include <fcntl.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>
#include "cdata.gen.h"

/* The file's pages, read-only; NULL and a length of 0 when it cannot be mapped. */
const uint8_t *map_file(const char *path, size_t *len);
const uint8_t *map_file(const char *path, size_t *len) {
    struct stat info;
    void *at = MAP_FAILED;
    int fd = open(path, O_RDONLY);
    *len = 0u;
    if (fd < 0) return NULL;
    if (fstat(fd, &info) == 0 && info.st_size > 0)
        at = mmap(NULL, (size_t)info.st_size, PROT_READ, MAP_PRIVATE, fd, 0);
    close(fd);
    if (at == MAP_FAILED) return NULL;
    *len = (size_t)info.st_size;
    return at;
}
```

A linked file stays in flash or read-only memory. `xxd` writes it as an array; add `const`:

```sh
xxd -i limits.cbin | sed 's/^unsigned/const unsigned/' > limits_cbin.h
```

```c fragment
/* rom.c */
#include "cdata.gen.h"
#include "limits_cbin.h" /* const unsigned char limits_cbin[] and limits_cbin_len */

/* The file is part of the program: nothing is read and nothing is copied. A reload value still opens by snapshot. */
bool open_linked(app_Snapshot *snapshot, canon_bin_error *err);
bool open_linked(app_Snapshot *snapshot, canon_bin_error *err) {
    app_SnapshotBytes in;
    in.limits = limits_cbin;
    in.limits_len = limits_cbin_len;
    return app_Snapshot_Open(snapshot, &in, err);
}
```

The array needs no alignment: the reader never reads more than one byte at a time. A rebuilt
file of the same shape only relinks.

### Read

`At(items, i)` and `Find` give a row handle, and `Read(items, row, &view)` fills a view from it.
A `data` emit has no field getters: `Read` the row once and take the fields you need from the
view. A value that is a record has no rows: `Read(v, &view)`.

```c fragment
static void print_str(const char *label, canon_str s) {
    printf("%s=%.*s\n", label, (int)s.len, s.ptr);
}

/* Find the row, then Read it whole. An optional field has a Get on the view. */
static void read_one(const app_Items *items) {
    app_ItemsRow row;
    app_ItemView item;
    canon_str note, other;
    canon_cursor c;
    canon_str tag;
    uint32_t i, at;
    if (!app_Items_Find(items, canon_str_of("dagger"), &row)) return;
    app_Items_Read(items, row, &item);
    print_str("name", item.name);
    printf("price=%lld material=%d\n", (long long)item.price, (int)item.material);
    if (app_ItemView_GetNote(&item, &note)) print_str("note", note);

    /* A list of strings has a cursor. */
    app_Items_Tags_Begin(items, item.tags, &c);
    while (app_Items_Tags_Next(items, &c, &tag)) print_str("tag", tag);

    /* A list of optional values has no cursor: only At, which answers false for an empty one. */
    for (i = 0u; i < app_Items_Aliases_Len(items, item.aliases); ++i) {
        if (app_Items_Aliases_At(items, item.aliases, i, &other)) print_str("alias", other);
        else puts("alias=(none)");
    }

    /* A map is searched by its key. */
    if (app_Items_Stats_Find(items, item.stats, canon_str_of("damage"), &at))
        printf("damage=%lld\n", (long long)app_Items_Stats_ValueAt(items, item.stats, at));
}

/* A ref is a key: the program looks it up with the target's Find. A list of records fills a view. */
static void read_refs_and_records(const app_Items *items) {
    app_ItemsRow row, target;
    app_ItemView item, next;
    app_DropView drop;
    canon_cursor c;
    canon_str key;
    if (app_Items_Find(items, canon_str_of("club"), &row)) {
        app_Items_Read(items, row, &item);
        if (app_ItemView_GetNext(&item, &key) && app_Items_Find(items, key, &target)) {
            app_Items_Read(items, target, &next);
            print_str("club becomes", next.name);
        }
    }
    if (app_Items_Find(items, canon_str_of("chest"), &row)) {
        app_Items_Read(items, row, &item);
        app_Items_Drops_Begin(items, item.drops, &c);
        while (app_Items_Drops_Next(items, &c, &drop))
            printf("drop=%.*s x%u\n", (int)drop.name.len, drop.name.ptr, (unsigned)drop.count);
    }
}

/* A row handle is opaque: two name the same row when their bytes do. */
static void walk_all(const app_Items *items) {
    app_ItemsRow row, found;
    uint32_t i;
    for (i = 0u; i < app_Items_Len(items); ++i) {
        row = app_Items_At(items, i);
        if (app_Items_Find(items, app_Items_Key(items, row), &found) && memcmp(&row, &found, sizeof row) == 0)
            print_str("key", app_Items_Key(items, row));
    }
}

/* A loop that reads one field of every row many times keeps its own array of it, built once. */
#define MAX_ITEMS 64u
static int64_t prices[MAX_ITEMS];

static void copy_prices(const app_Items *items) {
    app_ItemView item;
    uint32_t i;
    int64_t total = 0;
    if (app_Items_Len(items) > MAX_ITEMS) return;
    for (i = 0u; i < app_Items_Len(items); ++i) {
        app_Items_Read(items, app_Items_At(items, i), &item);
        prices[i] = item.price;
    }
    for (i = 0u; i < app_Items_Len(items); ++i) total += prices[i];
    printf("total=%lld\n", (long long)total);
}
```

What surprises:

- A row handle is opaque. Compare two with `memcmp`.
- A `canon_str` has a length and no NUL.
- `At` on a list of integers, strings or records is slow: element `i` is reached by stepping
  over the ones before it, so a loop of `At` is quadratic. Walk a list with its cursor (`Begin`,
  `Next`), which every list of plain values or records has. A list of optional values or
  optional records has no cursor: use `At` (or `ReadAt`).
- `Find` on a map, and `At` and `KeyAt` of a map, are linear. Walk a map with its cursor too.
- A ref is a key, not a pointer: look it up with the target's `Find`. A ref into a table of the
  same package that is not coded is a `canon_str` here and an id in `baked`, so `Get(v, id)` becomes
  `Find(v, key, &row)`. That is the one change in your source when you switch modes (rebuild
  against the new header). `Get` and `GetId` exist in `data` mode for coded tables only.
- A literal union gives its text only.
- A `.gen.c` that has a getter returning `double` or `float` (a list of `Float`) does not
  compile with the -mgeneral-regs-only option of aarch64 compilers; `canon_c_bin.c` compiles with it.

### Snapshot

`@reload` values have no `Open` of their own: `app_Snapshot_Open` opens them all, from one
`app_SnapshotBytes`, and checks the refs between them. If a value of the snapshot takes a
scratch, `app_Snapshot_Open` takes it too, and `app_Snapshot_ScratchSize` gives the largest
need. There is no store: to reload, open a new snapshot over the new bytes and swap your own
pointer; keep the old one and its bytes while a reader uses them.

```c fragment
/* @reload values are opened together, from one set of bytes: all of them or none. */
static void read_snapshot(void) {
    app_Snapshot snapshot;
    app_SnapshotBytes in;
    app_LimitsView limits;
    canon_bin_error err;
    size_t len;
    uint8_t *bytes = read_file("limits.cbin", &len);
    in.limits = bytes;
    in.limits_len = len;
    if (app_Snapshot_Open(&snapshot, &in, &err)) {
        app_Limits_Read(app_Snapshot_Limits(&snapshot), &limits);
        printf("maxStack=%lld\n", (long long)limits.maxStack);
    } else {
        print_refusal(&err, "limits.cbin");
    }
    free(bytes);
}

int main(void) {
    app_Items items;
    canon_bin_error err;
    size_t len;
    uint8_t *bytes = read_file("items.cbin", &len);
    if (!open_items(&items, bytes, len)) {
        free(bytes);
        return 1;
    }
    read_one(&items);
    read_refs_and_records(&items);
    walk_all(&items);
    copy_prices(&items);
    read_snapshot();

    /* One changed byte refuses the whole file, and Open leaves the container empty. */
    bytes[len - 1u] ^= 1u;
    if (!app_Items_Open(&items, bytes, len, scratch, sizeof scratch, &err)) {
        print_refusal(&err, "items.cbin");
        printf("rows=%u\n", (unsigned)app_Items_Len(&items));
    }
    free(bytes);
    return 0;
}
```

The program prints (the last two lines: a changed byte):

```text fragment
name=Dagger
price=40 material=1
note=Light.
tag=sharp
tag=small
alias=knife
alias=(none)
damage=7
club becomes=Dagger
drop=coin x20
key=club
key=dagger
key=chest
total=945
maxStack=50
refused: items.cbin: byte 128: the checksum of chunk 0 does not match; rebuild or re-fetch the file
rows=0
```

Each value is one file. A ref into another file is checked only when a snapshot opens both;
otherwise `Find` may return `false`.

### Sizes

- **Stack.** The header states, beside each `Open` and `ScratchSize`, the most stack it takes at
  `-O2` or `-Os` (1,088 bytes for `app_Items_Open` here). A value of a recursive type also needs
  about 4 KB in each accessor that steps over it; the header says so.
- **Code.** `canon_c_bin.c` is about 10 KB of code and 13 KB of read-only data at `-O2`, 7 KB and
  13 KB at `-Os` (x86-64, gcc 15). Use `-Os` for the generated `.gen.c` on a small target, and
  drop the values you never open at link time with the flags of "Leave out what you do not read".
- `-DCANON_BIN_NO_TEXT` removes the messages and `canon_bin_render`: a refusal is then `code`
  and `offset`. `-DCANON_BIN_CRC_SMALL` swaps the 8 KB checksum tables for a 64-byte one, and the
  checksum is then about 12 times slower. With both, the runtime has 64 bytes of read-only data.
  Define them for every file.

### A freestanding target

The reader includes only `canon_c.h` and freestanding headers: no `string.h`, no allocation, no
global state. The trap rules above hold. A compiler may still emit calls to `memcpy`, `memmove`,
`memset` and `memcmp`: on a toolchain other than gcc and clang, supply those four.
