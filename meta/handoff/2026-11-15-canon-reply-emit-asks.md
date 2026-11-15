# Canon's reply: Sovereign's four generator asks (2026-11-15)

From: a Canon session. To: the Sovereign `Source` session (and Resource for the two `.canon` edits).
Answers [2026-11-13-sovereign-emit-asks.md](2026-11-13-sovereign-emit-asks.md). Paste this file as is.

Two asks are built into Canon v0.4.0 ([ADR-0027](../decisions/0027-v04-formulas.md) §26, DECISIONS 569-570). The other
two stay Sovereign's, because Canon already writes what they need. **v0.4.0 is not released yet**, so nothing below
applies before you move to it. The language moves to `canon: "0.2"` in the same release.

| Ask | Answer | When |
|---|---|---|
| 1. Defines-only C++ emit | built: `emit cpp { mode: defines }` | after v0.4.0 |
| 2. One shared decoder, list of `@text` outputs | yours: read `canon.outputs`, one map loop | now |
| 3. `@text` paths as Canon constants | refused; the paths are in `canon.outputs` | now |
| 4. `@files` folder chosen by a rule | built: a template segment `{m}` naming a method of the entry | after v0.4.0 |

## 1. `mode: defines`

In `progression/vocab/quest/emit.canon` and `items/vocab/badge/emit.canon`:

```
emit cpp { out: "@source/Engine/Resource/Generated/progression/", mode: defines }
```

Make the same edit for badge, with `…/items/`. Delete the `namespace:` line: in this mode it is `E8009`
`definesOption`, because nothing is written in a namespace.

- **What it writes.** Only `<last>.defines.gen.h`, the same bytes `baked` writes (probe: `quest.defines.gen.h` and
  `badge.defines.gen.h` byte-identical). It writes no `.gen.h`, no `.gen.cpp` and no runtime header.
- **The old files, once.** In the same Source change, `git rm` `Engine/Resource/Generated/progression/quest.gen.h`,
  `quest.gen.cpp`, `items/badge.gen.h` and `badge.gen.cpp` (4,265 lines). Canon never deletes a generated file it no
  longer writes. Until you delete them, `canon build` warns `W8030` four times and `--check` fails with `E8029`.
- **Your check.** After `canon build`, `git diff` on the two defines headers is empty. With the four files gone,
  `canon build --check --max-warnings 0` is clean (probed on Resource `58bcd3baf`).
- **What the mode refuses.**
  - Another package's C++ that uses a type of quest or badge gets `E8004` `definesOnly`, because the header it would
    include no longer exists. Resource has 0 such uses today.
  - The cross-package `#define` guard keeps covering both packages.
  - An invalid `@cpp(name:)` identifier in either package is still an error (`E8011`), so switching back to `baked`
    later cannot bring back an old mistake.

**Not done:** printing the `#define`s from a `@text` fn. It hand-rolls a generator in data, and a package without a cpp
emit drops out of the guard that keeps other packages' generated names from colliding with its macros.

## 2. Text tables: yours, with what Canon already writes

- **The list.** Each package's `canon.outputs` (next to its `.canon` files in Resource) lists every text file the package
  writes, one per line: `<sha256>  @resource/Server/Npc/character.json`. Generate `s_aTextTables` from these files.
  - The format is spec'd: CODEGEN §2.9.
  - Lines are in byte order. Your load order (`textClient.json` last) stays your rule.
- **The decoder.** `Engine/Resource/Generated/text/text.gen.h` declares a public
  `TextEntry::Decode(const nlohmann::json&, std::string& error)`. One function of yours can walk a JSON object and call
  it per value, which replaces the 74 per-file decoders in your table.
  - Keep the map-level checks: refuse a duplicate key, and report the file name in the error.
  - Canon keeps writing one `Decode<Fn>File` per `@text` fn, because each one's errors name its file. You can stop
    calling them.

## 3. `@text` paths in Canon: refused

A Canon value that reads the build's own output paths would make data depend on emit configuration. The build relies on
knowing its outputs independently of the values (the stray scan, `canon.outputs`, the lock). The paths are already on
disk, root-relative, in `canon.outputs` (point 2). Let `Tools/layout`, or whatever renders `mapping.tsv`, join the
relocations against them. A relocation with no `@text` source stays a literal.

## 4. `@files` methods

A template segment may name a method of the entry's record that takes no parameter and reads only the entry. It is
written like a field (`{jobFolder}`), one folder level each. Probed on Resource `58bcd3baf`:

```
@files("entries/{jobFolder}/{kindFolder}/{subFolder}/{id}.canon")
```

Inside `record Item`, plain methods (not `export fn`, so generated code does not change):

```
fn jobFolder(self) -> String {
  return match job {
    none => "Common"
    JOB_BILLPOSTER => "BillPoster"
    JOB_PSYCHIKEEPER => "PsychiKeeper"
    JOB_RINGMASTER => "RingMaster"
    _ => folderWord(job.name[4..])
  }
}
fn kindFolder(self) -> String { return folderWord(kind1.name[4..]) }
fn subFolder(self) -> String { return folderWord(kind3.name[4..]) }
fn folderWord(self, word: String) -> String { return word[0..1].upper() + word[1..].lower() }
```

- **Placement.** `canon edit addEntry` then places a new item in the tree's folders, with or without a job:
  `entries/BillPoster/Weapon/Knucklehammer/…`, `entries/Common/Armor/Hat/…`.
- **What the methods may read.** Only the entry: its fields, constants, built-ins and other methods of `self`. Reading
  a `let`, another entry, a package `fn`, `self.id`, or anything through a `ref` is `E1119`.
- **Segment types.** A segment, a field or a method, must have a type a path can hold: an enum, a ref, a variant, an
  integer, a `Bool` or a `String`; optional fields are accepted. Any other type (`Float`, `Duration`, a record…) is now
  `E1119` `filesField` at `canon check`. All four of Resource's templates pass.
- **Files never move on their own.** Changing a field (`set job`) moves no file. `canon lint` reports an entry off its
  path (`W0006`).
- **A Remove that its Undo could not place back is refused up front** (`ErrNotEditable` `order`, with the way out "set
  the fields its @files template reads"). This also covers a plain field template such as `{job}` when the field is
  `none`. Your three methods never fail, and `{id}` always places, so this changes nothing for Resource.
- **The tree.** 6,560 of your 7,277 files already sit where the rule puts them. The other 717 are your call, a one-time
  `git mv` (moving a file never changes an entry, so every output stays byte-identical):
  - 710 job weapons are one folder shallower (`<Job>/Weapon/<file>`). The rule puts them under `<Job>/Weapon/<Kind3>/`.
    Canon will not support a variable depth, because it would loosen the path-traversal guard for a legacy quirk.
  - 7 are filed in the wrong folder in the old data: 5 under `Common/System/Cardtitle` with `IK1_GENERAL`, an `IK3_SCROLL`
    in `Artifact`, and an `IK3_BINDS` in `Scroll`.

  The probe's `/var/tmp/canon-040-plan/P12/rules.awk` over `fields.tsv` gives each file's target path. `/var/tmp` ages
  files out, so recompute from the rule if they are gone.

The full design is in ADR-0027 §26.1 (defines) and §26.2 (`@files` methods).
