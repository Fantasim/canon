# Canon implementation plan

Status: **normative for the implementation team**, for language version 0.2. This document says
how the compiler is built: the module layout, the interfaces frozen before work starts, who owns
what, the milestones and their acceptance tests, the test strategy, the behaviour of the commands
that are not language semantics, versioning, platforms and libraries.

Settled here: AUDIT ORG-01..03, NFR-01..05, CLI-01..05, the parts of DIAG-01 about the code
registry, and DECISIONS 25 (the code doctrine, §12). The choices this plan once marked
**[confirm]** are accepted (DECISIONS 24, meta/spec-phase/review/ACCEPTED-CHOICES.md).

Inputs, in order of authority: DECISIONS.md, AUDIT.md (accepted answers), the companion documents
in `spec/`, SPEC.md, CLI.md. When a companion document and this plan disagree about *behaviour*,
the companion document wins; this plan wins about *code organisation*.

---

## Contents

1. [Principles](#1-principles)
2. [Repository and module layout](#2-repository-and-module-layout)
3. [Package map](#3-package-map)
4. [Interfaces frozen first](#4-interfaces-frozen-first)
5. [Owners and order of work](#5-owners-and-order-of-work)
6. [Milestones](#6-milestones)
7. [Test strategy](#7-test-strategy)
8. [Command behaviours](#8-command-behaviours)
9. [Versioning](#9-versioning-nfr-03)
10. [Platforms](#10-platforms-nfr-04)
11. [Libraries](#11-libraries)
12. [Code doctrine](#12-code-doctrine)
13. [Open issues](#13-open-issues)

---

## 1. Principles

1. **One evaluator.** Canon expressions are evaluated only in `internal/eval`. The CLI, the
   language server, the studio (through `Evaluate`) and conformance vectors all call it.
2. **Contracts before code.** The interfaces of §4 are written, reviewed and frozen in M0. Each
   module is then built against them, with hand-built fixtures, before its producers exist.
3. **Tests are the spec made executable.** Every numbered rule in a companion document has a test
   that names it: by its rule id where the document numbers its rules (`// API.md E14`,
   `// VIEWMODEL.md G19`), else by its section (`// WIRE.md §5.4`).
4. **Deterministic by construction.** No output depends on Go map order, goroutine scheduling,
   directory listing order, the clock, the environment or the absolute checkout path (NFR-05).
5. **No cgo, no network.** `canon` is one static binary (CLI.md §1).
6. **One code doctrine.** The compiler's own Go code follows the fleet's code doctrine, enforced by
   the project's copy of the auditor and by `make check` (§12, DECISIONS 25).

---

## 2. Repository and module layout

The compiler lives in `services/configlang/` (this directory), as one Go module.

```
services/configlang/
  go.mod                      module github.com/fantasim/canonlang, go 1.25
  Makefile                    `make check` (§12.2)
  SPEC.md CLI.md DECISIONS.md AUDIT.md README.md MOCKUP-GAPS.md
  spec/                       companion documents (normative), spec/ERRORS.md the code catalogue
  tools/audit/                the code auditor, its own Go module (§12)
  .sovaudit/                  the auditor's ratchet baseline and per-repo state (§12.3)
  api/                        package canon: the public API (API.md)
  api/vm/                     view-model Go structs, generated from spec/viewmodel.schema.json
  cmd/canon/                  main package: flag parsing only, calls internal/cli
  internal/…                  every other package (§3)
  editors/vscode/             TextMate grammar and the VS Code extension (M5)
  examples/                   language examples = golden tests (own go.mod, see below)
  examples/_fixtures/         minimal copies of the files the examples load (ORG-02, §7.3)
  examples/features/          one small example per feature no other example covers (ORG-03, §7.9)
  bench/                      generated benchmark project (not committed; §7.6)
```

- **Module path.** `github.com/fantasim/canonlang` (DECISIONS 23). The repository is public, so
  every contributor runs the same gate (§12).
- **Go version.** The compiler is written for Go 1.25 (`go 1.25` in go.mod). Generated code
  targets the current Go release only (CG-10, DECISIONS 205); the two are independent.
- **Import path of the API.** The public package is `github.com/fantasim/canonlang/api`, package
  name `canon` (API.md §1.1). ORG-01 named it `api`; the directory keeps that name, the package is
  `canon` so callers write `canon.Open`.
- **examples/ is its own module.** `examples/pipeline/expected/go/*.go` are Go files; as part of the
  compiler module, a broken golden would break `go build ./...`. `examples/go.mod`
  (`module github.com/fantasim/canonlang/examples`) excludes them. The golden harness compiles
  generated Go in a temporary module instead (§7.8). It is needed from the start: the pipeline
  golden `examples/pipeline/expected/go/potions.gen.go` imports `example.com/potions/rt`, so
  `go build ./...` at the module root fails without `examples/go.mod`.
- **tools/audit/ is its own module** too (§12.1): the compiler never imports it, and its
  dependencies (golangci-lint as a tool) stay out of the compiler's `go.mod`.

---

## 3. Package map

ORG-01's table, adjusted: `source` (file set and positions) is split out so every module shares
one position type; JSON sources get their own syntax tree (`jsonsrc`) because both `load` and
`edit` need positions and lossless re-printing; `wire`, `lock`, `i18n`, `views`, `build`,
`workspace`, `convert`, `cli` and `testkit` are added (`infer` dropped, DECISIONS 188).

| Package (under `internal/` unless noted) | Owns | Implements | Consumes |
|---|---|---|---|
| `source` | file set, file ids, byte positions, line tables, display paths (`@root/...`) | API.md §1.3 | — |
| `diag` | code registry generated from `spec/ERRORS.md` (`cmd/diaggen`), finding builders, `Finding`, sorting, truncation, text and JSON rendering | DIAG-01..03, ERRORS.md, API.md §4 | source |
| `syntax` | lexer (modes, interpolation, regex rule), parser, lossless token stream with trivia, AST | GRAMMAR.md | source, diag |
| `format` | printer over the AST and trivia; comment attachment | FORMATTER.md (FMT-01) | syntax |
| `jsonsrc` | JSON reader with byte spans and RFC 6901 pointers; canonical source-JSON printer | WIRE.md (LOD-02), FORMATTER.md (FMT-02) | source, diag |
| `project` | `project.canon` schema, roots, `project.local.canon`, root presence (`E1013`, `E1014`), path normalization (`E7001`), package discovery, file set scan | SPEC §3, GRM-07, GEN-04 | syntax, source |
| `types` | type representation, aliases, dependent type functions, assignability, joins | TYPES.md | syntax |
| `value` | immutable values, identity, `Prov`, equality, canonical text form | EVALUATION.md, STD-06 | types, source, diag |
| `check` | resolver + bidirectional type checker for declarations, bodies, views, translations, layers; the `Folder` interface through which it folds constants with `eval` (§4.7) | TYPES.md, GRAMMAR.md (names), RES-01..09 | syntax, types, project, value |
| `eval` | interpreter, budget, freezing / copy-on-write, poisoning, layer application; `eval/std` stdlib; the `Host` interface through which it reaches `load` and `verify` (§4.8) | EVALUATION.md, STDLIB.md | check, value |
| `wire` | wire decode (JSON, CSV cells) into values; canonical JSON encode | WIRE.md | value, types, jsonsrc |
| `load` | `load`, `load.dir`, `load.defines`, `load.csv`, `load.text`, `at:`, globs, assets listing cache | SPEC §13, LOD-01..11, TYP-21 | wire, project, value |
| `verify` | refinements, refs, keys, dependent types, assets (EVALUATION.md §1: stage B, verify) | TYPES.md (verification), EVALUATION.md §5 | eval, value, load, wire (E8102, DECISIONS 283) |
| `lock` | `canon.lock` parse, print, append, rules `E6xxx` | LOCK.md | value, project |
| `rules` | record and package checks, `fail`/`warn`, test blocks and `expect` | EVALUATION.md (checks, tests), SPEC §10, §18 | eval, verify |
| `i18n` | key catalogue, translation files, fallback, `i18n stub`/`status` | I18N.md | check |
| `api/vm` (package `vm`) | view-model Go structs, generated from `spec/viewmodel.schema.json`; `ViewModel.Decode` targets them (API.md §5.4) | VIEWMODEL.md, viewmodel.schema.json | — |
| `views` | view resolution (groups, controls, labels, `when`/`show`, usage, search index) shared by `gen/view` and `Evaluate` | VIEWMODEL.md, MOCKUP-GAPS | check, eval, i18n, api/vm |
| `gen/cpp/runtime` | package `cppruntime`: the texts of `canon_runtime.h`, `canon_runtime_json.h` and `canon_runtime_bin.h` and their identifier set (DECISIONS 389, 626) | CODEGEN.md §2.3, §7.4, §7.5, §7.5a, §7.9 | — |
| `gen/c/runtime` | package `cruntime`: the texts of `canon_c.h`, `canon_c_bin.h` and `canon_c_bin.c` (`<name>.txt`, embedded), their stamps, the C23 and C++20 keyword sets, the headers' identifier sets, and the words and name parts of the C name plan (CODEGEN.md §3.3 CN-05, CN-11) (DECISIONS 722, 727, 739, 745, 773) | CODEGEN.md §8a.8, §8a.12 | gen/cpp/runtime |
| `ir` | target-neutral emit IR (§4.5 of this plan), fingerprint, emit validation (stage E), portable-subset check (`E9xxx`) | §4.5, FINGERPRINT.md, CODEGEN.md (what the IR must carry) | check, verify, value, types, project, wire (E8102, DECISIONS 283), gen/cpp/runtime (DECISIONS 389), gen/c/runtime (the C keyword and reserved-name sets and the C plan's words, DECISIONS 745, as it consumes gen/cpp/runtime's identifier set; DECISIONS 722) |
| `conform` | conformance vector selection and expected results | CONFORMANCE.md | ir, eval |
| `binwire` | the binary data encoding `canon-bin/1`: bit plan, encoder, checked reference decoder and verdict, canonical dump, golden listing, marker, limits | BINARY.md | ir, value, types, wire |
| `gen/json` | `emit json` files | WIRE.md (emit layout) | ir, wire |
| `gen/bin` | `emit bin` files, `<value>.cbin`, every byte `binwire`'s (package `bingen`; ADR-0028 §4) | WIRE.md §8.6, BINARY.md §5.7 | ir, binwire, types, wire |
| `gen/sh` | `emit bash` and `emit env` files, every name `ir.PlanShellNames`' (package `shgen`; ADR-0029 §4.3) | SHELL.md | ir, value, types, wire |
| `gen/go` | Go code, `rt` package, Go conformance tests | CODEGEN.md (Go), CONFORMANCE.md | ir, binwire, conform |
| `gen/cpp` | C++17 code, `canon_runtime.h`, legacy struct modes, C++ conformance | CODEGEN.md (C++), CONFORMANCE.md | ir, binwire, conform, gen/cpp/runtime |
| `gen/c/layout` | package `clayout`: the layout of a C `baked` value (CODEGEN.md §8a.2, CL-01-CL-22): segments, columns, the chooser, the bit writer, the pool, the lookup indexes, the layout record; a Go reference reader of its own layout for tests (DECISIONS 723) | CODEGEN.md §8a.2 | ir, value, types |
| `gen/c` | package `cgen`: C99 code, `Generate`, `DriverSource` (test drivers), the C text of CODEGEN.md §8a from `text/*.txt` templates (DECISIONS 721-733) | CODEGEN.md (C) | ir, binwire, gen/c/layout, gen/c/runtime, gen/cpp/runtime (the four texts C and C++ share, log 2026-12-21) |
| `gen/ts` | TypeScript code, TS conformance | CODEGEN.md (TS), CONFORMANCE.md | ir, binwire, conform |
| `gen/view` | view-model JSON | VIEWMODEL.md, viewmodel.schema.json | views, ir, api/vm |
| `writelock` | advisory per-package writer locks across processes: `flock` on Unix, `CreateFile` share modes on Windows, standard library only (DECISIONS 352) | API.md S9, N9; CLI §3.4, §3.6, §3.15 | — |
| `build` | phase and stage orchestration, build manifest, cache, atomic output writes, GENERATED markers (`E8001`), `--adopt`; implements `eval.Host` with `load` and `verify` (§4.8) | EVALUATION.md §1, SPEC §14, CLI §3.4, LOD-11, GEN-05 | all of the above |
| `edit` | paths, ops, editability, cascades, minimal writes, file placement, journal | API.md §6-§10 | format, jsonsrc, value, wire, lock, build (re-check) |
| `lint` | the advisory lints of `canon lint` and the edit requests that fix them | API.md §5.7, CLI.md §3.19 | build, edit, ir, load |
| `workspace` | snapshots, revisions, refresh, overlays, watching, incremental invalidation | API.md §3, §12 | build, edit |
| `api/` (package `canon`) | public API; thin adapter over `workspace` | API.md | workspace, lint |
| `convert` | `canon convert` | §8.3 | edit, build, format |
| `lsp` | language server | §8.4 | workspace, check, format |
| `cli` | command implementations, text/JSON output, exit codes | CLI.md, §8 | api, internal packages for fmt, convert, i18n, explain of functions |
| `cmd/canon` (top level) | `main`: reads the working directory, wires signals, calls `cli` (standard `flag`, DECISIONS 139) | CLI.md | cli |
| `testkit` | golden harness, fixture FS, shuffling FS, benchmark generator; `testkit/cc`, the C compile harness (gcc and clang, the compile rows, `CANON_REQUIRE_CC`, `Size`, `Relocs`, `NoAlloc`; it shares `cxx.Hold()`'s slots, DECISIONS 731), as `testkit/cxx` and `testkit/shell` rank with this row | §7 | api |

Dependency rule: an arrow may only point up this table (a package imports packages listed above
it, except `testkit`, which may import anything). `go list -deps` is checked in CI against the
allowed graph in `internal/testkit/deps_test.go`. The Consumes column binds as well: a package
imports only the packages its row lists or packages reachable through them
(`TestConsumesColumn`, whose allowlist of known deviations only shrinks). `testkit` is exempt from
the Consumes column (its "may import anything" is the specific rule; the rank rule still binds),
and `cli`'s prose cell means every package listed above it. Where a package must call one listed
below it, it declares the interface it needs and receives an implementation at construction, from
`build` or `workspace`. There are exactly three such seams: `check.Folder` (constant folding during
checking, §4.7), `eval.Host` (loading and verification during evaluation, §4.8) and
`build.Settler` (rolling back an unfinished edit before a build writes, ADR-0021, installed by
`workspace`).

---

## 4. Interfaces frozen first

These eight contracts are written in M0 as compiling Go, reviewed by every consumer owner, and then
frozen. A change after M0 needs a pull request from the owner, approved by the owner of every
consuming package (the "Consumes" column of §3). The sketches below fix the shape; the owner
completes them in the listed file.

### 4.1 Syntax tree — `internal/source/source.go`, `internal/syntax/ast.go`

The parser is **lossless**: the token stream plus the trivia between tokens reproduces the file
byte for byte (after `\r\n` normalization); trivia is not stored, it is read back on demand from
the bytes between adjacent tokens (DECISIONS 371). The formatter and the edit engine work from it
(FMT-01, API-03).

```go
package source

type FileID uint32
type Pos int32                      // byte offset in the file's (normalized) content

type File struct {
    ID      FileID
    Path    string                  // display path: "@resource/…" or project-relative, '/'-separated
    Abs     string                  // absolute path, '/'-separated
    Content []byte
    lines   []Pos                   // start of each line
}
func (f *File) Position(p Pos) (line, col int)   // 1-based; col in UTF-8 bytes (API.md §1.3)

type Span struct { File FileID; Start, End Pos }  // End exclusive
type FileSet struct { /* append-only, safe for concurrent reads */ }
func (s *FileSet) File(id FileID) *File
```

```go
package syntax

type TokenKind uint16   // one per token of GRAMMAR.md: Ident, Int, Float, Duration, String parts, Regex, punctuation, keywords…
type Token struct {
    Kind       TokenKind
    Start, End source.Pos
}
// Trivia is the bytes between adjacent tokens, read back on demand (never stored): Trailing runs
// from a token's end to the first line break, Leading from there to the next token.
func (f *File) AppendLeading(dst []Trivia, t Tok) []Trivia   // whitespace, newlines and comments before the token
func (f *File) AppendTrailing(dst []Trivia, t Tok) []Trivia  // comments and spaces after it on the same line
type TriviaKind uint8   // Space, Newline, LineComment, BlockComment, DocComment, BOM
type Trivia struct { Kind TriviaKind; Start, End source.Pos }

type Tok int32          // index into File.Tokens

// Every node records its first and last token, so its exact text and its trivia are known.
type Node interface { First() Tok; Last() Tok; node() }

type File struct {
    Src     *source.File
    Tokens  []Token
    Kind    FileKind           // Source | Layer | Translation | Project
    Doc     *DocComment        // package doc (GRM-08)
    Package *QualifiedName     // nil for project.canon
    Imports []*Import
    Decls   []Decl             // source files
    Layer   *Ident; Amends []*AmendBlock           // layer files
    Lang    *Ident; Entries []*TranslationEntry    // translation files
    Project *ProjectDecl                           // project.canon (GRM-07)
}
```

Node set (GRAMMAR.md is authoritative for fields; the owner adds nothing outside this list without
a contract change):

| Group | Nodes |
|---|---|
| declarations | `ConstDecl` `TypeDecl` `EnumDecl` `EnumMember` `RecordDecl` `FieldDecl` `VariantDecl` `VariantCase` `FnDecl` (with `Export`, `Self`) `Param` `LetDecl` `EntryDecl` `CheckDecl` `ViewDecl` `WidgetDecl` `TestDecl` `EmitDecl` `ProjectDecl` `Import` `AmendBlock` `Amendment` `TranslationEntry` |
| shared | `Ident` `QualifiedName` `DocComment` `Annotation` `AnnotationArg` `Modifiers` (`local`, `retired`) |
| view items | `ViewTitle` `ViewSubtitle` `ViewSingular` `ViewMenu` `ViewColumns` `ViewSearch` `ViewFilters` `ViewPreview` `ViewShow` `ViewGroup` `ViewField` |
| types | `NamedType` (with args: refinement or parameters, decided by `check`, GRM-05) `ListType` `MapType` `DepMapType` `TableType` `RefType` `OptionalType` `KeyedType` `WhereType` `UnionType` `LiteralType` `MatchType` `AssetType` `AnyType` `FnType` |
| expressions | `IdentExpr` `IntLit` `FloatLit` `StringLit` (parts: text, `Interp{Expr, Spec}`) `RawStringLit` `DurationLit` `RegexLit` `BoolLit` `NoneLit` `SelfExpr` `ItExpr` `ParenExpr` `UnaryExpr` `BinaryExpr` `IsExpr` `RangeExpr` `SelectorExpr` (with `Optional` for `?.`) `IndexExpr` `CallExpr` `Arg` `ForceExpr` (postfix `!`, DECISIONS 17) `LambdaExpr` `ShorthandLambda` `ListLit` `ListComp` `BraceLit` (items: `FieldItem` `MapItem` `EntryItem` `SpreadItem`; classified by `check`, GRM-10) `MapComp` `CompClause` `TypedLit` `IfExpr` `MatchExpr` `MatchArm` `Pattern` `LoadExpr` |
| statements | `Block` `LetStmt` `VarStmt` `AssignStmt` `IfStmt` `ForStmt` `WhileStmt` `BreakStmt` `ContinueStmt` `ReturnStmt` `ExpectStmt` (with `Package`: `PackageSubject`, `Substitution`) `MatchStmt` `ExprStmt` |

`Decl`, `Expr`, `Type`, `Stmt` and `ViewItem` are interfaces over these nodes. The parser also
returns its findings (`E11xx`) and recovers at declaration and item boundaries so the language
server gets a tree for broken files.

The annotation catalogue (GRAMMAR.md §8.3) gains the word `c`, for `@c(name:)` (CODEGEN.md §3.5 CN-10; DECISIONS 722;
§4 review rule).

### 4.2 Types — `internal/types/types.go`

```go
package types

type Kind uint8   // one per kind of TYPES.md §2, which is authoritative
const (
    Bool Kind = iota; Int; Float; String; Duration
    Enum; Record; Variant; Case
    VariantKind                     // TYPES.md `Kind`: the type of `v.kind`
    Optional; List; Map; DepMap; Table; Ref
    LitUnion; Never; Range; Func; Pair
    TypeApp                         // a dependent type `Param(eventType)`, or a record applied to arguments
    DepUnion                        // the static view of a dependent value, printed `Param(*)`
    Define                          // the element record of `load.defines` tables
    Any; None; Error
)

type Type interface {
    Kind() Kind
    String() string      // canonical type text, qualified names (API.md TypeInfo.Expr)
    Underlying() Type    // aliases expanded; refinements kept
    Base() Type          // refinements, `where` and aliases removed (TYP-04, VIEW-07)
}

type Basic struct { K Kind; Bits int; Signed bool }   // Int8..UInt64 are Int + bits (TYP-03); Float32 is Float + 32
type Refined struct {                                   // not a kind: Kind() is Of's (TYPES.md §2, refinements)
    Of Type; Ranges []Bound; Pattern *regexp.Regexp; Where *Predicate
    Asset *AssetSpec                                    // asset(root, ext: […]): a String refinement (TYPES.md §13.4)
    Past bool                                           // `past X` (TYPES.md §8.4; DECISIONS 304, §4 review rule)
}                                                       // checked at storage points (EVALUATION.md §4.3)
type Alias struct { Pkg, Name string; Params []*Param; Def Type; Decl *syntax.TypeDecl }

type EnumType struct { Pkg, Name string; Ordered bool; Codes *Basic; Members []*Member; Decl *syntax.EnumDecl }
type Member struct { Name, Wire string; Index int; Code int64; HasCode, Retired bool; Doc string }

type RecordType struct { Pkg, Name string; Params []*Param; Fields []*Field; Methods []*Method; Checks []*syntax.CheckDecl; JSONCase string; Decl *syntax.RecordDecl }
type Field struct {
    Name, Wire string; WirePath []string; Index int
    Type Type; Default syntax.Expr; HasDefault bool; DependsOn []int  // earlier fields its type uses (TYPES.md §11)
    Input *Input; Deprecated string; Stable bool; Unit string; Inline bool; NoneWire []byte
    Doc string; Annotations []*syntax.Annotation
}
type VariantType struct { Pkg, Name, Tag string; Cases []*CaseType; Decl *syntax.VariantDecl }
type CaseType struct { Variant *VariantType; Name, Wire string; Index int; Fields []*Field; Retired bool }

type ListType struct { Elem Type; KeyedBy *Field }   // TYPES.md §2: a keyed list is a List with KeyedBy != nil
type MapType struct { Key, Value Type }
type DepMapType struct { Coll *Collection; Param string; Value *TypeFunc }
type TableType struct { Elem Type; Stable bool }
type RefType struct { Target *Collection }
type OptionalType struct { Elem Type }
type LitUnionType struct { Of Type; Literals []string }       // TYP-09; `Base` would clash with the method (DECISIONS 77)
type AssetSpec struct { Root string; Exts []string }
type FuncType struct { Params []Type; Result Type }             // GRM-15
type PairType struct { A, B Type }                              // TYPES.md §12.5
type VariantKindType struct { Variant *VariantType }            // an enum whose members are the cases (TYPES.md §8.3)
type TypeAppType struct { Fn *TypeFunc; Rec *RecordType; Args []syntax.Expr } // erased statically (TYP-18)
type DepUnionType struct { Fn *TypeFunc }
type TypeFunc struct { Pkg, Name string; Params []*Param; Match *syntax.MatchType }

var (                                                           // singletons
    DefineType *RecordType                                      // `record Define { value: Int }`, kind Define
    AnyType, NoneType, ErrorType, NeverType, RangeType Type
)

// A collection a ref can target (RES-03).
type Collection struct {
    Kind      CollKind   // Let | EnclosingField | Defines
    Pkg, Name string     // the let
    FieldPath []string   // EnclosingField: path from the enclosing record; Let: the let path's fields
                         // below the let (TYPES.md §10.2), empty for the let itself
    Elem      Type
}

func Identical(a, b Type) bool
func Assignable(from, to Type) bool     // TYPES.md judgments
func Join(a, b Type) (Type, bool)       // TYP-05
func CodeField(t *TableType) *Field     // the @stable integer field of a stable table's record, its code (LOCK.md §1); nil when the table is not coded (619, §4 review rule)
```

### 4.3 Values and provenance — `internal/value/value.go`

```go
package value

type Value interface {
    Type() types.Type
    Prov() *Prov
    CanonText() string   // canonical text form (STD-06); satisfies diag.ValueArg (ERRORS.md §1.3)
}

type (
    Bool   struct { V bool; P *Prov }
    Int    struct { V int64; P *Prov; T types.Type }        // every integer type (TYP-03)
    Float  struct { V float64; P *Prov; T types.Type }
    Str    struct { V string; P *Prov; T types.Type }       // String, asset, literal-union literal
    Dur    struct { Ms int64; P *Prov }
    Member struct { Enum *types.EnumType; Index int; P *Prov }
    None   struct { T types.Type; P *Prov }
    Record struct {                                          // records and variant cases
        T      types.Type        // *RecordType, *CaseType or *TypeAppType
        Fields []Value           // declaration order; absent optional fields hold None
        Set    []bool            // field present in the source (VM-06 usage, API-06)
        Ident  *Identity         // non-nil for table entries and keyed-list elements (TYP-02)
        P      *Prov
    }
    List   struct { T types.Type; Elems []Value; P *Prov }   // plain and keyed lists
    Map    struct { T types.Type; Keys, Vals []Value; P *Prov }  // insertion order
    Table  struct { T *types.TableType; Entries []*Record; P *Prov }
    Ref    struct { T *types.RefType; Key Key; P *Prov }
    Range  struct { Start, End int64; HasEnd bool; P *Prov } // TYP-12
)

type Key struct { S string; I int64; IsInt bool }
type Identity struct { Coll *types.Collection; Key Key; Retired bool }

type ProvKind uint8   // Literal, JSON, CSV, Defines, Text, Default, Spread, Computed, Layer (API.md Origin)
type Prov struct {    // never written once a value holds it; values may share one (DECISIONS 373)
    Kind ProvKind
    Position bool     // an entry position's mark (EVALUATION.md §13.1); in the padding
    Span source.Span  // literal node, JSON value's first byte..end, default expr, building expr, amendment
    Via  *Prov        // Default: the literal/object that omitted the field; Spread: original
    Ext  *ProvExt     // the rarely set fields; nil when none is set
}
type ProvExt struct {
    Pointer    string        // RFC 6901 for loaded JSON
    Layer      string
    Stack      []diag.Frame  // Computed: ≤ 16 frames (EVL-07)
    MoreFrames int           // frames cut from Stack
}
func NewProvExt(x ProvExt) *ProvExt  // nil when x sets nothing
func (p *Prov) Pointer() string; Layer() string; Stack() []diag.Frame; MoreFrames() int  // zero without Ext; nil-safe

// Values born at one site with one origin may share a *Prov or *ProvExt: a frame's values share
// its stack's ProvExt, and the values a default or a top-level lambda builds at one site without
// via or stack share one Prov. A rewrite (spread, layer, default) builds a new Prov and never
// writes a shared one.

func Equal(a, b Value) bool             // TYPES.md §7.5 equality (TYP-08)
func Text(v Value) string               // v.CanonText()
```

Values are immutable once they leave the call that built them (freezing, EVL-04). The
evaluator's copy-on-write buffers are internal to `eval`.

For the edit engine, `Prov.Span` of a `Literal` or `JSON` value is exactly the span of the CST
node that states it; `edit` maps the span back to the node.

### 4.4 Findings and the code registry — `internal/diag/diag.go`, `internal/diag/codes.go`

[ERRORS.md](ERRORS.md) is the single source of every diagnostic (DECISIONS 27): code, severity,
owning package, owning document, meaning, and each message's template with its typed arguments.
`internal/diag/codes.go` is **generated** from it by `go run ./internal/diag/cmd/diaggen` and is
never edited by hand. ERRORS.md §2 is the contract of the generator (what it reads, what it
refuses, what it writes) and of the call convention; this section only places it in the module.

```go
package diag

type Severity uint8   // Error, Warning, Runtime
type Code string      // "E3501"

// Generated (ERRORS.md §2.2): the registry, one type and variable per code, the Kind enum.
type Def struct { Code Code; Severity Severity; Package string; Variants []Variant }
var Registry = []Def{ /* sorted by Code */ }
var E3501 codeE3501   // func (codeE3501) At(span source.Span, key ValueArg, coll string) *Builder

// Hand-written.
type Builder struct { /* a finding under construction: Path, Pointer, Related, Check, Layer, Stack, Report, Message */ }
func (b *Builder) Detached() *Builder   // a copy holding every argument as the text it renders, so a memoized
                                        // finding keeps no value or type alive (addition, DECISIONS 250)
func (f Finding) Restated(files Files, args ...any) Finding // f with its own template re-rendered from args (DECISIONS 281)
type Finding struct {
    Code     Code
    Severity Severity
    Span     source.Span
    Pointer  string
    Package  string
    Path     string        // canonical value path (API.md F1)
    Message  string        // rendered from the template (ERRORS.md §1.2)
    Check    string
    Layer    string
    Related  []Related
    Stack    []Frame       // innermost first, ≤ 16
    MoreFrames int         // frames cut from Stack (API.md F13, DECISIONS 82)
    Reads    []string      // VIEWMODEL.md J15
}
type Related struct { Span source.Span; Note string }   // notes: ERRORS.md §1.5
type Frame struct { Fn string; Span source.Span }       // also used by value.Prov

// Resolves spans for sorting and rendering; *source.FileSet implements it (DECISIONS 81).
type Files interface {
    Path(id source.FileID) string                            // "" is no location
    Position(id source.FileID, p source.Pos) (line, col int)
    Content(id source.FileID) []byte
}
type Bag struct { /* collects findings concurrently; Findings() is sorted (API.md F2), deduplicated and truncated (F7) (DECISIONS 83), whatever the order of the reports (DECISIONS 105) */ }
func NewBag(files Files, pkg string) *Bag
func Render(w io.Writer, files Files, findings []Finding, opt RenderOptions) error   // text (DIAG-03) or JSON (API.md F5); the error wraps ErrWrite

// A finding with every span resolved (API.md §1.3): what Write renders, and what the API
// converts to and from canon.Finding (DECISIONS 106).
type Located struct {
    Code Code; Severity Severity; Loc source.Location
    Pointer, Package, Path, Message, Check, Layer string
    Related []RelatedLoc; Stack []FrameLoc; MoreFrames int; Reads []string
}
func Locate(files Files, findings []Finding) []Located
func Write(w io.Writer, findings []Located, opt RenderOptions) error   // Render over resolved findings
func (l *Located) AppendJSON(buf []byte) []byte                       // one F5 object, for canon.Finding.MarshalJSON
```

- **One way to report.** A package reports a finding only as
  `diag.E3501.At(span, key, coll).Related(…).Report(bag)` (ERRORS.md §2.3). No other file writes
  a code as a literal or holds message text (audit rule `diag-message-inline`, addendum), and
  no code builds a `Finding` by hand. The `Package` column of ERRORS.md names the package that
  owns each code; a code's number range does not.
- **Adding or changing a code.** Edit the owning document (when it fires) and ERRORS.md (its
  row and messages) in one change, regenerate `codes.go`, add the test that produces it. QA
  (the owner of `diag`) reviews every change to ERRORS.md.
- **Gate.** `make check` regenerates `codes.go` into a temporary file and fails if it differs
  from the committed one (target `diag-check`, §12.2); the generator also checks the runtime
  helper texts against ERRORS.md §1.6.
- The audit rule `diag-code-untested` fails when a code the compiler reports has no test case
  that expects it (§7.2, DECISIONS 55).
- **Order.** `Findings()` and `Write` sort in a total order: the F2 key, then every other field
  (severity, end position, package, path, pointer, check, layer, related, stack, cut frames,
  reads). Of duplicates (EVALUATION.md §14), the least in that order is kept, so the result
  never depends on which goroutine reported first (NFR-05, DECISIONS 105).

The public `canon.Finding` (API.md §4.1) is converted from `diag.Finding` at the API boundary
through `Locate`, and back to a `Located` when the API writes findings (`canon.WriteFindings`,
`Finding.MarshalJSON`), so every text and JSON form of a finding has one writer, in `diag`.

### 4.5 Emit IR — `internal/ir/ir.go`

```go
package ir

type Package struct {
    Name     string          // "pipeline"
    Dir      string          // display path of the package directory
    Doc      string
    Imports  []*PackageRef   // packages whose types or values are referenced, with their emits per target; one an emit of this package reaches only through other packages' types carries its emits for every target an emit of this package reaches it with (DECISIONS 279, 323)
    Types    []Type          // every public type, in declaration order (files in path order)
    Consts   []*Const
    Values   []*Value        // public values selected by the emit's `values`
    Fns      []*ExportFn     // package-level export fns, @text fns excluded
    TextFns  []*ExportFn     // @text fns, written only by emit text (additive, DECISIONS 300)
    Emits    []*Emit
}

type Type interface{ QName() string }   // *Record, *Enum, *Variant, *Dependent; QName() is Pkg + "." + Name (DECISIONS 80)
type Record struct {
    Pkg, Name, Doc string
    Fields  []*Field
    Methods []*ExportFn
    Cpp     CppOptions       // struct, header, access, field/type/name per field (CODEGEN.md §7.8, CPP-01)
    Go, TS  NameOptions
    Fingerprint string       // "pkg.Type@xxxxxxxx" when the record is a root of an emitted value
}
type Field struct {
    Name, Wire string; WirePath []string; Doc string
    Type TypeRef; Optional bool; NoneWire []byte; Unit string; Inline bool
    Pairs *Pairs             // @json(pairs:): slot key templates and slot count (WIRE.md §5.14)
    Default value.Value      // nil when required
    Deprecated string; Stable bool; Input *Input
    Cpp CppFieldOptions; Go, TS NameOptions
    BigInt bool              // @ts(bigint)
    Branches *BranchTable    // a dependent field decided through a ref: sorted keys → a discriminant value selecting the branch (DECISIONS 350, §4 review rule)
}
type TypeRef struct {
    Kind    types.Kind
    Named   string           // qualified name for Enum/Record/Variant/Dependent
    Elem, Key *TypeRef
    Bits    int; Signed bool
    KeyedBy string
    Ref     *RefTarget       // collection, same-value or by-key (CG-03), define value
    Range *types.Bound // this level's range or length refinement; nil on a ref's key (DECISIONS 399, 400; §4 review rule)
}
// TypeRef gains Coded *IDSet: set on a public coded table's own type and on every ref into one, one shared pointer per table; nil for a local coded table (619, §4 review rule).
// TypeRef gains Args []*Source (a dependent or applied record's arguments): Source{From types.ArgSource; Param int; WirePath []string; KeyDepth int}; KeyDepth, for From == ArgKey, counts the dependent maps out from the innermost one holding the argument to the one whose key it reads (0 that innermost), 0 otherwise, never a binder name (FINGERPRINT.md §4.4; DECISIONS 446, 682; §4 review rule).
// TypeRef gains NoneArgs []*Source: on a no-match type function's expansion, the application's arguments that can read none, which make the value Never (TYPES.md §11.6; DECISIONS 307, 685; §4 review rule).
type IDSet struct { Table string; Bits int; Signed bool; Keys []string; Codes []int64; Retired []bool; Index CodeIndex } // Keys, Codes, Retired in entry order; Table the qualified let
type CodeIndexKind uint8 // CodeOffset | CodeDirect | CodeSearch (620)
type CodeIndex struct { Kind CodeIndexKind; First int64; Span uint64 }
func CodeIndexOf(codes []int64) CodeIndex // codes in the member tables' order (CODEGEN.md §5.2)
type Pairs struct { Keys [2]string; Slots int }
type Enum struct { Pkg, Name, Doc string; Members []EnumMember; Codes int; CppDefines string; HasCppDefines bool; Order int; JSONCodes bool } // HasCppDefines: @cpp(defines:) present, "" included; Order: position among the package's declarations (DECISIONS 389, 390; §4 review rule)
// PackageRef gains Package *Package: the imported package's IR, the one stage E built, shared by every importer and copy (CopyOf narrows Emits alone); whole when the importer has a C emit: a package the run builds as usual, one it does not build assembled with its tables forced, not validated or precomputed; else its name, directory, doc and emits only. Record, Variant, Dependent and Value gain Order int, the position among the package's declarations by file path then offset, as Enum.Order and Const.Order (CODEGEN.md §2.7, §2.8; DECISIONS 752 (1), (2), (5); §4 review rule).
// Const gains CppDefines string, HasCppDefines bool, Order int; PackageRef gains CppDefines []string (the define names an import's defines file writes, coded tables' included); RefTarget gains Go NameOptions beside Cpp (DECISIONS 387, 390, 391; §4 review rule); RefTarget gains FieldPkg string, for a ref through a `let` path to a table or keyed-list field the package of the record declaring that field, whose `<id type>` the key has (CODEGEN.md §4.2, §5.8; LOAD-LETPATHKEY, §4 review rule)
type EnumMember struct { Name, Wire, Doc string; Index int; Code int64; Retired bool }
type Variant struct { Pkg, Name, Doc, Tag string; Cases []*Case }
type Case struct { Name, Wire, Doc string; Fields []*Field; Retired bool }
type Dependent struct { Pkg, Name string; BranchEnum string; BranchNames []string; Branches []Branch } // "<Alias>Branch" (CODEGEN.md §5.6)

type Value struct {
    Name, Doc string
    Type   TypeRef
    V      value.Value       // fully evaluated and verified
    Reload bool
    IDs    []string          // table ids in entry order, for id enums (EMT-04)
}
// Value gains Schema string: the $schema of the value's JSON and binary data files, which every data reader compares (605, 616). Package gains FnsValue string: the value whose data files carry $fns, the first of emit json's values, else of emit bin's (WIRE.md §8.6). Target gains TargetBin (§4 review rule)
// Target gains TargetBash, TargetEnv after TargetBin; Emit gains Prefix string, the typed prefix option of both (ADR-0029 §1; §4 review rule).
// ir gains `func PlanShellNames(p *Package, e *Emit) *ShellPlan`: the plan of p's bash or env emit e (SHELL.md SH-04, SH-07-SH-18), the selection and every name its file writes, in file order, with every problem of its names; stage E reports E8005 shell and E8011 shellName, derived and shellReserved from it, and gen/sh writes every line from it, never deriving a name. `type ShellPlan struct{ Decls []ShellDecl }` (every public const, then every public let, each by declaration order, or values' order) with `Problems() []GoNameProblem` (file order); `type ShellDecl struct{ Const *Const; Value *Value; Vars []ShellVar }`; `type ShellVar struct{ Name, Origin string; Outer, Inner []int; Kind ShellVarKind; Key ShellKeyForm }` (Outer: field positions from the declaration's value to the collection, or to the leaf of a ShellScalar; Inner: from a collection's element record to the leaf); `ShellVarKind` ShellScalar, ShellIndexed, ShellAssoc, ShellKeys, ShellLen, ShellRetired (SH-09, SH-11); `ShellKeyForm` ShellKeyNone, ShellKeyEntry, ShellKeyField, ShellKeyMap (SH-11). GoProblemKind gains ShellCollision, ShellNameStart, ShellNameChar, ShellReservedName (§4 review rule; ADR-0029 §4.2). ir gains `func ShellStringRefused(env bool, name, s string, key bool) bool` (a string stage E refuses in a bash or env file, SHELL.md SH-25: under env, rule B on the line name=s; under bash, U+0000 or an empty key; gen/sh's defect check; §4 review rule). wire gains `func RefLeaf(r *value.Ref) (value.Value, error)` (a ref's key as its key chain's leaf holds it, WIRE.md §5.9: a member of the leaf enum, an integer or a string; its wire form, a code under @json(codes) in JSON, is the caller's; SHELL.md SH-09 writes the member's wire, never its code; §4 review rule). ir gains `const TSIdentPattern` (a TypeScript identifier as generated code spells it; gen/ts compiles the same text; v0.5.1 CLEANUP-051; §4 review rule). Field gains Wire string: the field's wire name (WIRE.md §5.5.2), its @json("…"), else its Canon name under the nearest @json(case:), else its Canon name; a @json(path:) or @json(pairs:) field's is its Canon name under that case, though its keys do not use it (SHELL.md SH-14; log-2026-12-19; §4 review rule).
// Target gains TargetC after TargetEnv; Emit gains CPrefix string (the `prefix` of `emit c`, by default the package path with `.` → `_`, CODEGEN.md §3.3 CN-01) and CHeader CHeader (CHeaderInline, CHeaderStable; CODEGEN.md §8a.3 CS-05); Namespace is not reused, its E8002 and E8009 rules being C++'s. The records, fields, enums, members, cases, lets, consts, types and fns that take @go(name:) gain C NameOptions beside Go, TS (@c(name:), CODEGEN.md §3.5 CN-10). ir computes the C name plan in stage E, as it computes C++'s, and exports it: a CNamePlan holding every name of CODEGEN.md §3.3's C column and §8a for gen/c to write; the words of CN-05 and the plan's name parts are exported constants of gen/c/runtime (cruntime.CLen, cruntime.CAt, cruntime.CReadAt, …), which ir and gen/c both consume, so gen/c declares no name of its own (CN-11; DECISIONS 678, 721, 722, 745). C's `data` mode adds to it and renames nothing: CNamePlan's TakesScratch (whether a value's opens take a scratch, CBR-08), Snapshot, SnapshotBytes, SnapshotGetter, SnapshotMember, SnapshotLen, SnapshotValues, ReadCellFn and DefinesName, and gen/c/runtime's words COpen, CScratchSize, CSnapshot, CSnapshotBytes, CMemberLen, CDefines and the opens' parameters (CParamBytes, CParamLen, CParamScratch, CParamScratchBytes, CParamNeed, CParamErr, CParamSnapshot, CParamFiles) (ADR-0031 IR-CBIN; DECISIONS 770, 771, 772, 779). The value-level plan adds the methods Container, Acquire, Stamped, ArrayStem, Pool, FnName, RootPosition, FieldPosition, ElemPosition, CasePosition, CellPosition, SegmentPosition, StoredPosition, Row, Accessor, Getter, CaseAs, AtBranch, Stored, ViewMember, ViewValueMember, ViewResultMember, ViewCaseMember, ViewBranchMember, ResultPosition, ResultContainer, ResultAcquire, ViewResultGetter, ViewBranchValueMember (SegmentPosition takes the root word, its type and the class, so a fn's result root and a value's share it); ExportFn gains C NameOptions; the class graph is exported (ClassDeps, CasesWithFields, ClassCycles, NewClassCycles with Recursive and SameCycle), with FnResult, BranchAs and CParamName (DECISIONS 746, 747). Each: §4 review rule.
// Package gains Entry func(*value.Ref) *value.Record: the entry record a ref names, nil for a ref outside its index, which holds the lets and let-path tables a dependent type's discriminant path crosses (DECISIONS 606, 686; nil in a hand-built Package; §4 review rule).
// ir gains `func ZeroSize(t *TypeRef) bool` (a type whose values the binary encoding writes in no byte, which a list may not hold: BINARY.md §4.7, §4.13; §4 review rule), `func DataMethods(p *Package) (wire.Methods, func() error)` (the `$` keys of p's data files, WIRE.md §5.11; the func gives the first failure), `func PackageFns(fns []*ExportFn) ([]wire.Fn, error)` (the `$fns` of a data file: every package fn but the translated, in order) and `type StoredError struct{ Fn string }` (the error DataMethods and PackageFns give for a stored fn without its result, lookup table or receiver instance; §4 review rule).
type ExportFn struct {
    Name string; Receiver *Record; Params []Param; Result TypeRef
    Kind    FnKind           // Precomputed | Lookup | Translated (SPEC §9.4)
    Results []value.Value    // Precomputed: one per receiver value, in value order
    Table   *LookupTable     // Lookup: dense, in CODEGEN.md §5.10 domain order (CG-08)
    Domains [][]value.Value  // Lookup: each parameter's domain in §5.10 order (an integer's values ascending; 530), receivers or not; an integer's nil when its own count passes 8,192 or the product passes the cap, which leaves the table no cell (593) (DECISIONS 323, §4 review rule)
    Body    PExpr            // Translated: portable-subset expression tree, typed
    Vectors []Vector         // Translated, and a lookup with an integer parameter whose result has a §7.2 form (594): from internal/conform
    BigInt  bool             // @ts(bigint) on the fn: TypeScript holds its own integer and Duration positions as bigints, whatever its Kind; its own stored results get no E8101, a record it holds keeps its fields' flags (DECISIONS 540, 581; §4 review rule)
}
type PExpr interface{ pexpr() }   // Lit, ParamRef, ReadRef, LocalRef, Unary, Binary, Call, CallFn, If, Let, Template, Coalesce, IsCase, Match, NoneLit, Wrap, Unwrap, IsNone, RecordLit, Index, Len, KeyRead, Convert, Block; statements LetStmt, VarStmt, AssignStmt, IfStmt, MatchStmt, ForRange, ForList, BreakStmt, ContinueStmt, ReturnStmt (520, 521, 522, 523, 524, 531, 534; §4 review rule)
// Float widths (DECISIONS 534, 587; §4 review rule): TypeRef.Bits is 32 or 64 on every float node (Lit, ParamRef, ReadRef, LocalRef, Unary,
//   Binary, Call, CallFn, If, Match, Coalesce, Convert) and on Param.Type, Read.Type, ExportFn.Result, VarStmt.T, AssignStmt.T, LetStmt.Check.
// Convert{T, X}: X at the other float width T, the only node that changes a width: to 32 rounds to nearest-even (E3202 on overflow, the value
//   a binary32 one), to 64 is exact; never optional (under a Coalesce, below). A Binary's X, Y and T share one width (32: one binary32
//   operation); a comparison's X and Y share one; unary minus keeps its operand's; abs, min, max, clamp: T and every argument at one width.
//   Stores never change width: a let, var or assignment value, a returned value and a CallFn argument are already at their destination's
//   (a compound assignment rounds once, in the IR); a Float32 store or result exit checks the range only.
// Builtin gains BuiltinFloat32: `Float32(x)` of an Int, or of a binary64 Float (E4104 past binary32); `Float32(x)` of a Float32, or of
//   float-literal arithmetic, is the operand, and `Float(x)` of a Float32 a widening Convert. floor, ceil, round and Int take a widened
//   argument; sqrt has T and its argument at one width; pow widens a Float32 x. A Lit at 32 holds the binary32 value, -0.0 kept; a Float32 bound (Param.Range, a BoundConst) holds
//   binary32 values written with binary64 digits, RangeText prints binary32 digits (CODEGEN.md §5.15).
// Builtin gains BuiltinSqrt, BuiltinPow, BuiltinBitAnd, BuiltinBitOr, BuiltinBitXor, BuiltinBitNot, BuiltinShiftLeft, BuiltinShiftRight
//   (DECISIONS 532, 537; §4 review rule): pow's Args are a Float and an Int, T Float (a Float exponent is E9001 realExponent, never a Call);
//   the bit functions take Int arguments to an Int T; bitAnd, bitOr and bitXor two or more, which Go and C++ nest left to right and TypeScript writes as one variadic call (596).
// Templates (DECISIONS 539 (D-FPTEXT); §4 review rule): TemplatePart{Text string; X PExpr; Spec *FormatSpec}: X is a String, an integer,
//   an enum, a Float of either width (X's TypeRef.Bits, its static type) or a Duration, or nil; Spec is X's `:spec`, nil without one.
//   FormatSpec{Plus, Comma, Zero, Hex, Upper bool; Width, Decimals int} as written (STDLIB.md §9.5): Upper implies Hex, Width 0 without
//   a width, Decimals NoDecimals (-1) without `.N`. E9005 is retired: every target writes the text STDLIB.md §9 gives.
// Translated bodies (DECISIONS 520, 524-527, 534, 590; §4 review rule):
// NoneLit{T}: `none` at the optional type T its place gives; never untyped.
// Wrap{T, X}: the present optional T holding X, of T's element type; X may be a Convert (a width conversion, rounding with E3202 there).
// Unwrap{T, X}: the value of the optional X where present (narrowed, under an IsNone's else, a case field under `is`/a match arm); T is X's element type.
// IsNone{T Bool, X}: X is none; `x != none` is Unary(OpNot, IsNone(x)); an optional record path compared with none is a Read with Presence instead.
//   `x == none` on a value never none folds to a Lit when x evaluates nothing (a ParamRef, LocalRef or ReadRef, or an Unwrap of one; it reads
//   nothing), else is E9001.
// RecordLit{T, Fields []RecordField{Index, X}, Copy}: fields in written order, each checked when written; Copy: every field in declaration order, leaves are reads, nothing checked.
// Index{T, X, I}: xs[i] on a list parameter or read, a negative i counting from the end (E4002); Len{T Int, X}: xs.len().
// Let{T, Name, Value, Body}: Value evaluated once, first; may stand wherever an expression does. The translator binds so an operand that is no
//   ParamRef/LocalRef/ReadRef and that the lowering tests then reads (an optional changing float width, an optional-Bool match scrutinee),
//   or a Bool or Bool? match scrutinee whose one arm covers every value, bound for its faults and read by nothing: every consumer marks
//   such a name read (UnreadLets; DECISIONS 653);
//   Name is opt<N>, no other name of the fn. The statement form is a LetStmt the enclosing Block holds just before the statement.
// Coalesce{T, X, Y}: Y evaluated only when X is none, Y of T's type (the place's wrap is outside); X's type is optional (a ReadRef's
//   T included), its present value of T's type up to refinements, except an Optional read changing float width: Convert{T elem at
//   the result's width, X: ReadRef of the read's own Type}.
//   X is never a NoneLit or a value never none (those fold to Y, to X; the dropped part reads nothing).
//   Y may be a `NoneLit` typed to the result (`x ?? none`, an optional `Coalesce`).
// Any other optional x changing float width: If(IsNone(x), y, Convert(Unwrap(x))) for `x ?? y` (the Convert wrapped when T is optional),
//   and If(IsNone(x), NoneLit, Wrap(Convert(Unwrap(x)))) where returned, bound or passed; x a leaf or a Let's LocalRef. A Convert is never optional.
// ReadRef.T: the read's Type, made optional for an Optional read, wherever it stands (but under a Coalesce's Convert, above).
// Match on an optional enum: Match.X optional and evaluated once; presence tested first; an arm's Members hold -1 (check.NoneIndex) for `none`.
// Match on an optional Bool: If(IsNone(x), noneArm, If(Unwrap(x), trueArm, falseArm)) (IfStmt likewise), x a leaf or bound; an arm covering several values is shared.
// Key reads (DECISIONS 531, 595; §4 review rule):
// KeyRead{T, Value *Value, Form KeyForm, Key PExpr, Path []*Field}: Value is a public top-level let of the package typed a table,
//   a keyed list or a map with String, integer or enum keys, read at Key, a String, integer or enum value at its own type, never
//   converted to the key type (an integer is never narrowed: a key outside the key type matches no element, so E4002 for KeyIndex,
//   none for KeyGet, false for KeyHas, as the evaluator gives), never a ref, an optional or none; then each field of Path from the
//   element, in order. Outside a @ts(bigint) fn no field of Path, nor a keyed list's key field, is @ts(bigint) (E9006 bigintRead, 595).
//   KeyIndex `c[k]`: Path's fields are neither optional, refs nor collections; T is the scalar it ends on; E4002 when no element has Key.
//   KeyGet `c.get(k)` / `c.find(k)` then `?.f` / `.f` steps: T optional, none when no element has Key or an optional field of Path is
//     none; it stands only as the X of the Coalesce its `??` closes, or, when that `??` changes the present value's float width, as the
//     Value of the Let binding that X (If(IsNone(x), y, Convert(Unwrap(x))), G-l).
//   KeyHas `c.hasKey(k)` (table, keyed list), `c.contains(k)`, `k in c` (map, its values optional or not): T Bool, Path empty.
//   Each distinct (Value, Path, Form) is one private helper of a baked emit (TypeScript embedded too), named ir.KeyHelperName
//   (keyAt_ / keyGet_ / keyHas_ + value + path fields, `_`-joined), listed by ir.KeyHelpers, reserved by the go (package scope), cpp
//   (detail) and ts (module) plans, E8005 on a collision; a translated fn's read or parameter spelled like a helper its body calls is
//   E8005 `derived` in cpp and ts; go escapes it, and every local, like any package-level name; data and types emits refuse key reads
//   (E8013 tableRead, E8014 TableRead), a baked emit whose values leaves Value out is E8019 UnselectedTableRead.
// KeyForm: KeyIndex, KeyGet, KeyHas.
// ExportFn gains Reads []*Read, the paths a translated fn reads, in its pure function's parameter order (CONFORMANCE.md §2.3; DECISIONS 524, 525; §4 review rule):
type Read struct {
    Name     string          // Path joined with `_`
    Path     []string        // fields, cases, or one precomputed method
    Type     TypeRef         // without the `?` Optional keeps
    Optional bool            // the read may be absent: an optional leaf, or a path through an optional step or a case
    Param    int             // the 1-based position in Params of the structured parameter the read is rooted at; zero reads self
    Presence bool            // the Bool presence of an optional record path, Path that record's
}
func (r *Read) Root() (param int, ok bool)   // the index in Params of r's structured parameter, and true; false for a read of self
type ResultColumn struct { Name string; Path []string; Type TypeRef; Presence, Optional bool }
func ResultColumns(fn *ExportFn) []ResultColumn   // the one sequence of a translated fn's expected-value columns (CONFORMANCE.md §7.2; DECISIONS 527, 528): every consumer walks it, none rebuilds it
func PublicApart(fn *ExportFn) bool   // whether a translated package-level fn (callers pass one; Kind is not checked) has its public function apart from its pure one: HasStructured(fn), or its Result, unwrapped from Optional, is a types.Int with Bits != 64 || !Signed, or a types.Duration; GoPure's Public and Pure and CppNamePlan.SplitPureName split on it, TypeScript's plan on HasStructured alone (CODEGEN.md §5.10; DECISIONS 524, 644; §4 review rule)
type Emit struct {
    Target Target; Out string              // Out as written, or a root name's expansion (CODEGEN.md §2.1): a resolvable path, for messages and build's checks
    Dir      string                        // output directory (a ts emit's: its file's), project-relative through the declared roots
    FileName string                        // ts: the file name in Dir
    GoImport string                        // go: the import path of Dir (CODEGEN.md §2.8)
    Mode Mode; Values []string; GoPackage, Namespace string   // typed options (DECISIONS 80); Mode ModeDefines: a cpp emit writing only <pkg>.defines.gen.h, no data emit and no translation (DECISIONS 569)
    Open []string                          // go, cpp, ts types: the opened enums and coded tables' lets (DECISIONS 339, 362, 619, §4 review rule)
    NoHook []string                        // go, cpp data: records and cases (V.Case) whose make hook this emit does not write (DECISIONS 363); filled only for packages a selected package imports, the only ones an importer reads
}
```

Each code generator is a pure function `func Generate(p *ir.Package, e *ir.Emit) ([]File, error)`
with `type File struct { Path string; Content []byte }`, `Path` relative to the emit's `Dir`.
`Package.Emits` and `PackageRef.Emits` may hold several emits of one target, the copies of an `out` list and the copies of several emits of one code target, no two under one owning root (CODEGEN.md §2.1, 612), and a generator is called with `ir.CopyOf(proj, p, e)`, the package
as copy `e` sees it, each import's emits narrowed to the copy it uses (CODEGEN.md §2.8): a caller
precondition, not a type change, added under §4's review rule (DECISIONS 270).
The C++ name plan also reserves, additively (ADR-0028 §6.4, under §4's review rule): in each class that
stores a non-boxed optional, the members `opt` and `opt_t`, and in `opt_t` the names `presence`, `get_<f>` and
`set_<f>`; in a `data` emit a container's `Open` and `order_`, a coded table's `rowOf_`, a record value's class's `Open`, the
free `Open<V>` of another package's record value, the access struct's `Open<V>` and
`Read<T>`, and detail's `<T>ReadState`, `k<T>MinRow` and `k<V>AllocPerByte`, `Read<T><N>` judged by pattern.
`ir` exports their names (`CppOptMember`, `CppOptClass`, `CppPresenceMember`, `CppGetPrefix`, `CppSetPrefix`,
`CppOpen`, `CppReadState`, `CppMinRow`, `CppAllocPerByte`, `CppOrderMember`, `CppRowOfMember`; `CppNamePlan.OpenName`,
`ReadName`, `ReadStateName`, `MinRowName`, `AllocPerByteName`) for gen/cpp to write; newly refused are a getter,
type or case override equal to `opt`, `opt_t` or (data mode) `Open` in such a class, a `#define` equal to a new
plan name (CODEGEN.md §7.9), and, in a `data` emit, a namespace name equal to a new access or detail name
(`E8005`, §3.5's in-plan collisions, as `Load<V>` and `Decode<Alias>` already are); `CppHookMember` is unchanged.
Coded ids (ADR-0028 §5, IR-CODED, under §4's review rule): `CodeIndexKind` values `CodeOffset`, `CodeDirect`,
`CodeSearch`; `CodeIndex.First` is the first code for `CodeOffset` (0 with none) and the smallest code otherwise;
`CodeIndex.Span` is `CodeDirect`'s slot count (largest − smallest + 1), 0 otherwise; `CodeDirectSlotsPerMember = 8`,
`CodeDirectMaxSlots = 1 << 20`. `OpenID(e *Emit, v *Value) bool` reports a coded table's let that a types-mode emit
opens. The three plans reserve, additively and in every mode, the names CODEGEN.md §5.2 and §5.3 give a coded id (an
opened one's as an opened `@codes` enum's), and for a closed `@codes` enum Go `enumCodeSlots_<E>`, C++
`detail::<E>OrdinalOfCode`, `detail::k<E>CodeSlots` and `ToPosition`, TypeScript `<e>FromCode`, keeping the
dense-based tables the generators write until GEN-*-CODED. `ir` exports `GoTableCodeOf`, `GoTableCodeSlots`,
`GoNamePlan.CountName`, `CppEnumHelpers.CodeSlots` and `.OrdinalOfCode`, `CppToPosition` and `TSFromCodeName`. A coded
table's `@cpp(defines:)` names are in `CppDefineNames` (hence `PackageRef.CppDefines` and `CppGuardNames`), not yet in
`CppDefineLines`.
Codegen agents start from hand-built `ir.Package` fixtures in `internal/gen/<t>/testdata/`,
before the front end exists. **Generators never resolve roots** (DECISIONS 108): stage E fills
every emit's `Dir`, `FileName` and `GoImport`, those of the imported packages' emits
(`PackageRef.Emits`) included, from `project.canon`'s declared roots and `go_module`, never from
a `--root` override, so a Go import (`<GoImport>/rt`, an imported package's `GoImport`) is read
off the IR and a C++ or TS relative include is the path from one emit's `Dir` to another's.

### 4.6 Edit paths — `internal/edit/path.go`

```go
package edit

type SegKind uint8  // Field (".f"), Key ("[k]"), Pos ("[#n]")
type KeyLit struct { Kind KeyLitKind; Text string; Int int64; Raw string }  // Word | Int | String (API.md §6.1); Raw as written (DECISIONS 87)
type Seg struct { Kind SegKind; Name string; Key KeyLit; Pos int }
type Path struct { Package string; Root string; Segs []Seg }

func Parse(s string) (Path, error)              // API.md §6.1; an error is a *SyntaxError
type SyntaxError struct { Offset int; Reason error }   // wraps edit.ErrBadPath (the API's canon.ErrBadPath) and Reason
func (p Path) String() string                   // as parsed

type Step struct { Seg Seg; Container types.Type; Value value.Value }
type Resolved struct { Canonical string; Steps []Step; Target value.Value }
func Resolve(s *Snapshot, p Path) (Resolved, error)  // API.md §6.2-§6.5; with Snapshot, at M4
```

`Step` and `Resolved` are declared now. `Snapshot` is `edit`'s own concrete type, not an
interface: the part of one build's results (the checked program and its evaluated values) that
`Resolve` reads, which `workspace` assembles from `build`'s results and hands to `edit`. `build`
sits above `edit` in §3, so no third injection seam exists (DECISIONS 107). Its fields follow
`build`'s result type, so `Snapshot` and `Resolve` are written with that type, not before.

### 4.7 The checked program — `internal/check/info.go`

What the type checker hands to every later package (`eval`, `views`, `i18n`, `ir`, `conform`,
`lsp`, `edit`). It is modelled on `go/types.Info`: the checker records every conclusion once, and
no consumer resolves a name, types an expression or classifies a literal again.

```go
package check

// Check runs phase 2 (EVALUATION.md §1, TYPES.md §1) over the parsed files of the loaded
// packages. Static findings go to the package bags; the result is immutable and safe for
// concurrent reads.
func Check(ctx context.Context, proj *project.Project, files []*syntax.File, bags Bags, fold Folder) *Program

type Bags map[string]*diag.Bag   // one bag per loaded package, by path; a map, not a third seam (DECISIONS 34)

// Folder evaluates a constant expression (TYPES.md §15) once check has typed it: refinement
// bounds, parameter defaults, codes and member values, `const` initializers. `eval` implements
// it (eval.NewFolder), so constants are computed by the one evaluator (principle 1). owner is
// the declaration e belongs to: its package's bag takes the findings, its file locates them.
type Folder interface {
    Fold(ctx context.Context, owner Object, e syntax.Expr, info *Info) (value.Value, bool)
}

type Program struct {
    Packages []*Package   // dependencies first, ties by qualified name (TYPES.md §3.1)
    Info     *Info
}

type Package struct {
    Path    string          // "resource.farm"
    Files   []*syntax.File  // source, layer and translation files, in path order
    Decls   []Object        // top-level declarations in (file path, position) order (EVALUATION.md §2.1)
    Imports []*Package
    Layers  map[string][]*syntax.AmendBlock   // by layer name (EVALUATION.md §9)
}

type Info struct {
    Types      map[syntax.Expr]types.Type           // every expression, after narrowing (TYPES.md §6.6), before Conv
    TypeExprs  map[syntax.Type]types.Type           // every written type, resolved; a ref carries its *types.Collection (TYPES.md §10.2)
    Defs       map[*syntax.Ident]Object             // each declaring identifier
    Uses       map[*syntax.IdentExpr]Object         // each name in value position, contextual names included (TYPES.md §4)
    NameUses   map[*syntax.Ident]Object             // each other identifier naming an object: type names, qualified-name parts,
                                                    // patterns, `.name`, literal fields, named arguments, amend segments, imports…
    Selections map[*syntax.SelectorExpr]*Selection  // each `.name` on a value (TYPES.md §3.5); a qualified form (§4.3) has none
    Conv       map[syntax.Expr]*Conversion          // the implicit conversion at a use (TYPES.md §6.2); absent: none
    Keys       map[syntax.Expr]*types.Collection    // symbolic keys and key literals, checked at evaluation (TYPES.md §1, §4.1)
    Symbols    map[*syntax.IdentExpr]bool           // identifiers kept as symbols: a dependent value's (§11.4), a load format (WIRE.md §6.1)
    Calls      map[*syntax.CallExpr]*Callee         // the resolved callee of each call; `F(a…)` in `F(a…).members`/`.typeName` has none (DECISIONS 306)
    Literals   map[*syntax.BraceLit]LitKind         // brace-literal classification (TYPES.md §5.2)
    Matches    map[syntax.Node]*MatchInfo           // each `match` expression or statement (TYPES.md §12.6)
    Broken     map[Object]bool                      // declarations with a static error, or naming one (TYPES.md §1)
    BrokenViews map[*syntax.ViewDecl]bool           // views holding an error (VIEWMODEL.md J4; ADR-0009, DECISIONS 228)
    BrokenTranslations map[*syntax.TranslationEntry]bool // translation entries holding an error (I18N T2; ADR-0009)
    NameKeys   map[*syntax.Ident]*types.Collection  // a bare name keying an entry: a map literal's `name:`, an amend line's `.k`; the collection the same name as a value gets in Keys (DECISIONS 470, 456)
    RefusedEmits map[*syntax.EmitDecl]bool          // emits E8002 refuses, which stage E leaves out (CODEGEN.md §2.1, 612)
    Ambiguous  map[syntax.Node]bool                 // bare words reported ambiguous, E2101 or a translated text's E1703 (additive, DECISIONS 800)
}

func (i *Info) ObjectOf(n syntax.Node) Object   // an *Ident in Defs or NameUses, an *IdentExpr in Uses; else nil; NameKeys names a collection, not an object, and ObjectOf does not read it
func ViewBroken(info *Info, d *syntax.ViewDecl) bool   // BrokenViews[d], or a parser recovery node in d (J4)

type ObjKind uint8   // Const Let Fn Method Param Local Field Member Case Entry Builtin TypeName Package Layer Check Test Widget
type Object interface {   // implementations are pointers, one per declaration, so == is identity
    Kind() ObjKind
    Name() string
    Pkg() string          // the declaring package; "" for built-ins
    Type() types.Type     // declared or inferred; types.ErrorType when broken; nil for a package, layer, check or test
    Decl() syntax.Node    // the declaring node; nil for built-ins
    File() *syntax.File   // the file holding Decl; nil for built-ins
}

type SelKind uint8   // Field, Entry (a table or keyed-list key), BuiltinMember (id, retired, kind, code…), Method
type Selection struct { Kind SelKind; Obj Object; Recv types.Type; Deref bool }  // Deref: through a ref;
                     // Obj nil: an entry of a collection with dynamic keys, looked up by name at evaluation

type ConvKind uint8  // Wrap (T to T?), Deref (ref T to T), EntryToRef (T to ref T; E3503 deferred),
                     // IntLitToFloat, CaseToVariant, ToList (table T or keyed list to [T], identities kept),
                     // Elements (lists, maps, pairs: Key and Inner per element),
                     // Present (S? to T?: Inner applied to a present value),
                     // FloatWiden (Float32 to Float, exact), FloatRound (Float to Float32, nearest-even binary32; E3202 on overflow)
type Conversion struct { Kind ConvKind; From, To types.Type; Inner, Key *Conversion }  // Key: map keys, a pair's first

type CalleeKind uint8   // Fn, Method, Builtin (STDLIB.md), Convert (`Int(f)`, STDLIB.md §2.1), Lambda
type Callee struct {
    Kind     CalleeKind
    Obj      Object        // Fn, Method
    Builtin  string        // "filter", "min"…
    Overload int           // the row of the STDLIB.md signature table that matched
    TypeArgs []types.Type  // bound type parameters (TYPES.md §12.2)
}

type LitKind uint8   // RecordLit, TableLit, MapLit, MapComp, ErrorLit
type MatchInfo struct {
    Scrutinee   types.Type
    Covers      [][]int   // per arm: the member or case indexes it covers (declaration order; Bool: 0 false,
                          // 1 true), NoneIndex for `none`
    Exhaustive  bool
    Unreachable []int     // arms reported W3601 or E3602
}
const NoneIndex = -1
```

- Every map is complete for the nodes of every declaration that is not broken: a consumer that
  finds no entry has found a checker bug. Maps are looked up, never iterated for output
  (`maprange`, §7.5). Every identifier is in `Defs`, `NameUses`, `Uses`, `Keys`, `Symbols` or
  `NameKeys`, unless it is a `.k` naming an entry of a keyed list reached through a variant case's
  field, a map value or a list element (after any step that is no record field), in an amend path
  or as a value (`amend b { v.items.k: … }`, `v.items.k`, `m["a"].k`, `ls[0].k`): no let or record
  field owns such a list, so no `types.Collection` names it and none will; its key is looked up by
  name at evaluation (`Selection.Obj` nil) (DECISIONS 470, 558), or unless it names no object (an
  annotation, a project key, an emit target, an option or a built-in's parameter, an `expect`
  outcome or code); `emit … values:` names, the `{f}` variables and the `{m}` method names of
  `@files` templates are in `Uses` (the `.g` of `{f.g}` in `NameUses`; a `g` that several cases of
  a variant `f` declare is an occurrence of each, marked ambiguous, as is an amend segment through
  such a field; a field typed by one case is not a variant and is never ambiguous; the names after
  an ambiguous segment are resolved in every candidate's type, plain when they name one
  declaration across them, else ambiguous under each) (DECISIONS 275, 570). `Occurrence` is
  `{File, Span, Kind, Site, Ambiguous}`. `Program.Occurrences(Object)` lists every recorded
  occurrence of an object, built lazily once (additive, DECISIONS 275).
- A recovery node (`BadExpr`, `BadType`, `BadStmt`, `BadDecl`, GRAMMAR.md §10) makes the
  declaration holding it broken; a `BadExpr` or `BadType` is typed `types.ErrorType` (TYPES.md
  §1) and nothing else is recorded for any of them; a top-level `BadDecl` declares nothing.
- Constants needed during checking (refinement bounds, `..=FARM_MAX_MODELS`, TYPES.md §1 step 2
  and §15) are folded through `Folder` as soon as their expression is typed; a cycle between
  constants is `E4301`. `build` passes `eval.NewFolder(bags, opt)`, and its evaluator then spends
  that folder's counter (`UseFolder`, §4.8: one counter per invocation, DECISIONS 104); tests of
  `check` pass a fixture folder that knows only literals.
- `Check` and `Bags` land with the checker in M1; the rest is written in M0 (DECISIONS 101).

### 4.8 The evaluator's host — `internal/eval/host.go`

`eval` sits above `load` and `verify` in §3 and may not import them, yet the evaluator forces
`load` expressions (EVALUATION.md §1, §3.1) and verifies at once a value first forced after
stage B has started (EVALUATION.md §1). It declares what it needs; `build` implements it with
`load` and `verify` and injects it at construction.

```go
package eval

type Host interface {
    // Load forces one load expression against its expected type (WIRE.md §6). Read and decode
    // findings go to the bags; false means the value is poisoned (EVALUATION.md §7).
    Load(ctx context.Context, e *syntax.LoadExpr, expected types.Type) (value.Value, bool)
    // Verify runs stage B (EVALUATION.md §5) on a top-level value; false means it is invalid.
    Verify(ctx context.Context, root Root, v value.Value) bool
}

type Root struct { Pkg, Name string }   // a top-level value (EVALUATION.md §2.1)

type Options struct {
    Budget int64      // project.budget; 0: the default, 10^8 steps (EVALUATION.md §12.2)
    Layers []string   // the active layers, in stack order (EVALUATION.md §9.1)
}

func NewFolder(bags check.Bags, opt Options) check.Folder                   // constants only (§4.7)
func New(prog *check.Program, host Host, bags check.Bags, opt Options) *Evaluator
func (e *Evaluator) Force(ctx context.Context, root Root) (value.Value, bool)   // stage A for one root
func (e *Evaluator) BeginVerification(ctx context.Context)   // stage B: host.Verify on each value forced so far, in the
                                                             // order its evaluation completed; from now on a first Force verifies too
func (e *Evaluator) MarkInvalid(v value.Value)               // verify's soft findings (EVALUATION.md §7.3, DECISIONS 79)
func (e *Evaluator) Invalid(v value.Value) bool              // marked by a conversion or by verify; rules skips checks above it
func (e *Evaluator) Call(ctx context.Context, fn check.Object, recv value.Value, args []value.Value) (value.Value, bool)

// Additions (DECISIONS 250), each additive: New and NewFolder are unchanged.
func (e *Evaluator) UseFolder(f check.Folder) bool   // e spends NewFolder's counter f: one per invocation (DECISIONS 104);
                                                     // false, a no-op, once e has evaluated anything or for another Folder
type Folds struct { /* the folds one NewFolder folder made up to a point, in order */ }
func FoldsOf(f check.Folder) Folds                   // the zero Folds for another Folder
func (fs Folds) Replay(ctx context.Context, bags check.Bags) check.Folder   // a folder on a counter of its own that made
                                                     // fs's folds again, each seeing what it first saw (EVALUATION.md §12.2)
func (fs Folds) Reads() []Root                       // every constant fs's folds read, once each, in fold order:
                                                     // stage A's item 3 (EVALUATION.md §2.1; DECISIONS 271)
type LoadMemo interface {                            // optional capability of a Host whose loads the memo replays (§7.6)
    LoadRecorded(ctx context.Context, e *syntax.LoadExpr, expected types.Type) (value.Value, bool, LoadInputs)
    LoadReplay(ctx context.Context, e *syntax.LoadExpr, in LoadInputs) (done func(), ok bool)
}
type LoadInputs any                                  // what a LoadMemo recorded of one load
```

- `build` wires the seams at run time, never at import time: `prog := check.Check(…,
  eval.NewFolder(bags, opt))`; then it creates its host, `ev := eval.New(prog, host, bags,
  opt)`, and `host.verifier = verify.New(ev, loader, …)`; `verify` imports `eval` (it is below
  it) to force the targets of refs and to mark invalid values.
- The evaluator returns no Go error for a language failure: those are findings. `ctx`
  cancellation stops it, and the caller reports the interrupt (§8.5).
- Tests of `eval` use a fixture host (`internal/eval/testdata/`) that serves values from txtar
  archives, before `load` and `verify` exist (§5.3).
- `Host` and `Root` are written in M0; `Options`, `NewFolder`, `New` and the `Evaluator` land
  with the evaluator in M1 (DECISIONS 101).

---

### 4.9 The bit plan — `internal/binwire/plan.go`

The bit area of a record or a case (BINARY.md §4.5) is one plan the encoder, the decoder and the four generated readers share (ADR-0028 §3, adjudications A19, C17). Owner IR; frozen since BIN-ENCODE, before any reader unit; a
change follows §4's review rule with the owners of GO, CPP, C, TS, VM and API.


```go
package binwire

type Slot struct {
    Field    *ir.Field    // nil for a stored function
    Fn       *ir.ExportFn // nil for a field
    Presence int          // bit index, -1 when not optional
    Value    int          // bit index, -1 when the type (outer ? removed) is not Bool
}

// Slots: non-input fields in declaration order, then stored fns without parameters in order.
type Plan struct {
    Bits  int
    Slots []Slot
}

func PlanOf(fields []*ir.Field, fns []*ir.ExportFn) *Plan

// Reads: a bit of the area is read by some field or stored result (not only an optional Never's presence bit).
func (p *Plan) Reads() bool

// Never: the presence bits of the optional Never fields and stored results, in slot order (DECISIONS 690; Reads and Never added by BIN-NEVERBIT, §4 review rule).
func (p *Plan) Never() []int
```

Bits are given slot by slot, a presence bit before a value bit; no consumer counts them again. `TestPlanShape` pins
the shape.

## 5. Owners and order of work

### 5.1 Agents

One owner agent per package. An owner writes the package, its tests and its goldens, and reviews
every change to its frozen contract.

| Agent | Packages | Companion documents implemented |
|---|---|---|
| **SYN** | `source`, `syntax`, `format`, `jsonsrc` | GRAMMAR.md, FORMATTER.md |
| **TYP** | `types`, `check` | TYPES.md |
| **EVL** | `value`, `eval` (+ `eval/std`), `conform` | EVALUATION.md, STDLIB.md, CONFORMANCE.md (vectors) |
| **VER** | `verify`, `rules`, `lock` | TYPES.md (verification), EVALUATION.md (checks, tests), LOCK.md |
| **LOD** | `project`, `wire`, `load` | WIRE.md, SPEC §3, §13 |
| **IR** | `ir`, `gen/json`, `binwire`, `gen/bin`, `gen/sh`, `build` | §4.5 (the IR), FINGERPRINT.md, BINARY.md, SHELL.md, CODEGEN.md §2 (files, headers), WIRE.md (emit layout) |
| **GO** | `gen/go` | CODEGEN.md (Go), CONFORMANCE.md (Go) |
| **CPP** | `gen/cpp` | CODEGEN.md (C++), CONFORMANCE.md (C++) |
| **TS** | `gen/ts` | CODEGEN.md (TS), CONFORMANCE.md (TS) |
| **C** | `gen/c`, `gen/c/layout`, `gen/c/runtime` | CODEGEN.md §8a (C) |
| **VM** | `views`, `gen/view`, `i18n`, `api/vm` | VIEWMODEL.md, viewmodel.schema.json, I18N.md |
| **API** | `edit`, `workspace`, `api`, `cli`, `cmd/canon` | API.md, CLI.md, §8.1 of this plan |
| **LSP** | `lsp`, `editors/vscode` | §8.4 |
| **MIG** | `convert` | §8.3, §8.5 |
| **QA** | `diag`, `testkit`, `examples/_fixtures`, `examples/features`, CI, benchmarks, `make check`, `tools/audit` baseline | §7, §12, DIAG-01 |

### 5.2 Order of work

Phases run in order; agents inside a phase run in parallel. A phase ends when its milestone's
acceptance tests pass.

| Phase | SYN | TYP | EVL | VER | LOD | IR | GO / CPP / TS | VM | API | LSP / MIG | QA |
|---|---|---|---|---|---|---|---|---|---|---|---|
| **M0** contracts | `source`, `ast.go` | `types.go`, `check/info.go` | `value.go`, `eval/host.go` | lock format types | `project` schema types | `ir.go` | review `ir.go`; IR fixtures | review | `api/canon.go` (done), `edit/path.go` | — | `diag`, `diaggen` and `codes.go` generated from ERRORS.md, harness skeleton, CI skeleton, fixture extractor |
| **M1** taxonomy | parser (all examples), AST goldens | checker | eval + std subset, layers (DECISIONS 187, 196) | verify, lock, rules | `project`, `wire` encode | `ir`, `gen/json`, `build` | GO: baked; CPP/TS: baked from IR fixtures | — | `cli` check/build/version/init/new | — | fixtures, findings files, determinism job |
| **M1.5** generated programs | — | — | — | — | — | — | — | — | — | — | program generator and the four suites of §7.7 (beside M2) |
| **M2** pipeline | `jsonsrc` | export fns | `conform` | `rules` tests | `wire` decode, `load.dir` | fingerprint, reload IR, portable subset check | GO/CPP: data mode, stores, conformance | — | `cli` test | — | toolchain CI jobs |
| **M3** load + view | `format` (start) | dependent types, views, i18n, layers | — | dependent verification, assets | `load` (all forms) | `types` mode | CPP: `types` mode | `views`, `gen/view`, `i18n`, `api/vm` | `Check`/`Value`/`ViewModel` in `api` | — | real-data job, benchmark generator |
| **M4** fmt + edit | `format` done, JSON source printer | `check.Session` (incremental re-check) | incremental memo | — | — | — | — | `Evaluate` support | `edit`, `workspace`, full `api`, fmt/explain/refs/watch | — | edit goldens, fuzzing, perf gates |
| **M5** LSP + agent CLI | recovery hardening | position queries; Canon-name rename | — | — | — | — | — | — | `cli` edit/rename | LSP: server, grammar, extension | LSP transcripts, edit/rename goldens |
| **M6** legacy C++ + TS | — | — | — | — | — | legacy IR | CPP: `fields`/`both`/`getters`; TS: data, then complete | — | — | — | feature examples |
| **M7** migration | — | — | — | — | — | — | — | `i18n stub`/`status` | `cli` wiring | MIG: `convert` | real-data runs |

M5, M6 and M7 run in parallel once M4 is accepted. M6's C++ work may start after M3. M1.5 runs
beside M2 (DECISIONS 206).

### 5.3 Rules for parallel agents

- An agent edits only its packages. A needed change elsewhere is an issue to the owner.
- Tests that need another module's output use fixtures (`testdata/`), never the other module's
  unfinished code.
- A frozen contract (§4, `api/canon.go`) changes only through §4's review rule.
- A new or changed diagnostic is a change to `spec/ERRORS.md` (and to its owning document),
  reviewed by QA; `codes.go` is regenerated, never edited (§4.4).

---

## 6. Milestones

Each milestone lists its scope and acceptance tests. "Golden" means byte-for-byte comparison
(§7.1). All milestones also require: `make check` green (§12.2: gofmt, vet, tests, goldens, the
code auditor with its ratchet, `maprange` included), `go test -race ./...` green, the
determinism job green (§7.5), and every new registry code tested (§7.2).

### M0 — Contracts

- Scope: the module skeleton of §2-§3, following the code doctrine (§12: a `doc.go` and an example
  test per package, `constants.go` and `errors.go` where needed); the eight contracts of §4 as
  compiling Go; `api/canon.go` split by concern (§12.4); `diaggen` and the `codes.go` it generates
  from `spec/ERRORS.md` (ERRORS.md §2), with the `diag-check` gate; the golden harness; `make
  check` and CI running it; the audit baseline in `.sovaudit/` (§12.3).
- Accepted when: the contracts compile, each is approved by its consumers, `internal/diag/codes.go`
  regenerated from `spec/ERRORS.md` is unchanged (`diag-check`), every message of ERRORS.md renders
  from its constructor in a table test, `make check` passes, and the harness runs one trivial
  golden.

### M1 — v0: `taxonomy.canon` to baked Go and JSON

- Scope: full parser; resolver and type checker; evaluator with the stdlib subset used by
  `teamboard`, `sovcommon/ui`, `sovcommon/roles`; verification; stable tables and `canon.lock`;
  record and package checks; IR; `gen/json`; `gen/go` in `baked` mode; `canon check`, `build`,
  `lock check`, `version`, `init`, `new`.
- Accepted when:
  1. Every `.canon` file under `examples/` parses with no `E11xx` finding, and its AST dump equals
     `internal/syntax/testdata/ast/<example path>.txt`.
  2. `canon check teamboard` (fixtures, §7.3) exits 0 and prints exactly
     `examples/teamboard/expected/findings.txt`.
  3. `canon build --target go --target json teamboard sovcommon...` writes outputs equal to their
     goldens: Go for `teamboard`, `ui`, `roles`, and JSON for the taxonomy values (taxonomy.canon's
     `emit json`). The `emit ts` of these packages waits for `gen/ts` (M6). This milestone adds
     `examples/teamboard/expected/MANIFEST` and the output goldens it lists (§7.1), including
     `teamboard/canon.lock canon.lock`.
  4. The generated Go compiles with the current Go (DECISIONS 205), passes `go vet`, and a smoke
     test reads every value through the getters.
  5. `canon.lock` of `teamboard` equals its golden `examples/teamboard/expected/canon.lock`
     (LOCK.md §9.1), compared through the MANIFEST like every output (§7.1); deleting a status
     gives `E6001`; renaming one gives `E6001`; retiring one and building passes.
- M1 is accepted on items 1–5. The `teamboard` integration (in a branch of `services/sovcommon`,
  its hand-written loader replaced by the generated package, the service tests passing) is not
  part of it: like every consumer integration, it waits for the integration gate of M1.5
  (DECISIONS 189, 206).

### M1.5 — Generated-program testing

- Scope: the program generator and the four suites of §7.7 (DECISIONS 200), built by QA in
  `internal/testkit`. It runs beside M2.
- Accepted when: every ERRORS.md rule has a mutation operator; one nightly run of the four suites
  is clean under its memory cap; every counterexample found is shrunk and kept as a txtar.
- **Integration gate.** No consumer integration (sovcommon `teamboard` included) starts before
  the four suites run clean (every ERRORS.md rule mutated, well-typed programs agreeing between
  the evaluator and the generated code, metamorphic variants unchanged) and conformance is green
  (DECISIONS 206).

### M2 — Pipeline: data mode for Go and C++, with goldens

- Scope: `load.dir` of JSON, wire decode, keyed lists, `@json(unit:)`, export fns of the three
  kinds, conformance vectors and tests for Go and C++, `data` mode loaders, `@reload` stores and
  snapshots, fingerprints, `canon test`, `jsonsrc` positions in findings.
- Accepted when:
  1. At the start of M2 the compiler regenerates `examples/pipeline/expected/` (GEN-01); the
     orchestrator reviews the diff against the conventions of the existing Go and C++ code
     (sovcommon, Source) and decides (DECISIONS 190); from then on `canon build pipeline` equals
     them byte for byte.
  2. Generated C++ compiles with `-std=c++17 -Wall -Wextra -Werror` on GCC 9 and current, Clang 10
     and current, and MSVC 19.2x `/std:c++17 /W4 /WX`, with nlohmann/json 3.9 and current.
     `RunPipelineConformance()` returns 0 (CPP-06).
  3. `go test` of the generated Go package passes (conformance) with `-race`.
  4. `canon test pipeline` reports 1 passed; breaking `healFor` in a copy reports the failing
     `expect` in the CLI.md §3.5 format.
  5. Both loaders refuse a data file whose `$schema` differs, with a message naming both
     fingerprints; `Reload` keeps the old snapshot on failure (Go test with `-race`, C++ test).
  6. FINGERPRINT.md's test vectors pass.
  7. A finding in `data/II_POT_HEAL_L.json` points at the right line and column and pointer.

### M3 — Load and the view model

- Scope: every `load` form; `at:`, `partial:`; `load.defines`; assets; dependent types, dependent
  maps, parameterized records; inline variants; layers and inputs; views, translations, `gen/view`;
  C++ `types` mode; `canon explain` for values; `api.Check`, `Value`, `ViewModel`.
- Accepted when:
  1. Every example package, checked against `examples/_fixtures`, prints exactly its
     `expected/findings.txt`.
  2. The view models of `farm`, `events` and `pipeline` validate against
     `spec/viewmodel.schema.json` and equal their goldens.
  3. `canon build balance.parity` output equals its golden.
  4. `canon explain config.server.port --layer louis` prints its golden (CLI.md §3.7 format).
  5. `api.ViewModel(pkg).JSON()` equals the `emit view` file for every example with one.
  6. The C++ `types`-mode output of `events` compiles and `Decode` accepts the fixture
     `EventConfig.json`.
  7. Real-data job (§7.3) runs `canon check resource... balance...` on the real `Resource/` tree
     and its findings are reviewed and stored as `testdata-real/realdata/findings.txt` (not gating, §7.3).

### M4 — Formatter and the edit API

- Scope: `canon fmt` (`.canon` and `--json-sources`), `format` fixed points, the complete public API
  (API.md), `Evaluate`, `Watch`, `canon explain`, `refs`, `--watch`; the incremental memoization
  needed by NFR-01.
- Accepted when:
  1. Every example is a fixed point of `canon fmt`; `fmt --check` passes; formatter fuzzing finds
     no non-idempotent input in 10 minutes.
  2. Every numbered rule of API.md has at least one test naming it (§7.4); all pass.
  3. The minimal-write invariant (API.md M6) holds under fuzzing: random `Set`/`Add`/`Remove` on
     every example and on the benchmark project, under §7.6's fuzz gate.
  4. NFR-01 edit and evaluate targets hold on the benchmark (§7.6).
  5. Crash test: an FS that fails at each rename in turn leaves, after `Open`, every file as before
     the edit.
  6. Stress test under `-race`: 8 readers, 1 editor and 1 watcher for 60 s, no race, no stale read
     after an edit returns. The duration is a minimum: the run goes on until its work floor is met
     (at least 10 edits, every reader observing after an edit), failing only at a hard cap, and it
     checks content, not only revisions, on every kind of read.
- M4 has no studio integration spike: the current resourcestudio is not adapted, and a new
  studio is built on the Canon API (DECISIONS 191).

### M5 — Language server and agent CLI

- Scope: §8.4; `canon edit` and `canon rename` (CLI.md §3.15, §3.16; DECISIONS 274).
- Accepted when: scripted JSON-RPC transcripts (`internal/lsp/testdata/*.txtar`) pass for every
  feature of CLI.md §4; UTF-16 conversion tests with non-ASCII text pass; diagnostics for an edited
  entry file of the benchmark project are published within 500 ms of the last change; findings in
  JSON files are published without the file being open; `canon edit` applies a request and its
  printed `undo` restores every value (API.md E22), and every file byte for byte where the edit
  kept the layout, on every example of `examples/features/edits`;
  `canon rename` has a golden per name kind (field on the wire, type, function, let, local) and a
  refused stable id, each undone by its printed undo byte for byte (DECISIONS 275).

### M6 — Legacy C++ modes and TypeScript

- Scope: `@cpp(struct, header, access: fields | both | getters, field, type, name)`, `@cpp(defines)`,
  `E8201`; the TS target in every mode, with conformance tests.
- Accepted when: the `examples/features/legacycpp` `ItemProp` example compiles in all three
  modes against its hand-written header fixture, and in `getters` mode the expected compile errors
  are the listed reads; TS goldens pass `tsc --strict --noEmit` (TS 5.0 and current) and
  `node --test` (Node 20 and current) for every example with a TS emit: `sovcommon/ui`,
  `sovcommon/roles` and `teamboard` (baked), `features/embedded` (embedded) and `features/lookup`
  (lookup tables); the `data` mode and translated functions through the `features/ts` example of
  §7.9 (the pipeline has no TS emit); `E8101` is tested.

### M7 — Migration tools

- Scope: `canon convert`, `canon i18n stub|status` (`canon infer` dropped, DECISIONS 188).
- Accepted when: `convert potions` on a copy
  of `pipeline` passes its proof and writes its golden files; a convert whose proof fails writes
  nothing and prints the differences; `i18n stub fr` on `farm` equals its golden.

---

## 7. Test strategy

### 7.1 Goldens from `examples/`

- **Harness.** `internal/testkit/golden` runs, for each example directory with an `expected/`
  folder: copy the project and `examples/_fixtures` into a temporary directory; open it with
  `Options.Roots` redirecting the roots as `examples/_fixtures/README.md` says (a root with a
  fixture directory, `resource` and `client`, at the copied fixtures; every other root outside the
  project at an empty temporary directory the harness creates, since a required root that does
  not exist stops `Open` (`E1013`, DECISIONS 332); the roots inside the project, `pipeline_go` and
  `features`, unchanged, since the project is already a copy); run `Check`, then `Build`. The
  copy leaves out a `project.local.canon`.
- **Manifest.** Outputs are compared only for an example that has `expected/MANIFEST`: today
  `pipeline`; `teamboard` gets one in M1 (M1 item 3), and each later example when its outputs are
  frozen. The manifest lists one line per output: `<display path written> <golden path relative
  to expected/>`, e.g. `pipeline/out/potions.json potions.json`, the display path being the
  written form of WIRE.md §2.3 (project-relative for `emit … { out: "out/" }`). Every written
  output must be listed and every listed output written. A `canon.lock` that the build writes or
  appends to is an output like the others: it is listed as `<package dir>/canon.lock canon.lock`
  (for teamboard, `teamboard/canon.lock canon.lock`). Without a manifest, only
  `expected/findings.txt` is compared (§7.2).
- **Comparison.** Byte for byte. The one exception is the transition of GEN-01: until the start of
  M2, the illustrative pipeline goldens are compared semantically (parsed JSON; Go and C++ modulo
  comments and whitespace) and the test is marked "illustrative".
- **Binary goldens.** A golden ending in `.cbin` is compared byte for byte, and the harness writes (under `-update`) and compares beside it `<golden>.dump`, `binwire.Listing`'s annotated listing: a header line naming the schema identifier and the chunk count, then one line per encoded item, its offset as 8 hex digits, up to 16 of its bytes in hex, its value path and what the bytes encode. A review reads the `.dump` diff; every MANIFEST `.cbin` has its `.dump`, which is not a build output and not listed in MANIFEST. Each binary golden decodes (`Project.Decode`) to the JSON golden of the same value, byte for byte.
- **Shell goldens.** `TestShellRoundTrip` takes every example whose MANIFEST lists a `bash` or `env` output (and a
  fixture of its own under `testdata/shellrt`) and reads each file with the real shells: bash always, dash and busybox
  too when it holds no collection, and for `env` the Go reference reader of rule B and node's `util.parseEnv`. Every
  name's bytes, and an `env` file's line order, equal a test-side reference of SHELL.md §4 applied to the example's
  `emit json` golden of the same `let`, read with the value's declared type so that the JSON-only annotations SH-09
  ignores are undone (`@json(codes)`, `@json(unit:)`, `@json(int)`, `@json(none:)`; a `@json(bits)` list compares as a
  set, since the wire keeps no order, WIRE §5.3). Dependent values take their branch from the decoded discriminant.
  Each selected `const` is compared too, its type from `check`, its value from the IR, so the name set is exact. Each
  such example is rebuilt under `GOMAXPROCS=1` and `8` (§7.5). DECISIONS 711.
- **C goldens** (DECISIONS 721, 728). Every example with an `emit c` holds its C files under `expected/`, written by
  `-update` and compared byte for byte; `canon_c.h` is a runtime copy, whose stamp moves only when its text does. Every
  example that carries a C++ `baked` emit C accepts also carries `emit c`, in its own `out` directory; an example
  holding a translated function carries none, and the refusal is proven by `E8019` `CTranslatedFn`'s findings txtar.
  Each C golden is compiled and run by CODEGEN.md §8a.11's tests: its driver dumps every value through the public
  surface and equals the reference dump (CT-02), and every golden compiles on §7.8's rows (CT-07).
- **Update.** `go test ./internal/testkit/golden -update` rewrites goldens (`Check`, then `Build`
  into the fixture roots). CI never updates; a golden change is reviewed in the diff like code.
- **Smoke tests.** `expected/` holds only compiler output. The smoke test of an example's
  generated Go module lives in `internal/testkit/golden/testdata/smoke/<example>/`, and
  `goldens-vet` copies it beside a temporary copy of the module (DECISIONS 201).
- **Command output goldens.** The samples in CLI.md (§2.4, §3.5, §3.7, §3.8) are frozen as
  goldens in `internal/cli/testdata/` (CLI-03), run against the examples.

`goldens-vet` runs an example's Go conformance where a hand-kept `go.mod` sits under its `expected/`.

### 7.2 Expected findings

- **Per example.** `examples/<ex>/expected/findings.txt`: the output of `canon check <packages>
  --color never` against the fixtures: the text form of API.md §4.4, sorted per API.md F2,
  followed by the summary line with the duration replaced by `(…)`. An example that must be clean
  has only the summary line.
- **Per example, tests.** An example may also hold `expected/tests.txt`: the stdout of `canon
  test <package>` against the fixtures (CLI.md §3.5), the duration replaced by `(…)`, compared
  byte for byte; the exit code is the one the file implies (1 when its summary counts a failed
  test or it prints a static error, else 0). It is written by the CLI, as `findings.txt` is
  (DECISIONS 398; `pkgchecks`, §7.9).
- **Per code.** Every registry code has at least one test case:
  `internal/<pkg>/testdata/findings/<CODE>_<n>.txtar`, a txtar archive holding a minimal project
  and a `findings.txt` section. The audit rule `diag-code-untested` fails when a code the
  compiler reports has none (DECISIONS 55).
- **Negative cases live in tests, not in fixtures.** The fixtures are clean except on purpose
  (`examples/_fixtures/README.md`): no fixture produces an error, and the few warnings they
  produce mirror findings of the real data (farm's unreachable levels, heistia's duplicate
  description), each listed in the example's `findings.txt`. Errors firing are tested by the
  per-code txtar cases above, by `expect … fails` / `warns` in the examples' `test` blocks, and by
  `examples/features/`.

### 7.3 Fixture tree (ORG-02)

`examples/_fixtures/<root>/` mirrors each root the examples read (`resource`, `client`) with the
smallest files that exercise each example: real rows, trimmed, key names and value spellings
kept. [`examples/_fixtures/README.md`](../examples/_fixtures/README.md) is the authority: it lists
every fixture and what reads it, how the harness redirects roots, and the rules (real shapes,
UTF-8 and `\n`, placeholder icons named exactly as the data names them, clean except on purpose,
small). Total size ≤ 300 KB. From M0, QA regenerates them with
`go run ./internal/testkit/cmd/fixturegen` (deterministic: fixed list of ids, fixed order) and
commits the result; the tool is re-run only on purpose. Files an example reads by a relative path
(`pipeline/data/`, `features/*/data/`) live next to the example.

A **real-data job** (`make check-real`, non-gating, runs where `testdata-real/` holds the real
`Resource/` tree, DECISIONS 29) checks the examples against it, `client` still redirected to the
fixtures, and records `testdata-real/realdata/findings.txt` (git-ignored) for review; the reviewed
list goes to `meta/handoff/` as a list only.

### 7.4 API rule tests

Every numbered rule of API.md (O1…X2) has at least one test that cites it. A citation has one
form, `API.md <id>` (a list, `API.md E1, E2`, is allowed; a range is not), and counts only in the
doc comment or body of a `Test`, `Example` or `Fuzz` function or in the comment of a txtar archive a
harness reads; it must prove its rule. Edit tests are txtar goldens in
`internal/edit/testdata/edits/`: the files before, the `Edit` in its JSON form (API.md §8.8), the
files after, and the `EditResult` through a JSON projection of the tests' own (without `Revision`:
`EditResult` has no public JSON form). A golden records an error if and only if its name starts
with `refuse_`; an unexpected error fails it. On every case that applies, the test asserts the
minimal-write invariant M6 (its one-line clause wherever M6 applies it, never by opt-in), N12 and
the `Undo`. A coverage test lists the rule ids found in API.md and fails when one has no test.

### 7.5 Determinism (NFR-05)

- **Twice, differently.** CI builds every example twice, with `GOMAXPROCS=1, Workers=1` and
  `GOMAXPROCS=8, Workers=8`, through a test FS that returns directory listings in a different
  random order each time, from two different absolute checkout paths, with different `TZ` and
  `LANG`. All outputs, findings (text and JSON), view models and lock files must be identical.
- **Across platforms.** Linux, macOS and Windows runners build the examples; outputs must equal the
  Linux goldens byte for byte (NFR-04).
- **No map order.** The audit rule `maprange` (`tools/audit`, run by `make check`, DECISIONS
  110) reports every `range` over a Go map, or over `maps.Keys`, `maps.Values` or `maps.All`,
  tests included, in the packages `api`, `binwire`, `build`, `diag`, `edit`, `format`, `gen`, `i18n`, `ir`,
  `jsonsrc`, `lint`, `lock`, `views`, `wire` and the packages under them. A loop that is
  order-independent is annotated `//canon:unordered` with a reason.
- **Race.** Every test runs under `-race` in CI.

### 7.6 Performance (NFR-01)

- **Benchmark project.** `go run ./internal/testkit/cmd/benchgen -seed 1 -out bench/` generates a
  project that looks like the item domain: a `stable table Item` with **7,000 entry files** placed
  by `@files("items/{kind}/{id}.canon")`; `Item` has 12 shared fields and a variant of 8 cases
  with about 40 fields each (about 50 set per entry); refs into a 7,000-define header and a
  500-entry monster table; an asset field with 7,000 icon files; a view with `title`, `search`,
  `filters`, `columns`; 3 record checks and 2 package checks (uniqueness, group-by). A twin package
  reads the same data as 7,000 JSON files with `load.dir`.
- **Targets**, measured on the reference machine, Louis's local machine (Linux x86-64, AMD Ryzen AI
  9 HX 370, 24 cores; the benchmark prints the CPU model; a recorded number states its machine and
  the load average at the run's start (printed by the bench) and at its end (recorded by hand), so
  runs compare only at equal load, DECISIONS 261), for the benchmark project plus all examples:

  | Measure | Target |
  |---|---|
  | cold `canon check` (empty cache) | ≤ 10 s |
  | warm `canon check` (unchanged manifest) | ≤ 1 s |
  | `Edit` of one entry field, re-check and write, p95 over 200 random `Set`s | ≤ 450 ms |
  | `Evaluate` of one entry after a committed edit, p95 | reported, not gated (only the refresh sum is stable, DECISIONS 382) |
  | studio refresh after a committed edit (Evaluate of the entry, then a Value), p95 | ≤ 1050 ms |
  | peak RSS during cold check | ≤ 1.5 GB |
  | view model per package, without search index | ≤ 5 MB |

- **Gates.** The full benchmark is an opt-in make target run on the reference machine, never part of
  `make check`; exceeding a target fails it, and its numbers are recorded in `meta/`. A 4-core CI
  runner (Linux x86-64, 4 cores, 16 GB) may run it, or a 1,000-entry version, as a report that never
  gates (DECISIONS 261). The edit benchmark (`bench-edit`) gates the `Edit` p95, cold check, cold RSS and the
  view-model size, and reports the `Evaluate` p95. After each timed `Set` it times the studio's
  next reads of the new snapshot (API.md V14), the `Evaluate` above then a `Value` of the edited
  entry; their sum is the refresh, gated at its own target (DECISIONS 382), since whichever first
  needs the snapshot's every-package analysis pays for it. Warm `canon check` is reported, not gated, until the
  on-disk cache is turned on (`Options.Cache` is accepted and inert in M4). A gate never passes
  silently:
  - cold check and RSS are measured per project (the benchmark and each example), each against its
    target; a project with errors is not measured;
  - the 200 timed `Set`s draw every editable scalar field kind present (assets, as another existing
    file of the type not held before, and `String`s of named or literal-union types included)
    with fresh valid values, the fields the package's checks read included; rejected `Set`s are
    reported apart and not counted, as are `ErrNotEditable` refusals, each bounded at 10% on the
    benchmark (more fails the run), while on the examples, whose checks tie fields together on
    purpose, the share is reported; on the benchmark, a kind present but never drawn fails the run;
  - the edit fuzz run with `-edit.bench` fails if the benchmark gets no `Set`, `Add` or `Remove`
    applied, if its baseline coverage never completes, or if, past the baseline, execs fall under
    2,000 per minute or applied edits under 200 per minute per project (about a fifth of the
    reference machine's rate). On the benchmark each input is one op copying at most 1,000 values;
    multi-op sequences and whole-collection copies are fuzzed on the examples only (DECISIONS 261).
- **Scale bench** (`make bench-scale`, part of `make bench`; a report, never a gate). `benchgen` writes the benchmark project at 1x, 3x and 5x, where 1x is 15,000 entries: the size of Resource's own sources (about 20 MB of `.canon` text) and the memory of its whole `canon check` (about 2 GB). For each size it runs one cold `canon check` in a fresh process and prints and records the wall time and the process's peak RSS, with the machine and the load average at the start. Its time axis is a lower bound for a project of Resource's shape (3 packages, no emit, light evaluation). Its numbers decide whether the on-disk cache leaves its parked state.
- **Conformance scale bench** (`make bench-conform`, part of `make bench`; a report, gated only on the targets compiling and passing). `internal/testkit/cmd/vectorgen -n 5000 -recv 0|200` writes one translated function with 5,000 captured test calls, without and with 200 receivers; the bench times `canon check`, `build` and `test`, each in a fresh process on a project holding no state from an earlier command, compiles and runs the Go, C++ (g++, clang++ and clang++ with libc++, at `-O2`) and TypeScript (tsc 5.0, node) conformance files, and prints the machine, vectors, file sizes, times and the peak RSS of the largest process (DECISIONS 542, 543). It shows the vector cap at scale (5,000 test vectors plus at most 4,096 generated per function); the C++ table's own scale guard is `internal/gen/cpp`'s conformance table test, far past this bench's row count.
- **Binary data bench** (`make bench-binary`, part of `make bench`; a release gate). `internal/testkit/cmd/datagen` writes one table whose record has the shape of Resource's largest (90 fields, 81 optional, two thirds `none`, Int magnitudes mostly one byte) at 1x, 10x and 100x, 1x being 7,696 rows; 1x goes through `canon build`, larger sizes through the build's writers. Each size is read by the generated Go, C++ (g++, clang++ at `-O2`) and TypeScript (node) readers and, at 1x and 10x, by the `types`-mode decoders of the same value's JSON text in the same run, CPU time, minimum of 5, on the fast cores of a machine that has two kinds (DECISIONS 797). It prints the machine, the load, sizes, CPU times, allocations and peak memory, and fails when: the binary file exceeds 0.10 of the JSON text; opening and reading every field takes more than 0.10 of the JSON parse's CPU (TypeScript: 0.10 of `parse<V>` and 0.5 of `JSON.parse` plus `decode<V>`); one row by id takes, in TypeScript, more than 5 ms at 1x or, at 100x, more than 1.5 times 100 opens at 1x plus one row at 1x (both sides warm, minimum of 5), and in C++ and Go, opening the file in memory plus one row takes more than 0.02 of the JSON parse; C++ or Go allocate more than 0.05 of the parse's allocations; peak memory grows more than 0.25 of the parse's growth (TypeScript 0.6); the rows alone (the head's ids and order not counted) keep more than 1.05 times what the same run's `types` decoder's rows keep (C++, Go), more than 0.75 (C++) or 0.5 (Go) of canon 0.4.0's bytes per row on the same table (constants measured once with the released 0.4.0 on a `types`-only variant of the bench project), or, in TypeScript, more than 0.5 of `JSON.parse` plus `decode<V>`, counting the file and the JSON text the JSON rows retain; 100x costs more than 12 times 10x in CPU or memory, or exceeds 3 GB; or `canon build` with `emit bin` costs more than 1.25 times the CPU or 1.10 times the peak memory of the same build with `emit json`, or the binary emit more than 1.5 times the JSON emit of the same values (D-BINBENCH). C's rows: DECISIONS 776's bounds as 792 amends them on this table. For every target, a time ratio past its bound has both sides measured again, up to three rounds (794). `bench-c-mem` also measures the C `data` reader.
- **C memory bench** (`make bench-c-mem`, part of `make bench`; a release gate, as the binary data bench is; DECISIONS 729). It exits 1 when any bound misses.
  - **CM-01 Fixture.** The binary data bench's generated table, shaped like the largest real one (642), at 1× and 10× rows (100× on request, reported, not gated: DECISIONS 766), under `emit c { mode: baked }` in a package of its own (whose type stamp objects, one byte per type, CODEGEN.md §8a.3 CS-04 rule 1, are in the bytes, as everything the object holds), compiled with gcc `-Os` on x86-64 and clang `--target=thumbv7em-none-eabi -mcpu=cortex-m4 -ffreestanding -Os`; **bytes** are the data object's `.rodata*` (`size -A`): the value's arrays, its id block, its lookup indexes, its pool and the package's enum tables, everything the object holds.
  - **CM-02 The packed lower bound** `LB`, computed by `benchkit` from the IR value with its own code, never from `clayout`'s record (so the generator cannot move its own bar). It counts the same content as the bytes, at its least:
    - every scalar column of every segment (CODEGEN.md §8a.2 CL-01 to CL-04's segments and columns, the id block's codes and every `@codes` enum's code table included, the latter as `⌈members·W(max code − min code)/8⌉` bytes): `⌈k·W(hi − lo)/8⌉` bytes, 0 when constant; a float column `4·k` when every present value is exactly a binary32 (`Float32`, or a `Float` whose every value converts to binary32 and back unchanged), else `8·k`;
    - per optional column, its presence: `min(⌈n/8⌉, ⌈k·W(n − 1)/8⌉)` (a bitmap or a list of present rows), each distinct pattern once per segment;
    - per list column `⌈n·W(total)/8⌉`;
    - strings: the raw bytes of the unique non-empty strings the object holds (values' strings, table keys, enum names and wires), once, with no terminator and no suffix sharing; and, per string cell, its offset into those bytes laid out sorted by bytes and its length, as two integer columns under the first item, with the cell's presence under the second;
    - nothing for lookup indexes (sorted key index, code index), rank directories, dictionaries' arrays, array tails, or stamp objects, which are the layout's overheads over the information (the stamp objects are one byte per type of the fixture's package, a handful against its bytes). No dictionary or suffix sharing is credited, so the layout may fall below `LB` where they pay.
  - **CM-03 The bound.** At each scale and on both targets, `bytes ≤ 1.15 × LB`. A first run above 1.15 is a spec gap, decided and logged; a run never raises the bound.
  - **CM-04 Zeros.** `.data` and `.bss` 0 B; no relocation section against the data object's data; a PIE linking the data object and the bench driver has as many `.rela.dyn` entries as the driver alone; no `.init_array`; 0 allocations (CODEGEN.md §8a.11 CT-09's wrap) while reading every field of every row.
  - **CM-05 Code** (1× only; code does not scale with rows). The mean size of the bench record's getters compiled out of line (`header: stable`) on x86-64 (gcc `-O2`) and on Cortex-M4 (clang `-Os`), and the size of its `Read`, are recorded. The bound, fixed from the first run (DECISIONS 766): a getter at most 201 B on x86-64 and 229 B on Cortex-M4 on average, `Read` at most 19,293 B and 19,077 B; a run never raises it.
  - **CM-06 Scale.** 10× costs at most 12 × 1× in bytes and in CPU (reading every field of every row through `Read`), DECISIONS 642's B7 in shape. The CPU of a getter, `Read` and a three-field scan are printed and not gated.
  - **CM-07 The `data` reader** (from 0.5.3; DECISIONS 776). The C binary runtime and the fixture's `data`-mode reader, at `-Os` on x86-64 and thumbv7em: `.data`, `.bss` and relocations 0, no undefined symbol outside CODEGEN.md §8a.12 CBR-13's set, and `.text` and `.rodata`, each apart, at most 1.25 × its figure the first run records in `benchkit`'s constants; a run never raises them. Apart, since the names of the bench table's unions are nine tenths of the reader's bytes and would hide its code. Unwind tables (`.eh_frame`, `.ARM.exidx`) are printed, not bounded: a compiler's option drops them.
- **Real binary data** (`make realdata-binary`; a release gate, opt-in like `realdata-compile`). On a scratch copy of the Sovereign tree with `RD_PATCH`, `BIN_PATCH` and `C_PATCH`, it builds with no new finding, checks that every `@text` output is unchanged, that `canon decode` of every binary data file equals the `emit json` file of the same value byte for byte, that the Go, C++, TypeScript and C readers read every row of every file as the reference decoder does and give its verdict on 100 mutants per file, and that the binary data bench's ratios hold on each value (D-REALBIN; DECISIONS 777).
- **Architecture it forces (NFR-02).** Package-level invalidation alone cannot re-check a
  7,000-entry package within the `Edit` target. From M4, `workspace` keeps: a per-file cache of parse and type-check
  results keyed by (file hash, hash of the package's declaration signatures); per-entry evaluation
  memoized by (entry source hash, hashes of the values it reads); record-check results memoized by
  value hash for checks that statically read no package value, a requirement met by replaying a
  check result while every value its run read keeps its fingerprint, which memoizes checks
  reading package values too (DECISIONS 261). The `value` store is designed for
  this from M1 (values addressable by (root, key) and hash-consed provenance). Incremental equals
  cold in everything observable: values, findings, steps and budget charges, provenance (EVL-07),
  identities (`check.Info` object identity included), invalid and written marks, bound arguments.

### 7.7 Fuzzing and generated programs

Native Go fuzz targets, run 10 minutes nightly each: the lexer and parser (no panic; every error
has a span), `Format` idempotence, `FormatJSONSource` idempotence, wire round trip
(`decode(encode(v)) == v`, the `@text` JSON form of WIRE.md §8.5 included, DECISIONS 308), path
`Parse`/`String` round trip, edit invariants (API.md M6), and the binary reference decoder (`FuzzBinDecode`: arbitrary bytes give a verdict, never a panic, and an accepted file re-encodes to its bytes from the value its decoding rebuilds; `FuzzBinMutate`: the same over structure-aware mutants with checksums recomputed; `FuzzBinRoundTrip`: an accepted file's JSON document is built, deterministic, and carries the value's `$schema`). The acceptance package's generated Go binary readers are fuzzed too (`FuzzOpenBinary`: no panic, and every getter returns after an accepted open). The shell quoting (`FuzzShQuote`, `gen/sh`): any string, quoted by SH-19 and sourced in bash, dash and busybox, reads back the same bytes and runs nothing; P1's two mutant quotings (`"…"` with `\"`, `'…'` unescaped) fail it on its seeds (DECISIONS 711). Rule B (`FuzzEnvQuote`, `ir`): a string the walk accepts is read back identically by `testkit/shell`'s reference reader and by node's `util.parseEnv`. The C target (DECISIONS 722, 723): `FuzzCLayout` (`gen/c/layout`): random columns of every kind round-trip through the chooser and the Go reference reader; `FuzzCIdent` (`ir`): identifier escaping is injective and never yields a keyword or a reserved name; `FuzzCStringLiteral` (`gen/c`): any bytes printed as a C literal (constants) read back as the same bytes, by a sampled compile-and-run oracle at `-std=c99` (trigraphs). They run 3 minutes each at `-parallel 4` in phase A of the release.
The edit fuzz (`make fuzz-edit`) fails when it never leaves its baseline or falls under its
throughput floor (§7.6): a fuzz run that does not fuzz is not a pass. The C++ reader's coverage-guided fuzz (`make fuzz-reader`) drives TestReaderMatchesV020's differential driver (v0.2.0's reader against this compiler's) with clang's libFuzzer under AddressSanitizer and UndefinedBehaviorSanitizer; it fails on a difference, a sanitizer report (in either reader), or a run that never leaves its seeds' coverage or falls under its execution floor, and it requires clang's libFuzzer: where a piece is missing the target fails, while the bare test skips. The generated C++ binary reader's coverage-guided fuzz (`make fuzz-bin-reader`) runs libFuzzer under AddressSanitizer and UndefinedBehaviorSanitizer on the acceptance package's reader, with fuzz-reader's judge, and `make fuzz-c-reader` does the same for the C reader; the corpora they and the Go fuzz targets grow are replayed through the binary differential. The other targets have no
such judge yet (DECISIONS 261).

A program generator in `internal/testkit` (M1.5, DECISIONS 200) drives six nightly property
suites, each under a memory cap:

1. **Rule mutation** of the examples: one operator per ERRORS.md rule; each mutant gets exactly
   the code its rule names.
2. **Grammar-driven generation with token mutations**: valid programs parse and survive a
   format-reparse unchanged; corrupted ones get a located finding, never a panic.
3. **Type-directed well-typed programs**: a clean `check` implies a successful `build`, the
   generated Go compiles, and its answers equal the evaluator's.
4. **Metamorphic variants**: renames, reordering, comments and whitespace change no finding and
   no output.
5. **Differential formulas**: random well-typed translated functions in the portable subset,
   inputs drawn at random besides the candidates, built for Go, C++ and TypeScript; every target's
   conformance file passes (g++ and clang++ at `-O2 -march=x86-64-v3`, each compiler's default
   contraction, Clang also `-ffp-contract=fast`; Go at `GOAMD64` v1 and v3; node). It gates every
   release: `make fuzz-formulas` must be clean on its three seeds (`FORMULAS_SEEDS`, by default 1,
   1000003 and 2000029: case i of seed s is case i+d of seed s−d, so nearby seeds would share
   cases), 2,000 cases each (DECISIONS 546).
6. **Binary data**: generated data-mode programs written with `emit bin` (`TestBinData`: `canon decode` of each file is `emit json`'s bytes; that the reference decoder re-encodes each file is `binwire`'s `TestCanonicalReencode` and `FuzzBinRoundTrip`) and their generated readers (`TestBinReaders`: on each file and on its deterministic mutants, the verdict of the Go, C++, TypeScript and C readers of every value equals the reference decoder's in the reader's mode (five readers with the reference, DECISIONS 775), TypeScript's per BINARY.md §6.4, with the reader's held set, BINARY.md §6.3; CONFORMANCE.md §9). It gates every release (`make fuzz-binary`).

A counterexample is shrunk and kept as a txtar case.

### 7.8 Target toolchains

Generated code is compiled and its tests run in CI: the current Go (in a temporary module);
GCC 9 and current, Clang 10 and current, MSVC 19.2x; nlohmann/json 3.9 and current (vendored under
`internal/testkit/third_party/`); TypeScript 5.0 and current with Node 20 and current. Every example's conformance files run in `make check` (CONFORMANCE §7.1). C++ is built
at each compiler's default contraction; the Float translations are also compiled at
`-O2 -march=x86-64-v3` with GCC and Clang (`-ffp-contract=fast` for Clang), scanned for fused
multiply-adds, and run where the CPU has FMA (CNF-03, CONFORMANCE.md §5).
The shell and env files are sourced by real shells and parsed by node's `util.parseEnv` (DECISIONS 711; `internal/testkit/shell`): bash 4.2 or
later, dash, busybox sh (optional) and node with `util.parseEnv` (Node 20.12 or 21.7 and later, §11). `make check`
sets `CANON_REQUIRE_SHELL=1` beside `CANON_REQUIRE_CXX` and `CANON_REQUIRE_TS`: a missing bash or dash, or a node
without `util.parseEnv`, fails the shell tests instead of skipping them, and a missing busybox does neither. CI
installs dash and busybox with apt. A C++ compiler that cannot build a trivial C++17 program with its row's flags is
dropped and logged, a failure under `CANON_REQUIRE_CXX`; on Windows, Git for Windows' bash, dash and busybox are no
reader hosts, a failure under `CANON_REQUIRE_SHELL`; a CI job without a require switch prints the rows it lost; a
sanitized row dropped is logged with the link's output; the binary verdicts, which compare the Go, C++ and TypeScript readers, skip whole without one of them, so the jobs that run them install and require all three; the C reader's rows, from 0.5.3, run where the C harness does and are dropped and logged elsewhere (DECISIONS 718, 741, 775).
Generated C is compiled with gcc and clang (`internal/testkit/cc`, DECISIONS 731) at `-std=c99` with CODEGEN.md §9's
warning promise and `-Werror`, the examples also at C11, C17 and C23, every header also as C++17 and C++20 from a C++
file; every `.gen.c` freestanding for `thumbv7em-none-eabi` (clang `-Os`) and, with `CANON_C_PORTABLE_BITS`, for the
big-endian `powerpc-linux-gnu` (compiled; the reader of binary files also linked by `ld.lld` and run, in
`internal/testkit/ppc`'s interpreter); the undefined-symbol rows of CODEGEN.md §8a.8 (CS-34) at `-O2` and
`-Os`. `make check` sets `CANON_REQUIRE_CC=1` beside `CANON_REQUIRE_CXX`: a missing gcc or clang fails the C tests
instead of skipping them; the freestanding and big-endian rows need clang's targets only, and a clang without them
skips those rows, a failure under the switch. C compiles share `cxx.Hold()`'s slots. MSVC is not run for C. The C harness serves Linux hosts: elsewhere it skips with a logged reason, failing only under `CANON_REQUIRE_CC`, and a CI job without the switch prints the rows it lost (`TestReportDroppedRows`, DECISIONS 718, 741).

### 7.9 Missing feature examples (ORG-03)

Before the module that implements each feature starts, QA makes sure a small example with goldens
exists under `examples/features/<name>/` (the directory names, DECISIONS 262):

| Example | Feature | Needed by | State |
|---|---|---|---|
| `retirement` | `retired` entries and `@codes` members, `E3502`, `.active()` | M1 | present |
| `matching` | value-level `match` on enums and variants, exhaustiveness | M1 | present |
| `codes` | `@codes` enums with `@json(codes)` | M2 | present |
| `embedded` | `embedded` mode in Go and TS | M2 | present |
| `lookup` | finite-input export fns (lookup tables), including a table-keyed parameter | M2 | present |
| `warns` | `expect … warns` and `fails name` | M2 | present |
| `csv`, `text` | `load.csv` with and without header, `load.text` | M3 | present |
| `dependent` | dependent types: enum, `Bool` and match-path discriminants, lists, baked Go literals, C++ data loader | M3 | present |
| `legacycpp` | `@cpp(struct, access)` with the hand-written header fixture `ProjectCmn.h` | M6 | present |
| `entries` | `entry` files, `@files`, entry order, entries of a keyed list; error-free, so duplicate keys are `internal/check` `E3101` (table) and `E3102` (keyed list) cases and `ErrKeyExists` refusals (DECISIONS 262) | M1 (build), M4 (edit) | present |
| `pairs` | `@json(pairs:)`: slots, gaps (`E7117`), fingerprint | M2 | covered by `examples/game/items`, `features/gotypes` and `internal/wire` `E7117_1` |
| `ts` | TS goldens for data mode and translated functions | M6 | present |
| `edits` | a project used only by edit tests: defaults, spread, layered values, JSON sources, dependent fields, variants | M4 | present |
| `tiers` | tiers in project.canon: a longer path placing a sub-package in an earlier tier, a downward import | v0.1.9 | present |
| `pkgchecks` | expect package: substitutions, derived values, a named package check, CHK-05; `expected/tests.txt` (§7.2) | v0.2 | present |
| `formulas` | v0.4's translated subset on an L-0148-shaped package: Float32 per operation, lookups over refined Ints (a real-exponent `pow` at build time), a keyed-list read by key, a record and an optional parameter, `match`, `var`, `bitAnd`, a Float template; its captured vectors equal `legacy/capture.cpp`'s output | v0.4 | present |
| `binary` | v0.5's binary data form: every type the encoding covers, a chunked keyed list of at least three chunks, a copy choosing its own mode, id-indexed access, generated hostile files each target refuses; `canon decode` of each binary golden is its `emit json` golden byte for byte, and the Go, C++, TypeScript and C readers read every row as the reference decoder does | v0.5 | present |

---

## 8. Command behaviours

This section fixes what CLI.md leaves to the implementation. Language semantics are elsewhere.

### 8.1 Output formats (CLI-03)

Text formats are the CLI.md samples, frozen as goldens (§7.1). Findings use the text form of
API.md §4.4 (DIAG-03, rules F9–F15): the header `<severity>[<CODE>]`, two spaces, the location
`file:line:col`; detail lines indented two spaces (the path and message, the layer, one
`expected by` line per related location, the stack); a blank line between findings; then the
summary. Colour only when `--color` allows it; `NO_COLOR` is respected.

With `--format json`, every command prints one JSON object per line (JSON Lines), with keys in the
order shown, and ends with one `summary` object:

| Command | Lines |
|---|---|
| `check`, `lock check` | one finding per line (API.md F5), then `{"summary":{"errors":2,"warnings":5,"packages":3,"ms":1400,"truncated":[…]}}` |
| `build` | findings, then `{"output":{"path":…,"target":"go","package":…,"status":"written","sha256":…}}` per output, `unchanged` ones included, `{"lock":{"package":…,"file":…,"line":…}}` per appended line, then check's summary (`truncated` kept) followed by `"written"` and `"stale"`, the outputs and locks changed or, under `--check`, that would change; with `-q`, only the error findings and the summary (CLI.md §3.4) |
| `test` | `{"test":{"package":…,"name":…,"file":…,"line":…,"status":"pass"\|"fail","failures":[{"file","line","col","expect","expected","got","findings":[…]}]}}` per test, then `{"summary":{"passed":12,"failed":1,"ms":300}}` |
| `explain` | `{"explain":{"path":…,"type":…,"text":…,"value":<wire JSON>,"origin":{…},"parts":[…]}}` (parts recursive to `--depth`) |
| `decode` | on success `{"decode":{"file":…,"schema":…,"package":…,"value":…,"document":{…}}}` (`document` compacted), no summary; otherwise findings and check's summary |
| `refs` | `{"ref":{"kind":…,"package":…,"path":…,"file":…,"line":…,"col":…}}` per ref (`path` omitted for `code`, `view`, `check` and `layer` refs, which have none), then `{"summary":{"target":…,"count":14}}` |
| `graph` | `{"node":{"id":…,"kind":…,"package":…,"type":…,"retired":true,"file":…,"line":…,"col":…}}` per node, then `{"edge":{"from":…,"path":…,"pattern":…,"to":…,"kind":…,"computed":true,"file":…,"line":…,"col":…}}` per edge (`retired`, `computed` only when true), then `{"summary":{"nodes":…,"edges":…,"groups":…}}` (CLI.md §3.18) |
| `lint` (always) | with `--fix`, first `{"fix":{"code","file","line","col","request":{…}}}` per fix in finding order; then one finding per line (API.md F5); then the summary line in `check`'s form, counting the lint's own findings |
| `fmt` | in every mode: findings, then `{"file":…,"formatted":false}` per unformatted file (with `"diff":…` under `--diff`), then `{"summary":{"files":n,"unformatted":k}}` |
| `i18n status` | `{"i18n":{"package":…,"lang":…,"translated":…,"missing":…,"unknown":…}}` per pair |
| `version` | `{"version":{"compiler":…,"languages":[…],"fingerprint":"canon-fp v2","binary":"canon-bin/1","viewModel":"canon-vm/1","lock":"canon.lock v1","commit":…}}` |
| `convert` | `{"convert":{"written":[…],"adopted":[…],"delete":[…]}}` |
| `--watch` (check, build) | per cycle: `{"cycle":{"revision":…,"files":[…],"packages":[…]}}`, then each finding that appeared with `"change":"added"` and each that disappeared with `"change":"removed"` (`change` the last key), then, for `build`, the outputs and locks as the one-shot build prints them, then the summary; outputs that did not settle: a `cycle` line with `"settled":false`, then the last build's summary |

- In text mode, `--watch` prints per cycle a header `-- <n> files changed, <m> packages re-checked`
  (the count is not made singular: `1 files`), the findings that appeared, one line
  `fixed: <severity>[<CODE>]  <file:line:col>` per finding that disappeared, and the summary.
  Findings are matched between cycles by (code, file, path, message).
- A watched re-check that fails (an error value, not findings) is a cycle too: its failure's
  findings shown as added. It proves nothing about the findings before it: the state it leaves is
  the last good state's findings plus the failure's, so the repair reports the failure's findings
  removed and re-adds nothing that did not change. `cycle.revision` is the revision of the result
  shown (a build's, after its writes).
- A rebuild caused only by the previous build's own writes runs at most once in a row (chained
  loads settle); if it changes outputs again, the watch prints that outputs did not settle and
  waits for an outside change, so a self-feeding project cannot spin.
- `ms` and durations are the only non-deterministic fields; golden tests replace them.

### 8.2 `canon infer` (dropped)

Not part of v0.1 (DECISIONS 188).

### 8.3 `canon convert` (CLI-02)

`canon convert <value> [--layout tpl] [--adopt] [--dry-run]`:

1. The value must be read by `load` or `load.dir` of JSON or CSV files and have a declared type;
   `load.defines`, `load.text` and computed values are usage errors (exit 2).
2. The value must already be written by the package's `emit json`, so the runtime reads an
   emitted data file through a generated loader, not the source files; otherwise exit 2 with that
   explanation. This replaces CLI.md §3.10 step 4: WIRE.md §8.1 has no `bare` option (GEN-06), so an
   emitted file never has the legacy shape a hand-written loader expects, and a runtime must move
   to a generated loader (`data` mode, or `types`-mode `Decode` of the emitted value) before its
   domain is converted.
3. **Printing.** A table or keyed list becomes one `entry` per element (keyed lists are allowed,
   the key field is omitted: `entry potions.II_POT_HEAL_L { … }`), placed by `--layout`, else the
   `@files` template, else `<value>/<key>.canon`; the `@files` annotation is added to the `let`
   with the template used. Any other value becomes a literal replacing the `load(…)` expression.
   Printing follows API.md §9.3: contextual names, canonical literals, fields equal to their
   defaults omitted.
4. The `load(…)` of a table or keyed list becomes `{}` or `[]`.
5. **Adoption.** With `--adopt`, for a single-file `load`, the package's `emit json` for the value
   is changed to write to the path of the converted source file (file mode; if that `emit json`
   writes several values, `--adopt` is a usage error). After conversion the build writes the data
   file there and **adopts** it: it prints `adopting <path>` and overwrites a file without the
   GENERATED marker, which only `--adopt` allows (GEN-05, CODEGEN.md §2.4). Deployment paths stay
   the same.
6. **Proof.** The project is built before and after in memory. The proof passes when (a) the
   evaluated values are equal (TYPES.md §7.5 equality, plus entry order and retired flags), and
   (b) every emitted output is byte-identical, except the view model's `values.*.sources`,
   `usage`, and finding locations. (`usage` counts fields present in the source (VM-06); omitting
   fields equal to their defaults changes it by design.) If the proof fails, nothing is written and
   the differences are printed as a unified diff of the canonical JSON of the differing values.
7. On success, `convert` writes the new files atomically (API.md §10.3), leaves the JSON sources in
   place (except an adopted file, which now holds the emitted data), and prints `git rm` commands
   for the others. `--dry-run` prints what would be written.

### 8.4 `canon lsp` (CLI-04)

- **Transport.** LSP 3.17 over stdio. One `api.Project` per `project.canon` found above an opened
  file, held while one of its files is open and released, its findings cleared, when the last
  one closes; after a quiet pass the server returns freed memory to the system once (DECISIONS
  368). Files outside any project get syntax diagnostics only.
- **Positions.** LSP positions are UTF-16 code units; conversion is done in `lsp` only, from the
  1-based UTF-8 byte columns of findings.
- **Sync.** Full-document sync; each change is an overlay (API.md §3.4). Diagnostics are recomputed
  for the affected packages 150 ms after the last change and published for every file with
  findings, including loaded JSON, CSV and header files that are not open; files that no longer
  have findings get an empty list. A `workspace/didChangeWatchedFiles` notification marks each file it names to be read again at the next pass whatever its stamp (API.md S1).
- **Features**, per CLI.md §4:
  - **hover:** canonical type text, doc comment, default, and for a let, const or table entry its
    canonical text truncated to 20 lines and 4,096 bytes, a cut ending with a `…` line.
  - **definition:** declarations; from a `ref` value to the entry, including into JSON and from a
    position inside a JSON buffer; a ref stated once and evaluated per instance (a field default
    in a field's collection) answers every instance's entry; a value a layer replaced is still
    found, as `Refs` finds it (DECISIONS 285).
  - **references:** `Refs`: entries, keyed elements and enum members (API.md R7). References of
    Canon names come with `canon rename`'s name index (A2). With `includeDeclaration`, the entry's own location comes
    first. References start from a ref key naming the target, or a ref in a JSON buffer. In a `*.layer.canon` file, hover shows
    the base value, labelled as such.
  - **formatting:** `Format`.
  - **Roots.** Each project is opened with no `Options.Roots`; `project.local.canon` places its
    roots (SPEC §3.1). An open buffer of it counts like the file, and it is parsed as a project
    file (GRAMMAR.md §7.2), never as a source.
  - Completion, code actions and rename are not offered (DECISIONS 274). The rename of a Canon
    name is `canon rename` (CLI.md §3.16, API.md §8.9, DECISIONS 275).
- **Highlighting.** A hand-written TextMate grammar (`editors/vscode/syntaxes/canon.tmLanguage.json`),
  tested against every example with a snapshot of scopes.
- **Extension.** `editors/vscode` starts `canon lsp` (no extra argument) and watches
  `**/*.{canon,json,csv,h,txt}` in the workspace folders for `workspace/didChangeWatchedFiles`. Files
  read under another extension (`format:`), assets, and roots outside the workspace are not watched:
  their changes show after the next edit of a buffer (DECISIONS 274).

### 8.5 Other command behaviour

- **Exit codes.** CLI.md §2.5, and API errors map as API.md §15 says. An interrupt (SIGINT,
  SIGTERM) cancels the context, finishes or rolls back any write, and exits with 130.
- **`--root <name>=<dir>`** (repeatable) sets `Options.Roots` (API.md §2.1).
- **Cache.** `.canon/cache/` holds, keyed by the build manifest hash (LOD-11), the findings of
  `check` and the output hashes of `build`, each with the read set its run consulted (every file with its SHA-256, every stat and listing); an entry is reused only after every one of those reads is repeated and every file re-hashed, and a read it did not record makes it a miss. No stat (size, modification or change time, file identity) stands in for a hash (DECISIONS 374). The cache is parked until v0.3's scale bench (Louis, 2026-10-31); its ADR decides the rest (log-2026-10-14, "On-disk cache"). The format has a version in its first line; another version is
  ignored and rebuilt. Deleting the directory is always safe.
- **`canon build`** prints, after the summary, the changed outputs grouped by target, one per line,
  in byte order, then the locks that gained lines; under `--check` each is prefixed `stale `;
  unchanged outputs are listed only in the JSON form (CLI.md §3.4, DECISIONS 201).
- **`canon version`** prints three lines: `canon <compiler version> (<commit>)`, `language 0.2`,
  `formats canon-fp v2, canon-bin/1, canon-vm/1, canon.lock v1`.

---

## 9. Versioning (NFR-03)

| What | Version | Rule |
|---|---|---|
| language | `MAJOR.MINOR` in `project.canon` (`canon: "0.2"`) | A compiler lists the versions it reads and refuses every other with `E1001`: `retired` for a version whose meaning changed, else `newer` (SPEC §3.1). While the major is 0, each minor may break the previous one and a compiler supports only the minors it lists (compiler 0.4: 0.2 only, DECISIONS 568). |
| compiler | semver `0.x.y` | Printed by `canon version`. A new language minor is a new compiler minor. |
| fingerprint | `canon-fp v2` (FINGERPRINT.md) | Changing the algorithm is a new compiler major, or a new minor while the major is 0 (compiler 0.5: `canon-fp v2`, DECISIONS 621). |
| binary data | `canon-bin/N`, the u32 at offset 8 of every `<value>.cbin` (BINARY.md §10); now `canon-bin/1` | A change to the bytes of an unchanged shape bumps `N`; a compiler writes one version and its readers refuse every other, before the schema. |
| view model | `canon-vm/N` in `$schema` | A breaking change bumps `N`; the studio refuses a version it does not know. |
| lock | `# canon.lock v1` header (LOCK.md) | A new format is read by the next compiler and rewritten by `build`. |
| runtime helpers | C++ `namespace canon { inline namespace rt_v1_<stamp> }` (CODEGEN.md §7.4); C `canon_c.h` guarded `CANON_C_V1` and stamped `CANON_C_V1_<stamp>` (CODEGEN.md §8a.8, CS-33), and `canon_c_bin.h` guarded `CANON_C_BIN_V1` and stamped, `canon_c_bin.c` refusing a header of another stamp, their external names ending in that stamp (§8a.12, CBR-12); Go `rt` package with `const Version = 1`; TS header comment | Any change to the C++ runtime's text changes its stamp; two stamps link into one binary and never meet in one translation unit; a change to the guards or the check is `rt_v2`. Any change to `canon_c.h`'s text changes its stamp, and a copy of another stamp already included stops the compile (DECISIONS 727); any change to its text or to that of `canon_c_bin.h` or `canon_c_bin.c` changes the binary runtime's one stamp, with the same check (773). |
| cache | first line of each cache file | Unknown versions are ignored. |
| Go API (`api`) | module semver | No compatibility promise before 1.0 (API.md §1.2). |

---

## 10. Platforms (NFR-04)

- `canon` runs on Linux, macOS and Windows, on amd64 and arm64. It is built with `CGO_ENABLED=0`
  and `-trimpath`, so the binary does not contain the build machine's paths.
- Every path the compiler prints or writes into an output uses `/`. Paths in Canon sources use `/`;
  a `\` in a `load` or `emit` path is `E7001`.
- Every file the compiler writes uses `\n` and ends with one `\n`, except binary data files (WIRE.md §8.6), which are bytes and which repositories mark `binary` in `.gitattributes`. Consumer repositories mark
  generated files `eol=lf` in `.gitattributes`, otherwise `build --check` sees CRLF checkouts as
  stale; `canon build` warns once when it reads an output with `\r\n`.
- Sources with `\r\n` are accepted and normalized (SPEC §2.1). `canon fmt` rewrites them with `\n`.
- Path order is the byte order of `/`-separated root-relative paths, on every platform.
- Names are matched case-sensitively everywhere (packages, entry files, globs, assets), including
  on case-insensitive file systems: existence checks compare against directory listings, never
  against a successful `Stat` (TYP-21, DECISIONS 19).
- Windows: paths longer than 260 characters are handled with the `\\?\` prefix inside the OS FS
  implementation; file replacement uses `MoveFileEx` semantics through `os.Rename`.

---

## 11. Libraries

Every third-party dependency is listed here. Adding one needs an update of this table.

| Need | Choice | Why |
|---|---|---|
| parser | **hand-written** recursive descent, with a Pratt parser for expressions | The grammar is context-sensitive in ways generator libraries handle badly: regex vs division by the previous token (LEX-01), interpolation lexer modes (LEX-02), newlines decided by the innermost bracket and the previous token (GRM-02, GRM-03), no typed literal in `if`/`match`/`when` headers (GRM-01), keywords usable as names in some positions (LEX-08). The formatter and the edit API need a lossless tree with trivia (§4.1) and the language server needs error recovery. participle builds an AST from struct tags, drops trivia, and recovers poorly; tree-sitter needs cgo. A tree-sitter grammar may still be written from GRAMMAR.md for editors, as a separate artifact. |
| CLI | standard `flag` (DECISIONS 139) | no third-party dependency; Louis ruled out cobra (2026-09-24). |
| JSON with positions | `github.com/go-json-experiment/json` (`jsontext`) | Token-level decoder with `InputOffset()` for spans and `StackPointer()` for RFC 6901 pointers, rejects duplicate names by default (LOD-02 `E7104`), raw number tokens for exact parsing. It is the upstream of Go's experimental `encoding/json/v2`; switch to the standard library when it is no longer behind `GOEXPERIMENT`. |
| JSON number and float text | standard library (`strconv`, `math/big`) | Floats are formatted as ECMAScript `Number::toString` (WIR-01, STD-06) on top of `strconv.FormatFloat(f, 'e', -1, bits)`; exact decimal parsing uses `math/big`. |
| globs | `github.com/bmatcuk/doublestar/v4` | `**` semantics of LOD-05; ordering is done by the compiler. |
| file watching | `github.com/fsnotify/fsnotify` | Cross-platform; directories are watched one by one (it is not recursive), which the benchmark's ~20 directories allow. |
| diffs (`fmt --diff`, convert) | `github.com/aymanbagabas/go-udiff` | Unified diffs; an exported copy of `golang.org/x/tools/internal/diff`. |
| multi-file test cases | `golang.org/x/tools/txtar` | Standard format for Go test archives. |
| VS Code LSP client (npm, `editors/vscode` only) | `vscode-languageclient` ^9 | The official client that starts `canon lsp` over stdio; not part of the Go module (Louis, 2026-10-02). |
| TypeScript conformance toolchain (npm, tests and CI only) | `typescript` 5.0 and current | `tsc --strict --noEmit` over the TS goldens (§6 M6); a test toolchain like `g++`, never imported by the compiler (DECISIONS 277). |
| shells and env readers (tests only) | bash ≥ 4.2, dash, busybox sh; node's `util.parseEnv` (Node ≥ 20.12 or 21.7, where it exists; it read rule B's 310 probe values as the measured readers do, ADR-0029 §5.1) | test toolchains like `g++` and `typescript`, never imported by the compiler (DECISIONS 277, 711); test-only toolchains are the orchestrator's call (Louis, 2026-12-15) |
| VS Code packaging (npm dev, `editors/vscode` only) | `@vscode/vsce` ^3 | Builds the `.vsix`. Highlighting is tested by the pure-Go TextMate engine in `internal/testkit/vscodegrammar`, not by `vscode-textmate` (Louis, 2026-10-02). |
| test comparisons | `github.com/google/go-cmp` | Readable diffs of results. |
| terminal detection | `golang.org/x/term` | `--color auto`. |
| regex | standard `regexp` (RE2) | SPEC §2.5; search semantics (STD-03). |
| CSV | standard `encoding/csv` | RFC 4180 (LOD-06). |
| hashing | standard `crypto/sha256` | fingerprints, revisions, manifest. |
| C++ JSON in generated code and tests | nlohmann/json ≥ 3.9 (vendored for tests) | SPEC §15.3. |
| C toolchains (tests only) | gcc and clang (CODEGEN.md §9's floors; clang's freestanding `thumbv7em-none-eabi`, `i386`, `powerpc` and x86-64 targets for the freestanding and big-endian rows), and LLVM's linker `ld.lld` (package `lld`) for the powerpc programs the tests run | test toolchains like `g++`, never imported by the compiler (DECISIONS 277, 731); accepted by Louis, 2026-12-15 |
| C++ and C reader fuzz (tests only) | clang's libFuzzer (`-fsanitize=fuzzer`), from clang's compiler-rt | A test toolchain feature like the sanitizers, never a module dependency; required by `make fuzz-reader`, `make fuzz-bin-reader` and `make fuzz-c-reader`, release steps (a missing piece fails it), and skipped by a bare `go test` where absent (ADR-0027 §15.2). |

---

## 12. Code doctrine

DECISIONS 25. The compiler's own Go code follows the fleet's code doctrine
(`sovcommon/tools/sovaudit`, `fleet/DOCTRINE-code.md`), in the version customised for this
repository: [tools/audit/DOCTRINE-code.md](../tools/audit/DOCTRINE-code.md), with every rule, its
mode and its reason in [tools/audit/rules.md](../tools/audit/rules.md). Those two files are the
authority on the rules; this section says how the compiler applies them.

### 12.1 The auditor

- `tools/audit/` is the project's own copy of sovaudit (`canon audit`), a separate Go module
  (`github.com/fantasim/canonlang/tools/audit`) that the compiler never imports
  ([tools/audit/README.md](../tools/audit/README.md)). It is customised for a standalone compiler
  repository: the fleet-only lanes are gone (comparisons with sovcommon and other services, the
  Svelte and front-end rules, the meta/ census), "sovcommon first" became "standard library
  first", and generated goldens and test data are not judged (`examples/**/expected/`,
  `examples/_fixtures/`, `testdata/`, files marked `// Code generated … DO NOT EDIT.` or named
  `*.gen.go`).
- Because it is its own module, it runs from its directory:
  `cd tools/audit && go run . check --repo ../..` (the gate) and
  `cd tools/audit && go run . audit --repo ../..` (the census, `make audit`). DECISIONS 25 writes
  the gate `go run ./tools/audit check`; the Makefile is the reference form.
- The linters the stock lane needs (golangci-lint, deadcode) are pinned in
  `tools/audit/toolchain/` and configured there. The compiler has no separate golangci-lint
  configuration, and §11's library table does not list them: they are not compiler
  dependencies.

### 12.2 `make check`

The one gate, the same for every contributor (the repository is public) and in CI. The
[Makefile](../Makefile) runs format and vet first; then the tests (3) with the goldens (4), the generated
sources (5) and the audit tool's own check (6) beside them, `CHECK_JOBS` at once (4, or one after the other on
fewer than 8 CPUs or with a make older than 4.0); then, alone, the stress test (`stress-short`) and the audit of
the repository (6). A step that fails stops those not started yet, is named, and fails the gate.

Each target first prints `== <target> <UTC time>` (DECISIONS 677); those that run side by side print when they end.

1. **format**: `gofmt -l` prints nothing for the hand-written Go files;
2. **vet**: `go vet ./...`;
3. **tests**: `go test -timeout 60m ./...`, one invocation, so packages run in parallel (CI adds `-race`; DECISIONS 677);
4. **goldens**: each golden Go module under `examples/**/expected/` is vetted and tested in a
   temporary copy, with its smoke test from `internal/testkit/golden/testdata/smoke/<example>/`
   (DECISIONS 201);
   every `expected/MANIFEST` line names a golden that exists; and the goldens are diff-clean:
   every example rebuilt by the compiler writes exactly its `expected/` files (§7.1; the rebuild
   is wired when the compiler can build, M1);
5. **diagnostics**: `internal/diag/codes.go` equals what `diaggen` generates from
   `spec/ERRORS.md`, and the runtime helper texts use only the pairs of ERRORS.md §1.6 (target
   `diag-check`, from M0, when `internal/diag` exists); `api/vm/vm.gen.go` equals what
   `api/vm/internal/vmgen` generates from `spec/viewmodel.schema.json` (target `vm-check`, M3);
6. **audit**: the auditor checks its own code against its own baseline, then the repository:
   `cd tools/audit && go run . check --repo ../..`, which fails on any finding of an `enforce`
   rule and on any `ratchet` finding that is new or grew against the baseline (§12.3).

### 12.3 The ratchet baseline

- `.sovaudit/baseline.tsv` records the findings that existed when it was taken; `.sovaudit/state.tsv`
  holds this repository's rule modes; `.sovaudit/root-allow.txt` its intentional root entries.
- Only `make audit-tighten` (`baseline --tighten`) writes the baseline, and it only shrinks; the
  `baseline-guard` rule fails a baseline or state loosened against the base revision.
- One finding is silenced only by `// sovaudit:ignore <rule> -- <reason>`, and every ignore is
  counted (`ignore-count` only goes down).

### 12.4 What every package does

- **Size.** Functions ≤ 60 lines, ≤ 5 parameters, ≤ 3 results, nesting ≤ 3; files ≤ 500 lines.
  Past a limit, split by concern; never raise the limit.
- **Constants.** No literal twice and no bare number but 0 and 1; constants live in
  `<pkg>/constants.go`. Diagnostic codes and their message templates live only in
  `spec/ERRORS.md` and the `internal/diag/codes.go` generated from it (`diag.E3501`, §4.4), so no
  code string or message text appears in any other file. The
  numbers the documents fix are named constants of the package that enforces them: the call-depth
  limit 10 000 and the default budget (`eval`), the 8 192 lookup cells (`types`) and the 1 000 000 steps per
  conformance vector (`conform`), the width 100 (`format`), the 20 digits of a format spec
  (`syntax`), the 512 JSON nesting levels (`jsonsrc`).
- **Errors.** Sentinels in `<pkg>/errors.go`, wrapped with `%w`, compared with `errors.Is`. The
  API's sentinels and error types (API.md §15) are `api/errors.go`.
- **Surface.** Nothing exported that only its own package uses (an Example test counts as a user);
  no dead code, commented-out code or TODO: work is tracked outside the code.
- **Comments.** At most 3 lines, saying why; no file header outside `doc.go`. A rule of a
  companion document is cited, never narrated: `// GRAMMAR.md §3.1`, `// API.md E14`,
  `// decision 25`.
- **Every package** has a `doc.go` holding its package comment, and an `example_test.go` with at
  least one `Example…` function that runs.
- **Standard library first**, then code already in this repository; §11 lists every third-party
  dependency.

The module layout keeps packages inside the limits; each owner plans files per construct in M0:

| Package | Files |
|---|---|
| `syntax` | the lexer by token family (`lexer.go` modes, `lexer_string.go` strings and interpolation, `lexer_number.go` numbers, durations and regexes), `separate.go` (the separator pass, GRAMMAR.md §3), the parser by construct (`parse_file.go`, `parse_decl.go`, `parse_annotation.go`, `parse_type.go`, `parse_expr.go`, `parse_stmt.go`, `parse_view.go`, `parse_project.go`), `recover.go`, and the AST by node group (`ast_decl.go`, `ast_type.go`, `ast_expr.go`, `ast_stmt.go`, `ast_view.go`) |
| `check` | one file per concern: scopes and resolution, contextual names, brace-literal classification, expressions by operator family, calls, flow narrowing, refs, dependent types, views, translations, layers |
| `eval`, `eval/std` | the interpreter by construct; the stdlib by receiver (`seq.go`, `keyed.go`, `map.go`, `string.go`, `math.go`, `graph.go`, `sort.go`) and `format.go` (canonical text, format specs) |
| `wire` | decoding by kind (`decode_scalar.go`, `decode_record.go`, `decode_variant.go`, `decode_pairs.go`), `encode.go`, `float.go` (ECMAScript number text) |
| `binwire` | `constants.go`, `errors.go`, `prim.go` (varints, bit sets, CRC-32C), `plan.go`, the encoder by construct (`encode.go`, `record.go`, `collections.go`, `refs.go`, `member.go`, `fns.go`, `file.go`), `limits.go`, `marker.go`, `head.go` (`HeadSchema`), the checked decoder (`decode.go`, `decode_head.go`, `decode_chunk.go`, `decode_value.go`), `refusal.go`, `site.go`, `verdict.go`, `dump.go` (`DumpValue`, `DumpNode`), `document.go`, `listing.go` (BINARY.md; ADR-0028 §3, §9) |
| `gen/sh` | `constants.go`, `errors.go`, `gen.go` (`Generate`, `Paths`, the header lines), `flatten.go` (SH-07-SH-12 over the plan's `Outer`/`Inner`, the scalar texts, the defect checks), `quote.go` (SH-19), `FuzzShQuote` beside it |
| `gen/c`, `gen/c/layout`, `gen/c/runtime` | `gen/c`: one file per construct of CODEGEN.md §8a, the C text written from `text/*.txt` templates, data and not Go (DECISIONS 26); `gen/c/layout`: segments and columns (CL-01-CL-04), the chooser (CL-05-CL-10), the bit writer and typed arrays (CL-11-CL-13), the pool (CL-15, CL-16), lookups and id tables (CL-17-CL-19), the layout record (CL-22), the Go reference reader and `FuzzCLayout` beside it; `gen/c/runtime`: `canon_c.h.txt`, `canon_c_bin.h.txt` and `canon_c_bin.c.txt`, embedded with `//go:embed` and written without their `.txt`, their stamps and the keyword sets (DECISIONS 415, 727, 773). Each holds its `constants.go` under DECISIONS 678's rules from its first file |
| `gen/go`, `gen/cpp`, `gen/ts` | one file per construct of CODEGEN.md §5. The runtime helper texts are **data, not Go**: `runtime/rt.go.txt`, `runtime/canon_runtime.h.txt`, `runtime/canon_runtime_json.h.txt`, `runtime/canon_runtime.ts.txt`, embedded with `//go:embed` and written out under their real names (`rt/rt.go`, …). No `.go` file of the compiler module holds them, so `go vet`, `go build` and the auditor never see them and no exemption exists (DECISIONS 26); the goldens pin their bytes, and `diag-check` their (code, text) pairs (ERRORS.md §1.6) |
| `api` | `doc.go` (the package comment), `project.go` (kept as `canon.go` until the documents linking it are next edited, DECISIONS 68: options, FS, project, open and close, packages, revisions, overlays), `findings.go`, `value.go`, `graph.go` (API.md §5.6), `ops.go`, `edit.go`, `evaluate.go`, `watch.go`, `build.go` (build and test, and the helpers `Format`, `FormatJSONSource` and `Version` of API.md §14), `errors.go`, `constants.go` (the enum types with their values, DECISIONS 69, and the unexported texts), `example_test.go` and the `example_<concern>_test.go` files beside it: the frozen contract `api/canon.go` (a single file of over a thousand lines; its package comment is already in `api/doc.go`) is split this way in M0, with no API change but one: the sentinel `ErrSyntax` that `*SyntaxError` wraps (API.md §15) is added to `api/errors.go`. The split lands with the example test and the first `cmd/canon` path that reaches the API, which use `ErrSyntax` and the stubs: added earlier, the sentinel alone would be an exported name no other package uses, and a test alone would make the auditor's `deadcode -test` report every stub unreachable |

### 12.5 Agent docs

Of the fleet doctrine's rules on agent docs (its rule 7), these apply to this repository:
`CLAUDE.md` at most 80 lines, and so is any `.claude/` rule or agent file. The project's auditor
has no meta lane (DECISIONS 25), so review keeps these caps. `meta/` holds the working state
(`meta/state.md`, capped at 80 lines like `CLAUDE.md`), the plan, the handoffs to Louis and the
orchestrator's decision logs (`meta/decisions/log-<date>.md`). Language and direction decisions
are recorded in `DECISIONS.md`, one short entry each; a technical call the orchestrator makes
where the spec is silent goes to the decision log (DECISIONS 207). The normative documents (SPEC.md,
CLI.md, `spec/*.md`, DECISIONS.md) are not agent docs and have no cap; like every Markdown file,
they are checked for dead links (the `dead-link` rule).

---

## 13. Open issues

1. **Converting a domain whose runtime has a hand-written loader.** WIRE.md has no `bare` option
   (GEN-06), so §8.3 requires the runtime to use a generated loader before its domain is
   converted; CLI.md §3.10 states it. Each domain's migration plan must schedule that loader
   change first.
2. **Real-data fixtures.** The fixture extractor needs read access to the real `Resource/` tree;
   the extracted subset should be reviewed for anything that must not be committed.
3. **Overlay imports.** DECISIONS 8 also mentions importing help texts from the studio overlays
   (`resourcestudio/internal/overlay/modules/*.json`); with `infer` dropped (DECISIONS 188), the
   agent writing a domain's first type reads them directly.
4. **Reference machine.** Settled (DECISIONS 261): Louis's local machine, the gate an opt-in make
   target there; a CI runner only reports.
5. **Legacy data that `@json(pairs:)` refuses.** In the real `propItem.json` (6,944 items), 6 items
   leave a gap between filled slots and 118 fill only one key of a slot (123 items in all); both
   are `E7117` (WIRE.md §5.14). Its `defaults` block also writes `"="` ("not set") in every slot.
   A one-off script fixes both (and turns `"="` slots into absent keys) before `game.items` reads
   the file (DECISIONS 13).
6. **`@json(pairs:)` on legacy structs.** A list of records cannot map onto a legacy C++ struct
   yet (`E8109`, CODEGEN.md §7.8.1), so `ItemProp`'s `dwDestParam[6]` and `nAdjParamVal[6]` need a
   mapping rule before `game.items` targets `@cpp(struct: "ItemProp")`.

## Addendum: DECISIONS 26 and 27 (binding)

- **M0 audit work.** Before any compiler package lands, tools/audit gains these rules:
  - `diag-message-inline`: a diagnostic message outside `internal/diag` is an enforce finding;
  - `diag-code-untested`: a catalogued code with no test that produces it is a ratchet finding
    from M0, with a target of zero at v0.1;
  - `ignore-count`: the ignore count is ratcheted and may not grow;
  - rule thresholds move from Go constants into one data file that the tool reads
    (`tools/audit/thresholds.tsv`).
- **Generated diagnostics.** `internal/diag/codes.go` is generated from spec/ERRORS.md by
  `internal/diag/cmd/diaggen`, whose contract is ERRORS.md §2, and `make check` diff-checks it
  (§4.4, §12.2 step 5).
- **Parser construction.** Dispatch over token and node kinds is table-driven. There are no
  size-limit exemptions: a function that would exceed a limit is split.
