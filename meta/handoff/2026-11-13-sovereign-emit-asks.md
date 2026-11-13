# Sovereign: four generator asks (2026-11-13)

From: the Sovereign `Source` session (Wave T of ADR L-0147, leftovers in `Source/meta/backlog.md`).
To: a Canon session. Paste this file as is.

**All four are not urgent. Opinion welcome**, including "no, do it another way" or "already
possible, here is how". Louis prioritizes. Nothing here blocks Sovereign today: each ask only
lets Sovereign delete code or hand-kept lists.

Measured on canon 0.3.0 (`06e9912b`), Resource `Config` at `00dde637b`, Source at `caa7217f4`.
Source paths are under `/home/louis/Desktop/Sovereign/Source`, Canon paths under
`/home/louis/Desktop/Sovereign/Resource/Config` (the sibling `../Resource` of Source).

## 1. A defines-only C++ emit

**Need.** A way to emit only the `@cpp(defines: ...)` header of a package, with no record or
decoder code beside it.

**Why.** Two vocab packages emit a full `baked` C++ module only because that emit also writes
the `#define` header Source includes. Nothing compiles or includes the module itself.

- `progression/vocab/quest/emit.canon`: `emit cpp { out: "@source/Engine/Resource/Generated/progression/", mode: baked, namespace: "sov::progression::quest" }`.
  Writes `Engine/Resource/Generated/progression/quest.gen.h` (2,639 lines) and `quest.gen.cpp`
  (1,508 lines), 4,147 lines. Source uses only `quest.defines.gen.h` (408 lines), included by
  `Client/UI/Guild/Guild/WndGuildV2.cpp`.
- `items/vocab/badge/emit.canon`: same shape, namespace `sov::items::badge`. Writes
  `items/badge.gen.h` (56), `badge.gen.cpp` (62) and `badge.defines.gen.h` (4 lines). Source
  uses only `badge.defines.gen.h` (`MoverInit.cpp`, `MoverSkill.cpp`, `MoverInventory.cpp`,
  `Game/Items/Badge/Badge.cpp`, `Game/Items/Badge/Tests/BadgeRecordParityTest.h`).

Check: `grep -rnaF 'quest.gen.h'` and `'badge.gen.'` over Source (build trees excluded) finds
only the generated files themselves (each `.gen.cpp` includes its own header). No `.vcxproj`,
`.cmake` or allowlist lists `quest.gen.cpp` or `badge.gen.cpp`. They are written and never built.

**Acceptance.** A mode or option (say `mode: defines`, your call) for which `emit cpp` writes
only the defines header(s). Then Sovereign switches those two emits and the two `.gen.h` and
`.gen.cpp` pairs are no longer written (4,265 lines gone from the tree). The `*.defines.gen.h`
files stay byte-identical, which Sovereign checks with `git diff` after `canon build`.

## 2. One decoder per shared map type, and a list of the `@text` outputs

**Need.** (a) When many outputs decode the same map type (`{String: TextEntry}`), generate one
decoder for the type, not one per output file. (b) An emitted list of the `@text` outputs, so a
runtime can enumerate them.

**Why.** Source has 74 text tables, each with its own generated decoder, all the same body
except the name.

- Decoders: `grep -rhaF "FlatMap<std::string, ::sov::text::TextEntry>> Decode" Engine/Resource/Generated --include='*.gen.h' | wc -l`
  gives 74 (74 in `.gen.cpp` too), spread over 14 headers. The one I read
  (`ai/npc/client.gen.cpp`, `DecodeCharacterTextFile`) is a map walk calling `Read_Text_TextEntry`.
  I did not diff all 74 bodies.
- Hand table: `Engine/Resource/Text/TextJson.cpp`, `s_aTextTables[]`, lines 105 to 150. It has
  74 rows `{ "<file>.json", &sov::<pkg>::<ns>::Decode<Name>File }` plus the final
  `TEXT_CLIENT_TABLE` row (`grep -c '^	{ "'` gives 74). Both counts match the claim. Adding or
  removing a text file means editing Canon and this table by hand.

**Acceptance.** Sovereign can (1) call one decoder for the map type and drop the 74 per-file
copies, and (2) build `s_aTextTables` from an emitted constant (file name for each `@text`
output of a package or group) instead of 74 hand rows. Rendered JSON stays byte-identical
(`canon build` writes nothing new). The emitted list needs a stable order; Sovereign's load
order today is the table order, with `textClient.json` last, so say whether order is
source order or sorted.

## 3. Each `@text` output path as a generated constant

**Need.** The path a `@text("...")` output is written to (root-relative, as the project knows
it) available to Canon code and to C++ as a constant.

**Why.** `engine/layout/layoutData.canon` restates paths Canon already knows. Its
`relocations` list (`Server\Mover\propMover.json` and so on) is read at boot by the pack layout
table (`Engine/Resource/Layout/LayoutTable.cpp`) and rendered into `Tools/layout/mapping.tsv`.
I count 133 relocation rows plus 1 prefix rule (`ThemeManager_`), so the claimed 134 is the
sum. The project holds 234 `@text` declarations in total (`grep -rn '^ *@text(' --include=*.canon`;
235 with a doc-comment mention). I did not measure how many of the 133 rows match a `@text` path
one to one: some are `emit json` outputs or plain files, so the real saving may be below 133.

**Acceptance.** A way to write the output path in Canon, for example a function or constant that
yields the `@text` output's resolved path, so `relocations` can be built from the outputs
instead of typed. `mapping.tsv` and the `engine.json` render stay byte-identical. A path that
has no `@text` source remains a literal.

## 4. An `@files` segment computed by a function

**Need.** In `@files("entries/{id}.canon")`, a segment that is the result of a function of the
entry, for example `{folder(it)}`, so new entry files land where a rule says.

**Why.** Item entry files keep the legacy tree's folders (job, kind), chosen by hand. The
declaration is `items/item.canon:332`, `@files("entries/{id}.canon")`.

Measured: `find items/entries -type f` finds 7,268 files, all `.canon`. 0 sit directly in
`entries/` (path depth 2). 710 are at depth 3 (`entries/<job>/<file>`), 6,558 at depth 4
(`entries/<job>/<kind>/<file>`). So 0 of 7,268 are at their `@files` path, as claimed. This is
by `find ... | awk -F/ '{print NF}'`, not a canon command. Canon loads them fine (a folder
"carries no meaning"), but `canon edit` `addEntry` writes new items flat, so the tree now
mixes two layouts.

**Acceptance.** `@files` accepts a function call over the entry's fields in a segment
(pure, build-time, like any `fn`). Sovereign then writes `folder(it)` returning
`<job>/<kind>`, and `canon edit` `addEntry` places a new item in the same folder the
converted ones use. Existing files are not moved by this ask; a later `canon fmt`-style move is
Sovereign's choice. Rendered output byte-identical.

## Paths

- Canon: `progression/vocab/quest/emit.canon`, `items/vocab/badge/emit.canon`,
  `engine/layout/layoutData.canon`, `engine/layout/layout.canon`, `items/item.canon`.
- Source: `Engine/Resource/Generated/progression/quest*.gen.*`,
  `Engine/Resource/Generated/items/badge*.gen.*`, `Engine/Resource/Text/TextJson.cpp`,
  `Engine/Resource/Layout/LayoutTable.cpp`, `meta/backlog.md` ("L-0147 wave T leftovers").
