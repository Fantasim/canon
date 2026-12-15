# Recipes

Run against the project of `canon guide data` (or `layers`, `logic`, `port`); request files are
in `req/`.

## Add an entry

```sh data
canon explain shop:items --depth 1
canon edit req/add-mace.json
canon check
```

```json req/add-mace.json
{"ops": [{"op": "addEntry", "path": "shop:items", "key": "mace", "source": "{ name: \"Mace\", kind: weapon, price: 80 }"}]}
```

The new file goes where the table's `@files` template says. On a stable table the key is
appended to `canon.lock` and is permanent (`canon guide cli`, undo). On a keyed list use `add`
(the key is a field of the value); on a map `addEntry`.

## Change a value safely

```sh data
canon explain 'shop:items.axe.price' --format json
canon edit req/revision.json
canon edit req/set-price.json
canon check
```

```json req/revision.json
{"ops": []}
```

```json req/set-price.json
{"ops": [{"op": "set", "path": "shop:items.axe.price", "value": 130}]}
```

`{"ops": []}` prints the current `revision`; put it in `"base"` when other writers may be
active. A value set by an active layer needs `--edit-layer <layer>`; a computed one is edited at
its source (`explain` shows it). Save the printed `undo` object as a file to revert.

## Add a field to a record on the wire

