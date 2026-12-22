# C: `emit c`

This page is for a C programmer who has never seen Canon. Canon is a configuration language.
You write values in `.canon` files. The compiler `canon` checks them once, then writes C that
holds them. Your program links that C and reads the values. It never parses a file and never
checks a value again.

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
with a cursor: `Begin`, then `Next` until it returns `false`. A cursor is the loop that will
stay the same when data files arrive for C.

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
| `mode: data`, `mode: embedded` | `baked` |
| an `export fn` translated to code (an unbounded input) | make its inputs few (at most 8,192 cells), or give the package no C emit |
| an `input` field | keep those fields in a package without a C emit |
| a `String` constant over 4,095 bytes | shorten it, or make it a `let` |
| a list or map constant of records or collections | make it a `let` |
| a ref parameter or result whose C type is not an id | emit the target table's package `baked`, or pass the key |
| a type of a package with no C emit | give that package `emit c` |
| a C and a C++ emit in one directory | use two directories |

`canon guide errors` lists the codes.

## Baked C or data files

`baked` C is the only form C reads. Choose it when the values change with your releases. The
program needs no parser, no heap and no start-up step, and the data is read-only memory that
processes share. The price: a change to the values means a rebuild of the program.

When values must change without a rebuild, Canon writes data files (`emit json`, `emit bin`).
Canon writes no C reader for them in this release. Read the JSON with your own parser, or give
that part of the program a Go, C++ or TypeScript `data` emit (`canon guide binary`).

`mode: types` writes the constants, enums, ids and view structs, and no values.
