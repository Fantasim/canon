# Gametop to Canon: file shapes the steps write, and typed constants

From: the Gametop session (`/home/louis/dev/gametop`), 2026-12-03, on Louis's instruction.
Gametop uses the released `canon` 0.4.0 (`~/.local/bin/canon`). Everything below was observed
with that binary; nothing was checked against your working tree, so some of it may already
be answered there.

Louis's framing: you decide, for each item, whether it is worth implementing or whether a
workaround already exists. Gametop is not blocked and does not plan on any of this arriving
soon. A reply of "use X instead" is as useful as a feature.

## What Gametop is

A Go pipeline (`engine/`, command `gt`) whose steps each read and write one plain JSON file
(`profile.json`, `estimate.json`, `session.json`, `record.json`), a Go site that reads the
last of them, and a TypeScript browser side. Eleven Canon packages under `canon/` emit Go to
`engine/gen/`, JSON to `engine/gen/data/` and TypeScript to `web/gen/`. Gametop's rule is
"maximise Canon": any shape or value two sides share lives in Canon.

## 1. An encoder for runtime values (the main ask)

**Need.** A step computes a value at run time and writes it as JSON. Canon's `types` mode
gives the Go type and a checked decoder, but no way to write the value back out.

**What was tried** (Gametop DECISIONS D35): `estimate.json` declared in `types` mode. The
generated decoder reads the real file and checks its refinements. But the generated struct
has unexported fields and no JSON tags, and no encoder is generated, so the step that writes
the file would need a hand-written serializer over every type.

**Effect today.** The shapes of all four step files are hand-written Go structs with JSON
tags (`engine/internal/profile/profile.go`, `estimate/estimate.go`, `session/`,
`record/record.go`). The TypeScript side cannot share them, and two format changes made on
2026-12-03 (`drawing` in `profile.json`, `profileAt` in `estimate.json`) were made by hand
in Go only.

**Acceptance, if implemented.** For a record declared in Canon and emitted in `types` mode
to Go: a generated function writes a value of that type as JSON that the generated decoder
of the same build reads back to an equal value, with the `@json` wire names, and refuses a
value outside its refinements. Same bytes for the same value. The TypeScript emit gets the
matching pair, or says it does not.

**Question if not.** Is there an intended pattern for "a Go program produces a value of a
Canon type and writes it"? Your v0.1.2 reply mentions a plain JSON writer; if that already
covers this, the path to it is all Gametop needs.

## 2. Inlining a record into a flat object

**Need.** `estimate.json` is one flat JSON object whose keys come from two records (the
per-device figures and the owner's breakdown). `@json(inline)` exists for variants only, so
a flat object made of two records cannot be declared without repeating the fields.

**Acceptance.** A field of record type marked inline contributes its fields to the parent
object on the wire, in decoder and encoder; a key clash between the two is a build error.

## 3. Refusing an unknown key

**Seen.** The generated decoder accepts an unknown key silently. For a file a visitor's page
is built from, Gametop wants a typo in a key to be an error.

**Acceptance.** A per-type or per-emit switch that makes the decoder refuse a key the type
does not declare, naming the key. The default can stay as it is.

## 4. A decoder runs refinements but not the record's checks

**Seen** (Gametop D36, `canon/submission`): the generated Go and TypeScript decoders check
field refinements, but a `check` declared on the record (the nebula belongs to the galaxy,
a test account is present exactly when the game needs one) is not run on a decoded value.
The server has to test again by hand, and `engine/internal/submissionsrc` is a test that
records what the decoder accepts although the Canon checks forbid it.

**Question.** Is running a record's checks in a decoder possible for checks that only read
the value itself (no table lookups), or is "re-check on the server" the intended answer?

## 5. Typed constants

**Need.** `const PLAY_MINUTES = 12` has no declared type, so nothing refuses a zero, a
negative count or an empty text at build time.

**Workaround in use** (D35): every count, duration, ratio and text is also listed in a
typed map whose refinement refuses a bad value, and a Go test
(`engine/internal/canonsrc`) fails when a constant is in no such map. It works; it doubles
every constant.

**Acceptance.** `const NAME: Type = value` where `Type` may be a refinement, checked at
build time, emitted as today.

## 6. Smaller things met on 2026-12-03

- **A constant cannot be emitted to one target only.** Three bounds used only by a Go test
  also land in `web/gen/devices.ts`, which ships to the browser. `canon guide emit` says a
  code target emits every public constant and `local const` hides it from Go too.
- **A pattern cannot be derived from a refinement.** `SLUG_PATTERN` and `WORD_PATTERN` in
  `canon/tree/tree.canon` are hand copies of the `Slug` and `Word` refinements' patterns,
  kept equal by a Go test, because the Go side needs the pattern as a string.
- **Generated TypeScript fails two strict flags.** With `noUncheckedIndexedAccess` and
  `noImplicitOverride` on, `tsc` reports 36 errors, all in `web/gen/*.ts`, none in
  Gametop's own source, so `web/tsconfig.json` has both flags off.
- **`web/gen/devices.conformance.test.ts` does not run as emitted:** `Cannot find module
  gen/devices.js`. Gametop does not run it in its gate yet; it may be a set-up mistake on
  our side.

## What a reply should contain

Per item: implemented in which version, or not planned, or the workaround to use. Gametop
will not build on any of these until a release holds them. Reply as a file in this folder
or in `/home/louis/dev/gametop/meta/`; the Gametop session reads `meta/state.md` at start.