Add it with a default or as optional, so every literal and data file stays valid (a new
required field is `E3302` in every entry): `bundle: Int(1..) = 1 @json("nBundle")`. Then
`canon fmt`, `canon check`, `canon build`. The `$schema` fingerprint of emitted data changes:
`data`-mode runtimes refuse old data until rebuilt (the `.cbin` file's schema text, `E8154`). Deploy code
and data together.

## Rename a field (or type, function, let)

```sh data
canon rename shop:Item.price cost --dry-run
canon rename shop:Item.price cost
canon check
canon build
```

A field read from or written to JSON keeps its wire name (`@json("price")` is added when it had
none). Undo: the printed `undo` request, fed to `canon edit`. An entry key (non-stable) is data:
`{"op": "rename", "path": "shop:ranks[major]", "key": "colonel"}` moves every ref and map key.

## Retire a stable id

```sh data
canon refs shop:items.axe
canon edit req/retire.json
```

```json req/retire.json
{"ops": [{"op": "set", "path": "shop:starter[private]", "source": "[bow]"}, {"op": "set", "path": "shop:starter[captain]", "source": "[bow]"}, {"op": "retire", "path": "shop:items.axe"}]}
```

The edit writes the `retired` lock line. Any stored value whose `ref` points to the retired
one is `E3502` (new use of a retired entry), so repoint them all first, as the ops above do;
only a retired entry and a `past ref T` slot (`canon guide types`) may keep the key. Never delete,
rename or reuse a stable id (`E6001`, `E6002`). A `@codes` member is retired the same way (`Kind.old`).

## Add a check

Add `check cheapPotion: kind != potion or price <= 500 at price else "{name}: over 500"` to
the record, and `expect Item { name: "Elixir", kind: potion, price: 900 } fails cheapPotion` to
a `test` (`canon guide logic`). Then `canon fmt`, `canon check` (existing data may now fail: fix it or soften to `warn`),
`canon test --run potions`. An error outside every `expect` of a test (a `let` holding a computed value out
of its range) fails the test too, and `canon test` prints its warnings and honours `--max-warnings`.

## Test a package check

A package-level check (`check { … }`, `check name: …`) reads top-level values. Move no rule into
a function to test it: substitute the values it reads, in a test of the same package.

```sh logic
canon test crafting --run twice
canon test crafting
```

Write `expect package { levels: levels + [levels[1]] } fails uniqueIndex`, as the `crafting` package
of `canon guide logic` does, then `canon fmt`, `canon test`. A substituted name is a top-level
`let` of that package (`E5006` otherwise); the package is built again for each `expect package`, so
keep their number in step with `project.budget`.

## Load a JSON file and fix its findings

Write the type, then `let limits: Limits = load("data/limits.json")`.

```sh data
canon check --format json shop
canon fmt --json-sources
canon edit req/fix.json
```

```json req/fix.json
{"ops": [{"op": "set", "path": "shop:limits.players", "value": 120}]}
```

`--json-sources` normalizes loaded JSON once, before `canon edit` writes it. A wrong rule is
fixed in the type: wire names (`@json("...")`), `T?` with `@json(none: ...)`, a default,
`partial: true` for keys the type does not model.

## Port a legacy file

Clean names in Canon, the legacy names on the wire (`canon guide port` has the whole project).

1. Read the file and list its odd shapes: prefixed names, `0`/`1` flags, bitmasks, numbered
   columns, a tag with flat fields, file names, ids saved elsewhere, wrappers.
2. Write the types with clean names. Put each legacy key in `@json` (`canon guide wire`):
   `@json("szName")`, `Bool @json(int)`, `Duration @json(unit: s)`, `[Flag] @json(bits)`,
   `@json(pairs: [...])`, a variant `@json(inline)`; names of files are an `asset`; saved ids a
   `stable table` with a `@stable` field.
3. Read the file as it is: `let rows: stable table Row = load("data/file.json")`.
4. `canon check` until clean. Each finding names the file and the key: a missing flag is a new
   `Flag` member, a bad number is a data fix with `canon edit`. Never loosen the type to fit a
   bad row.
5. Write what stays irregular with a `local record` and a `@text` function, then `canon build`.
6. Commit `canon.lock`; check it with `canon lock check`.
7. `canon lint`: apply its fixes one at a time, linting again after each (`canon guide port`, step 6).

```sh port
canon check
canon explain guide.legacyport:weapons.axe.bonuses
canon edit req/port-axe-price.json
canon build
canon lock check
```

```json req/port-axe-price.json
{"ops": [{"op": "set", "path": "guide.legacyport:weapons.axe.price", "value": 130}]}
```

The edit rewrites `dwCost` in `data/weapons.json` and nothing else (an edit of a stable entry not
yet locked, or a new or retired one, also writes its lock lines): the legacy file stays in its legacy names (`canon guide cli`,
edit).

## Add a translation

Create `shop/shop.fr.canon` as in `canon guide views-i18n` (`fr` in `languages`), then
`canon check`: unknown keys are `E1702`, untranslated texts one `W1701` per package.

## Change a value for one environment

```sh layers
canon edit req/port.json --edit-layer staging
canon check --layer staging
canon explain 'app:config.server.port' --layer staging
```

```json req/port.json
{"ops": [{"op": "set", "path": "app:config.server.port", "value": 9100}]}
```

The edit writes `app/staging.layer.canon`, created when missing.

## Share feature flags with C++

Keep the flags in Canon and render the header the C++ build includes: one source of truth, and
no header to parse back (`load.defines` reads constants, not `#if` blocks). A file of a system
that is off is a `@text` fn returning `none` (`canon guide emit`).

```canon flags/flags.canon
/// Feature flags shared with the C++ build.
package flags

/// The arena system.
const ARENA = true

/// The header C++ includes: one `#define` per system that is on.
@text("Sys_Features.h")
export fn header() -> String {
  return "#pragma once\n{if ARENA { "#define SYS_ARENA\n" } else { "" }}"
}

emit text { out: "include" }
```

```text out/flags/include/Sys_Features.h
#pragma once
#define SYS_ARENA
```

## Legacy ids that C++ spells as `#define`s

A header that defines the names of enum members (`#define APP_MAIN 0`) must not be rendered by
`emit text`: Canon sees plain text there, so generated headers cannot guard against its macros and
a name the generated code also declares breaks in one include order only. Declare the enum and let
the compiler write the header: `@cpp(defines: "APP_")` on the enum writes
`windows.defines.gen.h` and guards every generated header (`canon guide emit`, C++ names).

```canon windows/windows.canon
/// Window ids shared with legacy C++ code.
package windows

/// The windows; the defines header holds `APP_MAIN 0` and `APP_OPTIONS 1`.
enum Window @cpp(defines: "APP_") {
  /// The main window.
  MAIN
  /// The options window.
  OPTIONS
}

emit cpp { out: "include", namespace: "windows", mode: types }
```

```text out/windows/include/windows.defines.gen.h
// GENERATED by canon from windows/. DO NOT EDIT.
#pragma once
#define APP_MAIN 0
#define APP_OPTIONS 1
```

The legacy code includes the defines header, new code uses `windows::Window::MAIN`. A package that
does not read `windows` and declares `APP_MAIN` too is `E8005`; the finding names the way out: rename it
with `@cpp(name:)`, rename the source of a derived name, rename a table id's entry, or use a type of
`windows` there (`canon guide emit`).
