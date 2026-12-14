# P1: a `bash` target and an `env` target for Canon 0.5.1 — design from evidence

Research pass P1 for the 0.5.1 ADR. Read-only on the repository snapshot
`/home/louis/Desktop/Sovereign/services/configlang/.claude/worktrees/adr-v05x-c-sh` (`main` at 17c66806);
everything written lives in `/var/tmp/canon-05x-plan/P1/`. Every number below names the command that produced
it (§11). CPU is user+sys seconds and memory is max RSS from `/usr/bin/time`, all under `nice -n 19`, at most
two jobs at once, on a shared machine (load average 9–11 during the run): treat CPU figures as ±20%.

## 0. Summary of the proposal

- **Two targets, one package.** `emit bash { out: "<file>.sh", values: [...], prefix: "..." }` and
  `emit env { out: "<file>.env", values: [...], prefix: "..." }`. One file per emit copy, one emit of each per
  package (`E8002` `once`), copies through an `out` list, no mode. Code in one new package `internal/gen/sh`
  (package `shgen`); stage-E rules in `internal/ir`; the rules in a new companion document `spec/SHELL.md`.
- **What is written.** Every public `const` and `let` of the package (the `values` option may now name a
  `const` for these two targets): the consts, then the lets, each in declaration order, or `values`' order. A data emitter only: no types, no functions, no
  `$fns`, no decoder, no runtime, nothing to `eval`.
- **Shapes.** `env`: scalars and records of scalars, flattened (`NAME_FIELD=value`). `bash`: the same, plus
  **one** collection level: a list of scalars is an indexed array, a map of scalars an associative array, a
  table / keyed list / map of records one associative array per leaf field keyed by the entry key plus
  `<NAME>_KEYS` (entry order) and, for a table, `<NAME>_RETIRED`; a list of records one indexed array per leaf
  plus `<NAME>_LEN`. Variants, a collection inside a collection element, and any collection in `env` are refused
  at stage E (a type-level finding). Names are a function of the type, never of the data.
- **Scalars.** `Bool` `true`/`false`; integers in decimal (refused outside signed 64-bit, measured: bash
  arithmetic wraps and `[ -gt ]` errors); `Float`/`Float32` in WIRE.md §7.2's form; `Duration` integer
  milliseconds; enum its wire value; ref its key (WIRE.md §5.9); `none` is `unset NAME` in bash and no line in
  env; `input` fields are never written.
- **Quoting (bash).** Always `'…'`, each `'` written `'\''`; numbers and booleans bare. Holds every byte but
  NUL (a NUL string is refused). Proven on 960,000 hostile strings in 44,400 shell runs (bash 5.3 in six
  locales including GBK, BIG5 and Shift_JIS, `bash --posix`, dash, busybox), 48,000 more on bash 5.1.16 /
  5.2.37 / dash 0.5.12 in local docker images: zero mismatches, zero commands run; two mutant quotings fail
  100% of batches and run commands.
- **Arrays are assigned element by element**, never by compound assignment: **bash 5.1.16 silently drops a
  `\x01` byte that precedes `\x01` or `\x7f` inside `X=( … )`** (24 of 258 exhaustive values corrupted;
  element-wise 0). Element-wise is also faster (items: 2.10 s against 3.37–3.90 s) and smaller in memory.
- **Env values.** Written unquoted; a string is refused unless it is the same bytes to Docker `--env-file`,
  docker compose `env_file`, systemd `EnvironmentFile`, node dotenv 16/17, godotenv and gotenv: no control
  character, none of `"`, `'`, the backtick, `$`, `\`, `#`, no white space (or U+FEFF) at either end, line ≤ 65,535 bytes. Measured
  across those seven readers on 310 random accepted values plus 149 character probes. Such a file is **not
  safe to `source` in sh** (spaces, `;`, `&`, `|`, `<`, `>` act; 32 files created by the probe) — the
  sh-safe rule is the rejected alternative, because it refuses 82% of real label strings (§4.3; open point 1).
- **Names.** `prefix` (default `""`) + WIRE.md §5.5.2 `upper_snake` of the Canon names joined by `_`;
  collisions after conversion are `E8005`; a name special to bash, POSIX sh or the dynamic loader is refused
  (`E8011`), the `prefix` being the way out.
- **Cost.** Sourcing costs ≈3 µs and ≈150 bytes per array element (linear to 3 M cells); the real 7,696 × 90
  item table (34 MB) sources in 2.1 s / 120 MB. A warning past 100,000 array elements per file.
- **Units.** 12 units: 2 opus (IR-SHPLAN, GEN-SH), 10 sonnet; plus S1 spec sync by the orchestrator (§8.6).

---

## 1. Evidence base

**Read** (sections): `CLAUDE.md`, `DOCTRINE.md`, `.claude/rules/go.md`; `spec/CODEGEN.md` §2.1–§2.11, §3,
§4, §7.9, the §2.4 marker table; `spec/WIRE.md` §5, §7, §8; `spec/TYPES.md` §15 and the Contents;
`spec/GRAMMAR.md` string escapes (§2) and `emit` (line 630), `out_templates` (§7.1);
`spec/ERRORS.md` §1 and the E80xx table; `spec/LOCK.md` §7; `spec/IMPLEMENTATION-PLAN.md` §3, §4.5;
`meta/decisions/0028-v05-binary-data.md` §15.2 (unit table form); `internal/gen/json/*.go`,
`internal/gen/bin/gen.go`, `internal/ir/ir.go` (`Value`, `Emit`, `Generator`), `internal/ir/constants.go`,
`internal/value/{value,scalar,composite}.go`, `internal/check/{constants,tables}.go`,
`internal/build/constants.go:149-158`, `api/constants.go:153`, `internal/cli/constants.go:129`,
`internal/testkit/{tsc/tsc.go,cxx/cxx.go}`; `examples/service/resourcestudio/resourcestudio.canon`.

**Real data.** `/var/tmp/canon-05x-plan/measure/DONE` = `exit=0`. The real project has **no** `emit json` or
`emit bin`, so I copied `proj/Resource/Config` (65 MB), `Source/Config/Sys_*.h` and `Source/Tools/mountvfx` into
`P1/proj/`, added two files declaring `emit json` (`items/p1emit.canon`: `values: [items, itemTexts]`;
`services/admin/p1emit.canon`: `values: [reviewLimits, reviewVerdicts, reviewOutcomeLabels]`) and built
`canon build items services.admin` with the snapshot compiler: exit 0, 20.09 user-s, 1,749,572 KB
(`P1/build1.log`). The prototype reads those canonical data files (`P1/data/*.json`).

| Value | Canon shape | Size |
|---|---|---|
| `services.admin.reviewLimits` | record of 5 `Int` | 5 scalars |
| `services.admin.reviewOutcomeLabels` | `{ReviewOutcome: String}` | 4 entries |
| `services.admin.reviewVerdicts` | `{ReviewVerdict: ReviewVerdictInfo}` (4 strings each) | 6 × 4 |
| `items.itemTexts` | `table GameText` (5 language strings, optional, real UTF-8 text) | 21,287 rows × 5 |
| `items.items` | `table Item` (ints, strings, literal unions, floats, one optional nested record) | 7,696 rows × 90 leaves |

The real project counts 5,550 public `const`s (194 of them collection or record literals) and 467 public
`let`s. `services/common/auth/auth.canon` is all scalar `const`s (26): the natural `emit env` package.

**Tools on this machine.** bash 5.3.9, dash, busybox sh, ShellCheck 0.11.0, Docker 29.6.2 with images
`nginx:stable` (bash 5.2.37, dash 0.5.12), `mssql/server:2022-latest` (bash 5.1.16),
`playwright:v1.60.0-noble` (bash 5.2.21), `alpine`; docker compose v5.3.1; systemd user manager
(`systemd-run --user`); node with dotenv 16.6.1 and 17.3.1 (found in `~/.npm/_npx`); Go module cache with
`joho/godotenv v1.5.1` and `subosito/gotenv v1.4.1`. Locales GBK, BIG5 and Shift_JIS were compiled into
`P1/locales/` with `localedef` and used through `LOCPATH`. Not available: python-dotenv, bash 3.2 and 4.x.

**Prototype** (`P1/proto/`, its own `go.mod`, module `p1proto`; `P1/proto-dotenv/` for the third-party
readers, built offline from the module cache):

| File | What |
|---|---|
| `proto/shq/quote.go` | `BashQuote`, `EnvReason` (the strict sh-safe rule A), `LooseReason` (rule B, the proposal), `UpperSnake` |
| `proto/shq/quote_test.go` | WIRE.md §5.5.2's `upper_snake` table, verbatim, plus three real names: passes |
| `proto/cmd/fuzzq/main.go` | the quoting property test against real shells (§4.2) |
| `proto/cmd/envprobe/main.go` | the env differential test against seven readers and two shells (§4.3) |
| `proto/cmd/emitsh/main.go` | the prototype emitter: data file → bash (compound, per-line, element-wise, flat) or env |
| `proto/cmd/envstat/main.go` | acceptance of each env rule over every string of the real data |
| `proto-dotenv/main.go`, `proto-dotenv/node-dotenv.js` | godotenv/gotenv and node dotenv 16/17 parsers, one JSON line per file |
| `measure.sh`, `lookup.sh`, `scale/gen.py` | source cost, lookup cost, synthetic scaling |
| `sample/*.sh`, `sample/*.env` | the proposed output for the service example, `auth`, a retired-entry table |
| `ctlesc/` | the exhaustive bash 5.1 compound-assignment probe |

---

## 2. Scope ruling

### 2.1 The rule

**One rule: a shell file holds names bound to scalars; records only add `_`-joined name segments; bash adds
one array level.** Formally, the *shell form* of a type, at a name `N`:

- a **scalar** (below) is one variable `N`;
- a **record** is the shell forms of its non-`input` fields at `N_<FIELD>`, in declaration order (a record
  with no written field writes nothing);
- in **bash only**, a **collection** whose elements have a scalar form, or are records whose every leaf has
  a scalar form, is arrays (§2.2, §3.2); a collection is allowed at most once on any path from a declaration to a
  leaf;
- everything else has **no shell form**: a stage-E finding at the declaration (type level, so `canon check`
  reports it without evaluating), naming the way out: drop it from `values`, or add a `let` that projects
  what the script needs (`let itemNames: {ItemId: String} = …`).

The selection: `values` lists public `let`s **and public `const`s** (new for these two targets; for the
others `values` stays `let`s only), written in its order. Without `values`, every public `const`, then every
public `let`, each in declaration order (files by path, then source order): CODEGEN §2.7's section order
(constants before values), which `ir.Const.Order` and `ir.EmitValues` already give without a new IR field. Rejected: consts never written (the real config of a
service is consts: `auth.canon` has 26 and no `let`); a silent skip of what has no form (a ban states its
reason and way out, DECISIONS 305).

### 2.2 Type by type

| Canon | `bash` | `env` | Notes |
|---|---|---|---|
| `Bool` | `true` / `false`, bare | same | `@json(int)` is a JSON choice and does not apply. `if [ "$X" = true ]` |
| `Int`, `Int8`…`Int32`, `UInt8`…`UInt32`, `Int(…)` | decimal, `-` for negatives (WIRE §7.2), bare | same | |
| `UInt64` ≤ 2^63−1 | decimal | same | |
| `UInt64` > 2^63−1 | **refused** (value finding `int64`) | **refused** | measured: `$((18446744073709551615))` = `-1`, `$((9223372036854775808))` = `-9223372036854775808`; bash `[ "$z" -gt 1 ]` "integer expected", dash "Illegal number". The TypeScript precedent `E8101` refuses an unsafe integer the same way. Way out: a `String` field |
| `Float`, `Float32` | WIRE.md §7.2's text (`0.1`, `1e+21`, `5e-324`; `-0` → `0`), bare | same | one canonical number text in Canon; it round-trips through `strtod`; `awk` and `printf '%f'` read it, `bc` does not read `e`-notation (measured) — documented |
| `Duration` | integer count of **milliseconds**, bare | same | WIRE §5.1's default unit; lossless; arithmetic-friendly. `@json(unit:)` is not honoured (a JSON annotation). Rejected: Canon text `1m30s` (bash cannot compute with it; `d` is not Go's `ParseDuration`); seconds (lossy) |
| `String`, `String(…)`, asset (its path) | `'…'` (§4.1) | unquoted, rule B (§4.3) | U+0000 (`\u{0}` in a literal, `\u0000` in JSON; GRAMMAR §2, WIRE §3.2 allow it) is refused in both (`nul`): no shell variable holds NUL. Canon strings are Unicode scalar values, so invalid UTF-8 never reaches the emitter |
| enum member | its **wire value** (WIRE §5.3: name, `= "…"` string or `@json("…")` name), as a String | same | never the code, even under `@json(codes)` (a JSON encoding); readable in a script |
| literal union `A \| "lit"` | the literal, or `A`'s form | same | |
| `ref` | the key: a table's or define table's entry key, a keyed list's key field read to its chain's leaf (WIRE §5.9, DECISIONS 456); an integer key in decimal; a coded table's key, never its code | same | |
| dependent `D(e)` | the selected branch's scalar form (branches are scalars, String, enum or ref, `E8017`); a `Never` branch is `none` | same | |
| `T?` holding `none` | `unset N` (every name `T`'s form would write, so re-sourcing a newer file never leaves a stale value); inside an array, the element is absent | no line | `${N-default}`, `${N+set}` read it; `set -u` scripts write `${N-}` |
| record | flattened `N_<FIELD>` | same | nested records nest names: `CONFIG_SERVER_PORT` |
| `input` field | not written | not written | it has no value in the build (WIRE §5.5.4); a secret stays a runtime input |
| `@deprecated` field | written | written | as WIRE §5.5.4 |
| export fn results (`$<fn>`, `$fns`) | not written | not written | a data emitter; a script needing a result reads a `let` that stores it |
| `[S]` (S scalar, `S?` allowed) | indexed array `N`; a `none` element is an absent index | **no form** | |
| `{K: S}` | associative array `N` keyed by the key's wire text (WIRE §5.8), plus `N_KEYS` in insertion order | **no form** | an empty-string key is refused (`emptyKey`): measured, bash cannot hold it |
| `table R`, `stable table R`, `[R] keyed by f`, `{K: R}`, `{e in t: R(e)}` | `N_KEYS` (entry order, retired included, LOCK.md §7) + one associative array per leaf of `R` keyed by entry key; a table adds `N_RETIRED` (retired key → `true`) | **no form** | `R` may nest records; a `none` leaf is an absent key in that leaf's array |
| `[R]` | `N_LEN` + one indexed array per leaf of `R` | **no form** | `N_LEN` because a leaf array may be sparse |
| a collection inside an element of a collection (`[[T]]`, `{K: [T]}`, a list field in a table row, a table field in a list element) | **no form** | **no form** | bash has one array level |
| variant (anywhere) | **no form** | **no form** | the way out: a record with an enum field and optionals. Future: the tag at `N_KIND` + the union of every case's leaves, unset when not in the active case (names stay static); not in 0.5.1 |
| `Range`, function type, `Pair`, variant kind, `Define` record or define table | **no form** (as `E8151`) | same | a ref into a define table is a key and is written |
| an empty collection | `declare -ga N=()` / `-gA` | — | |

### 2.3 Alternatives rejected

- **One emit per value** (a directory, a file per value, like `emit json` directory mode): a script sources
  one file; names already carry the value's name.
- **Flattening collections in env** (`ALLOWED_HOSTS=a,b,c`): the separator and its escaping are a
  per-consumer convention; Canon would pick one silently. The way out is a `let` of type `String` built with
  `join` in Canon, where the choice is visible.
- **Keys mangled into names** (`ITEMS_<KEY>_<FIELD>` scalars, the "flat" form; works in bash 3.2): measured
  in §6. Keys must then be shell names (`-`, `.`, case and non-ASCII collide, so collisions depend on the
  data); a dynamic lookup needs `${!n}` (bash) or `eval` (POSIX); dash sources it **quadratically** (itemTexts:
  23.04 s CPU against 0.34 s in bash) and bash's RSS doubles on items (215 MB against 120 MB). Rejected.
- **Variants** in 0.5.1: the static-name design above works, but it is new surface for a point release.

(Measured for the empty key: `declare -gA A=(); A['']=x` → `bash: A['']: bad array subscript`, and the rest of
the command does not run.)

---

## 3. Names and flattening

### 3.1 The rule

- `U(x)` is WIRE.md §5.5.2's `upper_snake` of a Canon name (already specified and tested for `@json(case:)`;
  the prototype reproduces its table verbatim, `proto/shq/quote_test.go`): `maxQuestsPerStyle` →
  `MAX_QUESTS_PER_STYLE`, `HTTPServer` → `HTTP_SERVER`, `JWT_CLOCK_SKEW` → itself, `_private` → `PRIVATE`.
- A declaration `d` (a `const` or `let`) is at `N = prefix + U(d)`. A record field `f` under `N` is at
  `N + "_" + U(f)`. Canon names are used, never `@json` wire names (a wire name is a JSON compatibility
  device; codegen also uses Canon names).
- The collection families: `N_KEYS`, `N_LEN`, `N_RETIRED` (§2.2); a table leaf at `N_<LEAF>`; a map of
  scalars at `N` itself.
- **`prefix`** (option, a constant string): `""` (default) or `[A-Z][A-Z0-9_]*`; it is prepended as written
  (`prefix: "RS_"` gives `RS_CONFIG_SERVER_PORT`), so the user chooses the separator. Uppercase only, like
  every generated name.
- **Not a name.** A full name must match `[A-Za-z_][A-Za-z0-9_]*`. `U` drops leading `_`, so a declaration
  `_1x` gives `1X`: refused (`E8011`, new variant `shellName`), the way out a rename or a `prefix`.
- **Collisions.** Every name one file writes is distinct, after conversion: `fooBar` and `foo_bar`
  (`FOO_BAR`); a `let aB` with field `c` and a `let a` with field `bC` (`A_B_C`); a table `n` with a field
  `keys` (`N_KEYS`) — `E8005`, new variant `shell`, at the later declaration, both named by their Canon
  origin (DECISIONS 429). Names depend on declarations and types only, never on values, so `canon check`
  finds every collision without evaluating, and a consumer can rely on the names whatever the data.
- **Reserved names.** A name the shell or the process environment gives a meaning is refused (`E8011`, new
  variant `shellReserved`, way out: `prefix`): assigning `IFS`, `PATH` or `PS4` changes how the consuming
  script runs, and the readonly ones (`BASHOPTS BASH_VERSINFO EUID PPID SHELLOPTS UID`, measured with
  `readonly -p`) abort the `source`. The list is data, sorted, compared by a test with `compgen -v` of the
  bash on `PATH` (as CODEGEN §2.1's C-library list is compared with `internal/check/tables.go`):

  Exact names: `BASH BASHOPTS BASHPID BASH_ALIASES BASH_ARGC BASH_ARGV BASH_ARGV0 BASH_CMDS BASH_COMMAND
  BASH_COMPAT BASH_ENV BASH_EXECUTION_STRING BASH_LINENO BASH_LOADABLES_PATH BASH_MONOSECONDS BASH_REMATCH
  BASH_SOURCE BASH_SUBSHELL BASH_TRAPSIG BASH_VERSINFO BASH_VERSION BASH_XTRACEFD CDPATH CHILD_MAX COLUMNS
  COMPREPLY COMP_CWORD COMP_KEY COMP_LINE COMP_POINT COMP_TYPE COMP_WORDBREAKS COMP_WORDS COPROC DIRSTACK EMACS
  ENV EPOCHREALTIME EPOCHSECONDS EUID EXECIGNORE FCEDIT FIGNORE FUNCNAME FUNCNEST GLOBIGNORE GLOBSORT GROUPS
  HISTCMD HISTCONTROL HISTFILE HISTFILESIZE HISTIGNORE HISTSIZE HISTTIMEFORMAT HOME HOSTFILE HOSTNAME HOSTTYPE
  IFS IGNOREEOF INPUTRC INSIDE_EMACS LANG LANGUAGE LC_ALL LC_COLLATE LC_CTYPE LC_MESSAGES LC_MONETARY
  LC_NUMERIC LC_TIME LINENO LINES LOGNAME MACHTYPE MAIL MAILCHECK MAILPATH MAPFILE NLSPATH OLDPWD OPTARG
  OPTERR OPTIND OSTYPE PATH PIPESTATUS POSIXLY_CORRECT PPID PROMPT_COMMAND PROMPT_DIRTRIM PS0 PS1 PS2 PS3
  PS4 PWD RANDOM READLINE_ARGUMENT READLINE_LINE READLINE_MARK READLINE_POINT REPLY SECONDS SHELL SHELLOPTS
  SHLVL SRANDOM TERM TIMEFORMAT TMOUT TMPDIR TZ UID USER`.
  Reserved prefixes: `BASH_`, `COMP_`, `LC_`, `LD_` (the dynamic loader: `LD_PRELOAD`, `LD_LIBRARY_PATH`),
  `DYLD_` (macOS's), `READLINE_`. Sources: bash 5.3's `compgen -v` in `env -i`, its manual's "Shell
  Variables", dash's and busybox's `set` (`IFS OPTIND PATH PPID PS1 PS2 PS4 PWD`, plus busybox `FUNCNAME
  HOSTNAME LINENO SHLVL`), POSIX's environment variables (XBD 8).
- **Is a prefix mandatory? No.** An env file is an interface whose names the reader fixes (a Docker image
  wants `POSTGRES_DB`, not `APP_POSTGRES_DB`); the user picks the first segment by naming the declaration
  (`let postgres: Pg = { db: "app" }` gives `POSTGRES_DB=app`; `const TZ…` would be refused as reserved). The
  reserved list protects the shell; collisions between two packages sourced by one script cannot be judged
  by Canon (each file is generated alone) and are the script's. Rejected: a default prefix of the package
  path (`SERVICE_RESOURCESTUDIO_CONFIG_SERVER_PORT`, 41 characters, and useless for Docker without
  `prefix: ""`).
- No `@bash(name:)` / `@env(name:)` override in 0.5.1 (open point 5).

### 3.2 Tables: associative arrays against mangled scalars

Both forms of `items` (7,696 × 90) and `itemTexts` (21,287 × 5), from `bin/emitsh` (§6 has the costs):

```sh
# associative (proposed), element-wise
unset ITEMS_KEYS
declare -ga ITEMS_KEYS=()
ITEMS_KEYS[0]='II_ARM_F_ACR_BOOTS0101'
…
unset ITEMS_DW_COST
declare -gA ITEMS_DW_COST=()
ITEMS_DW_COST['II_ARM_F_ACR_BOOTS0101']=1235
…
# lookup: ${ITEMS_DW_COST[$id]}      iterate: for id in "${ITEMS_KEYS[@]}"
```

```sh
# flat (rejected): one scalar per row and leaf, key mangled into the name
ITEMS_KEYS='II_ARM_F_ACR_BOOTS0101 II_ARM_F_ACR_BOOTS0201 …'
ITEMS_II_ARM_F_ACR_BOOTS0101_DW_COST=1235
# lookup: n="ITEMS_${id}_DW_COST"; echo "${!n}"   (dash: eval)
```

The associative form needs no key mangling (a key is any non-empty string, quoted like a value), keeps the
entry order in `N_KEYS`, is 1.6× smaller in RSS on items and does not degrade in dash (where it does not run
at all, by design). Its price is bash ≥ 4.2 (§5).

### 3.3 Samples (the proposed output, `P1/sample/`)

`examples/service/resourcestudio` (`let config: Config = {}`, `emit bash { out: "rs.sh" }`, and
`emit env { out: "rs.env", prefix: "RS_" }`), sourced by bash and dash, `shellcheck` clean:

```sh
# GENERATED by canon from service/resourcestudio/. DO NOT EDIT.
# shellcheck shell=bash disable=all
CONFIG_PATHS_RESOURCE_ROOT='../../Resource'
CONFIG_PATHS_CLIENT_ROOT='../../Client'
unset CONFIG_PATHS_ICON_DIR
CONFIG_PATHS_CACHE_DIR='.cache'
CONFIG_SERVER_HOST='127.0.0.1'
CONFIG_SERVER_PORT=8765
CONFIG_SERVER_OPEN_BROWSER=true
CONFIG_SERVER_READ_ONLY=false
```

```sh
# GENERATED by canon from service/resourcestudio/. DO NOT EDIT.
RS_CONFIG_PATHS_RESOURCE_ROOT=../../Resource
RS_CONFIG_PATHS_CLIENT_ROOT=../../Client
RS_CONFIG_PATHS_CACHE_DIR=.cache
RS_CONFIG_SERVER_HOST=127.0.0.1
RS_CONFIG_SERVER_PORT=8765
RS_CONFIG_SERVER_OPEN_BROWSER=true
RS_CONFIG_SERVER_READ_ONLY=false
```

(`gen.apiKey` is an `input`: not written.) `services.common.auth` under `emit bash` (`sample/auth.sh`, an
excerpt) writes `JWT_CLOCK_SKEW=30000`, `ACCESS_TOKEN_EXPIRY=900000`, `BEARER_PREFIX='Bearer '`,
`REFRESH_TOKEN_EXPIRY=7776000000`; under `emit env`, `BEARER_PREFIX` (trailing space) is refused, the way
out `values:` without it. A table with a retired entry (WIRE §8.3's `flow.statuses`), `sample/table.sh`:

```sh
unset STATUSES_KEYS
declare -ga STATUSES_KEYS=()
STATUSES_KEYS[0]='open'
STATUSES_KEYS[1]='closed'
STATUSES_KEYS[2]='stale'
unset STATUSES_LABEL
declare -gA STATUSES_LABEL=()
STATUSES_LABEL['open']='Open'
STATUSES_LABEL['closed']='Closed'
STATUSES_LABEL['stale']='Stale'
unset STATUSES_RETIRED
declare -gA STATUSES_RETIRED=()
STATUSES_RETIRED['stale']=true
```

(`next: [ref Status]` is a list inside a table row: no form; this sample leaves it out of the record.)

---

## 4. Quoting

### 4.1 bash: the algorithm

```
quote(s) = "'" + s with every "'" replaced by "'\''" + "'"        (s holds no U+0000; "" → '')
```

- Every `String`-typed scalar (strings, enum wires, ref keys, asset paths, map and table keys) is quoted,
  always, even when it needs none (one rule; `''` for the empty string). Integers, floats, durations and
  booleans are written bare: their texts are `[-0-9.e+]` and `true`/`false`, never special.
- Inside `'…'`, POSIX sh and bash give no character a meaning; `'\''` closes, writes an escaped quote and
  reopens. No `$'…'` (bash and ksh only, absent from dash), no `"…"` (where `$`, `` ` ``, `\` and `!` act).
- Multi-line strings are written as they are (a newline inside the quotes); a CR is kept.
- U+0000 is refused (finding `nul`, both targets): bash strings are C strings.
- Legacy multibyte locales: the quote byte 0x27 is below every trail-byte range of GBK (0x40–0xFE),
  BIG5 (0x40–0x7E, 0xA1–0xFE) and Shift_JIS (0x40–0xFC), so a UTF-8 byte before a quote can never swallow it,
  and every backslash written follows a quote. Tested, not assumed (§4.2).
- One line layout: one assignment per line, `\n` line ends, the file ends with one `\n`.

### 4.2 Proof: real shells read back the same bytes, and nothing runs

`bin/fuzzq` (`proto/cmd/fuzzq/main.go`). Each batch writes 100 scalars, an indexed array of 20 and an
associative array of 20 hostile keys with 20 hostile values (160 strings), sources the file in a real shell
under `set -eu`, prints every value NUL-delimited (`printf '%s\0'`, associative pairs as key/value), and
compares byte for byte. The strings are random concatenations of 1–8 fragments from a hostile pool
(`'`, `'\''`, `"`, `\`, `$HOME`, `${IFS}`, `$(touch …/pwn/cs)`, `` `touch …/pwn/bt` ``, `<(…)`, `; touch …`,
`&&`, `|`, `$'\x41'`, `!`, `!!`, `^a^b`, `*`, `?`, `[a-z]`, `~`, `~root`, `a:~/b`, `{a,b}`, `{1..3}`, `#`,
`%s%n`, every C0 control, DEL, CR LF, U+2028/2029, U+00A0, U+FEFF, U+202E, U+0085, CJK, U+10FFFF, ANSI
escapes, `-e`, `--`, `declare -A x`, `unset PATH`, `IFS=x`, `exit 1`…), plus 1 in 40 long strings
(1 KiB – 1 MiB) and 1 in 40 random-codepoint strings; every fifth batch uses arbitrary bytes 0x01–0xFF
(invalid UTF-8) for the shells marked "bytes". A sentinel directory catches any command that runs.

| Run | Shells | Batches | Strings | Shell runs | Mismatches | Commands run |
|---|---|---|---|---|---|---|
| seed 7, compound arrays | bash 5.3.9 `C.UTF-8`, `C` (bytes), `en_US.UTF-8` sourced **twice inside a function**, `--posix`; dash (scalars, bytes); busybox sh (scalars, bytes) | 2,000 | 320,000 | 10,800 | 0 | 0 |
| seed 11, compound arrays | the six above + bash under `zh_CN.GBK`, `zh_TW.BIG5`, `ja_JP.SJIS` (bytes) | 2,000 | 320,000 | 16,800 | 0 | 0 |
| seed 31, **element-wise arrays** (the proposal) | the same nine | 2,000 | 320,000 | 16,800 | 0 | 0 |
| seed 23, element-wise, docker | bash 5.1.16 (in a function, twice), bash 5.2.37, dash 0.5.12 | 300 | 48,000 | 900 | 0 | 0 |
| seed 23, **compound**, docker | the same three | 60 | 9,600 | 180 | **4 (bash 5.1.16)** | 0 |
| mutant `"…"` with `\"` | all nine local shells | 20 | 3,200 | 168 | 168 (100%) | 5 sentinel files |
| mutant `'…'` without escaping | all nine local shells | 20 | 3,200 | 168 | 168 (100%) | 4 sentinel files |

Totals of the four passing runs (one quoting throughout; seeds 7 and 11 used compound arrays on bash 5.3, which
has no CTLESC bug): 1,008,000 strings, 45,300 shell runs, zero mismatches, zero commands run. The
mutants show the oracle bites: a wrong quoting fails every batch and runs commands. CPU: 24.8 + 18.9 s
(seed 7), 43.4 + 30.1 s (seed 11), 38.0 + 26.8 s (seed 31).

**Found: bash 5.1 corrupts compound array assignments.** In bash 5.1.16, `X=( … )` and
`declare -gA A=( [k]=v … )` drop a `\x01` byte (bash's internal CTLESC) that is followed by `\x01` or
`\x7f` (CTLNUL), in values and keys alike, inside single quotes. Exhaustive check (`P1/ctlesc/`): all 258
strings of length 1–3 over `{\x01, \x7f, a, ', \, \x02}`:

| bash | compound list | compound assoc | element-wise list | element-wise assoc | scalars |
|---|---|---|---|---|---|
| 5.1.16 (`mssql/server:2022`, Ubuntu 22.04) | **24 wrong** (`\x01\x01` → `\x01`, `\x01\x7f` → `\x7f`, …) | **24 wrong** | 0 | 0 | 0 |
| 5.2.37 (`nginx:stable`) | 0 | 0 | 0 | 0 | 0 |
| 5.3.9 (host) | 0 | 0 | 0 | 0 | — |

Hence the rule: **arrays are written element by element** (`N[0]='…'`, `N['k']='…'`, after
`declare -ga N=()` / `declare -gA N=()`), never by compound assignment. Rejected: refusing U+0001/U+007F in
array strings (a data restriction to work around one bash release; Ubuntu 22.04 and RHEL 9 ship 5.1).
Element-wise is also cheaper (§6).

### 4.3 env: the dialects, measured

`bin/envprobe` (`proto/cmd/envprobe/main.go`) writes each probe value alone in a file, after the marker
line, as `P1V=<value>` unquoted, and reads it with nine readers: dash and bash (`set -a; . file; env -0`),
Docker `--env-file` (`docker create` + `docker inspect .Config.Env`, nothing runs), docker compose `env_file`
(`docker compose config --format json`), systemd `EnvironmentFile=` (`systemd-run --user --wait --pipe
/usr/bin/env -0`), node dotenv 16.6.1 and 17.3.1 (`parse`), godotenv v1.5.1 (`Read`), gotenv v1.4.1
(`StrictParse`, the viper one). Each printable ASCII punctuation character, tab and seven non-ASCII
characters, at the middle, start and end of a value (149 probes; `P1/envprobe-chars.txt`):

| Character(s) | Who reads something else | Rule A (sh-safe) | Rule B (proposed) |
|---|---|---|---|
| `! % * + , - . / : = ? @ [ ] ^ _ { }`, letters, digits, `é 🎉 日本` | nobody | allow | allow |
| space inside | dash, bash (`a b` runs `b`) | refuse | **allow** |
| space or tab at either end | compose, systemd, node, godotenv, gotenv trim it; sh breaks on a leading one; only Docker keeps it | refuse | refuse |
| U+00A0, U+0085, U+2028, U+3000 at an end | trimmed by some of compose, node dotenv, godotenv, gotenv (each probe in `envprobe-chars.txt`) | refuse | refuse |
| U+FEFF at an end | node dotenv (JavaScript `trim()`) | refuse | refuse |
| the same white space inside | nobody | refuse (simplicity) | allow |
| tab inside; any C0, DEL, C1 control | sh (tab splits); a newline ends the line | refuse | refuse |
| `"` `'` | sh; compose, systemd, godotenv, gotenv parse a leading quote | refuse | refuse |
| `` ` `` | sh (command substitution); node dotenv parses a leading backtick | refuse | refuse |
| `$` | sh and compose expand `$x`/`${x}` (compose read `/home/louis` for `$HOME`, `outer` for `$P1V_OUTER`; `a$` reads `a$$`); gotenv expands `$HOME` | refuse | refuse |
| `\` | sh and systemd drop it (`a\nb` → `anb`) | refuse | refuse |
| `#` anywhere | node dotenv 16/17 and gotenv cut the value at it (`a#b` → `a`) | refuse | refuse |
| `; & \| < > ( )` | sh only (`;`, `&`, `\|` end the command; `<`, `>` redirect; `(` is a syntax error) | refuse | **allow** |
| `~` | bash only (`~/x` → `/home/louis/x` in an assignment) | refuse | **allow** |
| a line of 65,536 bytes or more | Docker refuses the file (`bufio.Scanner: token too long`), gotenv drops the variable; 65,535 is read by all | refuse | refuse |

**Rule B, proposed** (`LooseReason`): a string is written unquoted after `NAME=` when it holds no C0
control (U+0000–U+001F), no U+007F, no C1 control (U+0080–U+009F), none of `"` `'` `` ` `` `$` `\` `#`,
does not start or end with a White_Space character or U+FEFF, and its line is at most 65,535 bytes;
otherwise it is refused, naming the character or the limit. Verified: 310 values rule B accepts (300 random
mixes of ASCII punctuation, `" &;|<>()~ "`, letters and U+00A0–U+209F, plus `""`, a URL with `&`, a
Postgres URL, base64 with `=`, `x*y?[z]`, `{a,b}`, `!x`, `%s`, a 65,000-byte value) read back identically
by all seven non-shell readers; dash and bash disagree on 246 of them, and sourcing them created 32 files
through `>` redirections (`P1/envprobe-loose.txt`, `P1/envwork/`). Rule A (`EnvReason`): 409 accepted values
read back identically by all nine readers, including the two shells, with no command run
(`P1/envprobe-accepted.txt`).

**The cost of rule A on real data** (`bin/envstat`, every string of the five real values):

| Value | Strings | Rule A accepts | Rule B accepts | Rule A's refusals |
|---|---|---|---|---|
| `items` | 568,433 | 100.0% | 100.0% | 2 `(`, 2 white space |
| `itemTexts` (real UI text) | 95,245 | **18.2%** | 96.2% | 76,919 white space, 477 `'`, 464 `(`, 13 `~` |
| `reviewLimits` (with its `$fns` labels) | 537 | 21.8% | 99.8% | 420 white space |
| `reviewVerdicts` | 24 | 54.2% | 100% | 11 white space |
| `reviewOutcomeLabels` | 4 | 25% | 100% | 3 white space |

Identifiers pass either rule; human text fails rule A four times in five, and Docker, compose, systemd and
dotenv have no way to receive `APP_TITLE=Ragyra Online` under it. **Recommendation: rule B**, and the env file
is documented as "for Docker, compose, systemd and dotenv readers; never `source` it — `emit bash` is the
shell's file". Its values still cannot expand or substitute (`$` and `` ` `` refused), but sourcing one with
a space, `;`, `&`, `|`, `<` or `>` runs or redirects. Open point 1.

**Not measured**: python-dotenv (not installed; its documented behaviour — `${VAR}` interpolation, ` #`
comments, trimmed unquoted values — is covered by refusing `$`, `#` and end white space); Docker's own
`docker run` path (it shares `opts.ParseEnvFile` with `docker create`); systemd's `EnvironmentFile` line
limit (1 MiB per its source, untested).

---

## 5. Shell versions and dialects

- **One `bash` target, bash ≥ 4.2.** The constructs: `declare -g` (4.2) so a file sourced inside a function
  still defines globals (tested: sourced twice inside a function, 0 mismatches), `declare -A` (4.0),
  element-wise assignment, `unset`. **Verified on 5.1.16, 5.2.37, 5.3.9** (and 5.2.21 present, not run);
  4.2–5.0 are not available here: unverified, the guide says "bash 4.2 or later (tested 5.1–5.3)".
- **A file with no array is POSIX sh.** When the selected declarations hold no collection, the file is only
  `NAME='…'`, `NAME=123` and `unset NAME` lines: sourced unchanged by dash and busybox sh (fuzzed, §4.2), by
  bash 3.2 (macOS) by construction (unverified: no 3.2 here). So no third `sh` target: a POSIX script uses
  `emit bash` on scalar values, or `emit env` read with `set -a; . ./x.env` only when every value is
  rule-A-safe (not guaranteed by rule B; open point 1). Rejected: `emit sh` with a `dialect:` option (two
  rules behind one word; the existing pattern is one target per format, as `json` and `bin`); a bash-3.2
  form (no associative arrays: tables would need key mangling, §2.3).
- **macOS's `/bin/bash` 3.2** fails on an array file with `declare: -g: invalid option`; dash with
  `declare: not found`. No version guard is written: a guard needs `return`/`exit` logic in a data file, and
  the shell's own error names the line. (Open point 6.)
- **`source` needs a path.** dash and `bash --posix` search `PATH` for `. file` without a `/` (measured:
  dash did nothing for `. itemTexts.flat.sh` until called as `. ./itemTexts.flat.sh`). The guide writes
  `. ./config.sh`.
- **ShellCheck 0.11.0.** Without a directive every generated file gets SC2148 (no shell) and SC2034 (each
  variable "unused"). Literal data also triggers content notes: SC1003 (`'\''`), SC1112 (a Unicode quote in
  a value: 27 in the first 40,000 lines of itemTexts), SC2016 (`$` in single quotes), SC2088 (`~` in quotes) — found by
  `probe/sc-all.sh`. **Line 2 of every bash file: `# shellcheck shell=bash disable=all`** (ShellCheck ≥ 0.8):
  a data file has nothing to lint, and the list of content checks grows with ShellCheck's versions. A
  consumer checked with `shellcheck -x` still gets its own findings (tested: SC2086 reported in
  `probe/consumer.sh`). With `disable=all` every file is clean by construction (samples checked); with the explicit list
  `SC1003,SC2016,SC2034` 20 hostile fuzz files and the items table were clean and itemTexts raised SC1112,
  which is how SC1112 and SC2088 were found.
  The explicit list for 0.11.0, if `all` is refused: `disable=SC1003,SC1112,SC2016,SC2034,SC2088`. **Cost:**
  ShellCheck on the 23 MB items file took 292.6 user-s and **11.9 GB** RSS, on the 6.7 MB itemTexts file 44.2 s
  and 2.3 GB: never on large outputs in `make check`; the real bash is the oracle.

---

## 6. Measurements on real data

`measure.sh <shell> <file>…`: min of three runs of `<shell> -c '. "$1"'`, user+sys CPU and max RSS; an empty
shell is 7.9 MB. `lookup.sh`: bash's `time` over 100,000 reads of one cell and over one pass of every key,
with a baseline of 100,000 plain assignments. Files in `P1/out/`.

| Value | Form | Bytes | Source CPU | RSS |
|---|---|---|---|---|
| `reviewLimits` (5 ints) | bash scalars | 256 | 0.00 s | 7,992 KB |
| | env | 217 | — | — |
| `reviewOutcomeLabels` ({enum: String}, 4) | bash assoc | 397 | 0.00 s | 8,016 KB |
| `reviewVerdicts` ({enum: record}, 6 × 4) | bash assoc, element-wise | 1,995 | 0.00 s | 8,076 KB (compound form) |
| `itemTexts` (21,287 × 5, 106,435 cells) | compound, one line per array | 6,484,614 | 0.83 s | 36,440 KB |
| | compound, one element per line | 6,675,114 | 1.06 s | 36,120 KB |
| | **element-wise (proposed)** | 8,201,296 | **0.32 s** | **26,564 KB** |
| | flat scalars, bash | 7,394,338 | 0.34 s | 37,408 KB |
| | flat scalars, **dash** | 7,394,338 | **23.04 s** | 14,348 KB |
| `items` (7,696 × 90, 692,640 cells, 568,433 strings) | compound, one line per array | 23,135,812 | 3.90 s | 111,336 KB |
| | compound, one element per line | 24,444,637 | 3.37 s | 112,836 KB |
| | **element-wise (proposed)** | 35,782,200 | **2.10 s** | 119,904 KB |
| | flat scalars, bash | 33,670,820 | 2.09 s | **215,492 KB** |

Lookups on `items` (one cell, 100,000 times; baseline 100,000 assignments 0.22–0.29 s): associative
0.25–0.46 s, so ≈0–2 µs per lookup over the loop; flat `${!n}` 0.66 s, ≈4.4 µs. One pass over the 7,696 keys:
0.04–0.06 s (associative), 0.09 s (flat). Lookup is never the cost; sourcing is.

**Scaling** (`scale/gen.py`: rows × 10 or 100 fields of ~20-byte values, compound one-per-line form, bash):

| Cells | Bytes | Source CPU | RSS |
|---|---|---|---|
| 10,000 (1k × 10) | 361,233 | 0.03 s | 8,068 KB |
| 100,000 (10k × 10) | 3,709,233 | 0.37 s | 24,384 KB |
| 1,000,000 (10k × 100) | 36,911,313 | 3.50 s | 166,456 KB |
| 1,000,000 (100k × 10) | 38,089,233 | 3.95 s | 202,196 KB |
| 3,000,000 (300k × 10) | 116,489,233 | 11.63 s | 608,580 KB |

Linear: ≈3.5–4 µs and 160–200 bytes of RSS per cell (compound); element-wise measured 2.5–3.0 µs per cell on
the real tables. **Where bash stops being reasonable:** past about 100,000 cells a script pays more than
0.3 s and 20 MB every time it sources the file, and a million cells costs 2–4 s and 120–200 MB. Proposal:
**a warning (new code, `bash` only) when one file writes more than 100,000 array elements**, naming the count
and the measured cost per element; no error (the size is the consumer's choice, and Canon's large-data
answer is `emit bin`). Rejected: an error past 1,000,000 (arbitrary; nothing breaks at that size, it is slow).
The `env` target holds no array; its line limit (65,535 bytes) is a refusal (§4.3).

---

## 7. Safety of sourcing

- **No `readonly`, no `declare -r`.** Measured (`probe/ro.sh`): re-sourcing a file with readonly variables fails ("X: readonly
  variable") and, under `set -e`, aborts the script; readonly also blocks the common "source defaults, then
  override" pattern. Rejected: readonly plus a guard variable (`[ -n "${__CANON_X+x}" ] && return`): a second,
  newer file would then be silently ignored.
- **No `export`.** The consumer exports what it wants (`set -a; . ./x.sh; set +a` for scalars; arrays cannot
  be exported). An env file is the environment by definition.
- **No `eval`, no command substitution, no expansion.** The only text outside single quotes is names, `=`,
  `[`/`]` subscripts of quoted keys, integers in `[0-9]+` subscripts of indexed arrays, the bare number and
  boolean texts, the keywords `declare -ga`/`declare -gA`/`unset`, and comments. Nothing a value holds is
  ever parsed as code (§4.2: zero sentinels in 45,300 runs).
- **`unset N` before each array declaration** (`unset N`, `declare -gA N=()`, then the elements). Measured
  (`probe/v1.sh`, `v2.sh`): without it, a value whose shape changed between two builds (a list that became a
  map) fails to re-source ("cannot convert indexed to associative array"); with it, re-sourcing is exact.
  Compound `declare -gA N=()` alone already empties stale elements of the same shape.
- **`none` is `unset`**, so re-sourcing a newer file where a value became `none` never leaves the old one.
- **Determinism.** Consts then lets, each in declaration order, or `values`' order (CODEGEN §2.7), fields in declaration order, entries in
  entry order, map entries in insertion order, keys arrays written first; no clock, no absolute path, no
  environment; `\n` line ends, one final `\n`; the bytes are a function of the IR (golden-checked).
- **Marker and ownership.** Line 1 of both files: `# GENERATED by canon from <dir>/. DO NOT EDIT.` — the
  form `canon.outputs` already uses (CODEGEN §2.9). Every dotenv reader treats it as a comment (all nine
  read past it in §4.3). Line 2 of a bash file: the ShellCheck directive. CODEGEN §2.4's overwrite pattern
  gains `^# GENERATED by canon\b.* DO NOT EDIT\.$` for `.sh` and `.env` outputs (`E8001` otherwise), and the
  stray-file scan (`E8029`/`W8030`) recognises it — except that it skips hidden files, so a stray `.env`
  named exactly `.env` is never reported (open point 7).
- **Consumer pitfalls the guide states**: `[[ -v A[$k] ]]`, `(( A[$k] ))` and `unset A[$k]` re-expand a
  hostile key; `${A[$k]+set}` and `${A[$k]-}` do not (the fuzzer's reader uses `"${A[$k]}"` with hostile keys:
  exact, nothing run).

---

## 8. Integration sketch

### 8.1 Where the code lives

| Package | Change |
|---|---|
| `internal/gen/sh` (new, package `shgen`) | `Generate(p *ir.Package, e *ir.Emit) ([]ir.File, error)` and `Paths` for **both** targets (one flattening, one name plan; `env` is the scalar subset with its own string rule). Files: `doc.go`, `gen.go` (Generate, Paths, the header), `flatten.go` (the shell form of §2.2 over `ir.TypeRef` and `value.Value`), `quote.go` (`'…'`, rule B), `names.go` (`upper_snake` is already `check.ConvertCase(name, "upper_snake")`, exported at `internal/check/wire.go:338`; the name plan itself is computed once in `ir`, which already imports `check`, and handed to the generator), `constants.go`, `errors.go` (sentinels: a refusal stage E should have made is a defect, as `jsongen`'s `ErrValues`), `example_test.go`. Imports: `ir`, `value`, `types`; the number texts from `wire.NumberText` (`internal/wire/number.go:13`, WIRE §7.2's encoder for JSON). ≈ 400–500 lines plus tests, by the size of `gen/json` (159) and the prototype's `emitsh` (≈ 380). |
| `internal/ir` | `TargetBash`, `TargetEnv` (and their words in `tables.go:135`); `Emit.Prefix`; the selection of consts for these targets; `emitRules[TargetBash]`, `emitRules[TargetEnv]` (beside `checkWireForms`, `rules_emit.go:20`): the shape rule (type level), the name plan with collisions and reserved names, the value walk (NUL, rule B, line length, empty key, 64-bit range) on the selected consts and lets, and the large-file warning. All in stage E, so `canon check` reports them (CODEGEN §2.1 "When emit rules are checked"). |
| `internal/check` | `TargetBash = "bash"`, `TargetEnv = "env"` in `constants.go:290`; `emitSpecs` rows `{OptOut, OptValues, OptPrefix}`; `oneEmitTargets` gains both; `out` must end in `.sh` / `.env` (a file; the base name `.env` itself allowed); `prefix` a constant string, `""` or `[A-Z][A-Z0-9_]*`; `values` may name a public `const` for these two targets. `env` is a contextual keyword (`from env`, GRAMMAR §4.2, `internal/syntax/constants.go:405`) and never a target-position conflict; `bash` is free. |
| `internal/build` | `generators` and `pathNamers` (`constants.go:149-151`) and the target words (`:158`); CODEGEN §2.4's overwrite test and the stray scan learn `# GENERATED by canon … DO NOT EDIT.` on `.sh` / `.env` outputs. |
| `internal/project` | `out_templates` accepts `bash` and `env` (GRAMMAR §7.1: a `bash` template ends in `.sh`, an `env` one in `.env`, as a `ts` one in `.ts`; `E1019` variants). |
| `api`, `internal/cli` | `canon.TargetBash`, `canon.TargetEnv` (`api/constants.go:153`, the map at `api/build.go:154`, API.md B1b); `buildTargets` and `--target bash\|env` (`internal/cli/constants.go:129`), the build listing's target order (CLI.md §3). |
| `internal/testkit/shell` (new) | finds `bash` and `dash` on `PATH` (and `busybox`), reports bash's version; skips the test when missing, fails when `CANON_REQUIRE_SHELL` is set — exactly `testkit/tsc` (`CANON_REQUIRE_TS`) and `testkit/cxx` (`CANON_REQUIRE_CXX`). |
| `internal/diag` | regenerated from ERRORS.md. |
| `internal/cli/guide/emit.md`, `index.md` | the guide section (below). |
| `examples/features/shell` (new) | the example (below). |

**Frozen contracts consumed** (IMPLEMENTATION-PLAN §4, read, not edited by builders): `ir.Package`
(`Consts` with `V` and `Order`, `Values`, `Emits`), `ir.Value`, `ir.Const`, `ir.TypeRef`, `ir.Emit`,
`ir.Generator`, `ir.File`, `value.Value` and its kinds (`Bool`, `Int`, `Float`, `Str`, `Dur`, `Member`,
`Symbol`, `None`, `Record`, `List`, `Map`, `Table`, `Ref`). **Changed** under §4's review rule, as
`TargetBin` was: `ir.Target` gains `TargetBash`, `TargetEnv`; `ir.Emit` gains `Prefix string`; and the
public `api` gains `TargetBash`, `TargetEnv` (CLAUDE.md lists `api/canon.go` among the frozen contracts: the
orchestrator applies §4's rule, open point 8).

### 8.2 Spec documents

- **`spec/SHELL.md`** (new companion, ~250 lines; the owner of both targets, as BINARY.md owns `canon-bin/1`):
  §1 scope; §2 the files (marker, directive line, layout, order); §3 the shell form of each type (§2.2's
  table); §4 names (§3.1, the reserved list as data); §5 quoting (§4.1) and rule B (§4.3, with the measured
  reader table as its rationale); §6 sourcing (§7); §7 diagnostics; §8 byte-exact samples (§3.3's).
- `spec/CODEGEN.md`: §2.1 table rows `bash` and `env` (`out` file, options `values`, `prefix`) and the
  `once` sentence; §2.3 files table; §2.4 marker table (`.sh`, `.env`) and the overwrite pattern; §2.9's
  "no output as input"/stray mentions as needed; §12 rows.
- `spec/WIRE.md`: none (§7.2's float text and §5.5.2's `upper_snake` are cited, not changed).
- `SPEC.md` §14 (emit summary), `CLI.md` (`--target`, listing order), `spec/GRAMMAR.md` (line 630's target
  words; §7.1 `out_templates`), `spec/API.md` (B1b, the `Target` constants), `spec/LOCK.md` §7 (a row: shell
  files write retired entries, flagged in `<N>_RETIRED`), `spec/IMPLEMENTATION-PLAN.md` (§3 row `gen/sh`,
  `testkit/shell`; §4.5 review-rule notes; §7.7 the fuzz target; §7.8 toolchains: bash, dash), `README.md`
  (document map row), `DECISIONS.md` (the items), `spec/ERRORS.md` (rows below).

### 8.3 Diagnostics (by meaning; numbers are S2's)

| Kind | Meaning | Variants | Where |
|---|---|---|---|
| **new error code, type level** (beside `E8151`) | a selected `const` or `let` whose type has no form in this shell target; the message names the part and the way out (`values` without it, or a projecting `let`) | `variant`, `nested` (a collection inside a collection element), `collectionEnv` (any collection in `env`), `noWire` (`Range`, function, `Pair`, kind, `Define`) | ir, stage E |
| **new error code, value level** (beside `E8102`) | a value with no shell form: names the value path | `nul` (U+0000), `envChar` (rule B's character, named), `envEnd` (white space or U+FEFF at an end), `envLine` (a line past 65,535 bytes), `emptyKey` (a map or table key `""`, bash), `int64` (an integer outside signed 64-bit) | ir, stage E (values are evaluated there; `canon check` reports it) |
| **new warning code** | a bash file writing more than 100,000 array elements: the count and "≈3 µs and ≈150 bytes per element each time it is sourced" | — | ir |
| `E8005`, new variant `shell` | two declarations or fields whose shell names are equal in one file | — | ir |
| `E8011`, new variants | `shellName` (not `[A-Za-z_][A-Za-z0-9_]*`), `shellReserved` (in the reserved list or prefixes; way out `prefix`) | | ir |
| `E8009`, new variants | `prefix` (not `""` or `[A-Z][A-Z0-9_]*`), `shOut` (a `bash` `out` not ending `.sh`), `envOut` (an `env` `out` not ending `.env`) | | check |
| `E8002` `once` | covers `bash` and `env` (one each per package) | — | check |
| `E8003` `target` | the template's target list gains `bash` and `env` | — | check |
| `E1019` | `out_templates` variants for `.sh` / `.env` templates | | project |
| `E8001`, `E8029`, `W8030`, `E8152`, `E8026`, `E8027`, `W8031` | apply unchanged to the new files | — | build, ir |

### 8.4 Tests in `make check`

- **Precedent for shelling out**: `internal/testkit/cxx` (g++/clang++, `CANON_REQUIRE_CXX`) and
  `internal/testkit/tsc` (node and tsc, `CANON_REQUIRE_TS`) find a tool on `PATH`, skip without it and fail
  when the variable is set; `internal/gen/cpp/compile_test.go` and `internal/gen/ts/toolchain_test.go` use
  them. `testkit/shell` does the same for bash and dash (on every Linux CI image; dash on Debian/Ubuntu).
- `internal/gen/sh`: table tests per SHELL.md rule (each names it); goldens of small fixtures; a **run test**
  that sources each generated fixture in bash (and the scalar-only ones in dash), inside a function and twice,
  prints every name NUL-delimited and compares with the IR values — the P1 fuzzer's reader, ported; the
  hostile-fragment corpus of `fuzzq` as a table; a native **`FuzzBashQuote`** (IMPLEMENTATION-PLAN §7.7) whose
  oracle is a Go reader of POSIX single quotes, plus bash when `testkit/shell` finds it.
- Rule B: a table test with one row per character class of §4.3's table, citing the reader that disagrees.
  The nine-reader probe is **not** in `make check` (Docker, systemd and node packages are machine facts):
  it stays an opt-in check (open point 9), like `testdata-real/`'s targets.
- `internal/ir`: one `testdata/findings/<CODE>_<n>.txtar` per new code and variant; the reserved list
  compared with `compgen -v` of the bash on `PATH` (gated by `testkit/shell`).
- **ShellCheck is not run** in `make check` (11.9 GB on the real table; the directive disables it anyway).
- Determinism: the example's goldens under `GOMAXPROCS=1` and `8` (IMPLEMENTATION-PLAN §7.5) as for every
  output.

### 8.5 The example and the guide

- `examples/features/shell/`: a package with scalar `const`s (string with a quote, a `$`, a newline, a
  `Duration`, a `Float`), a service-config record with an optional `none` and an `input` field, a small table
  with a retired entry, a map of scalars and a list of records; `emit bash { out: "out/shell.sh" }` and
  `emit env { out: "out/app.env", values: [...scalars...], prefix: "APP_" }`; goldens by `-update`; a test
  that sources `out/shell.sh` in bash and checks a few names; MANIFEST; the refusals as txtar cases, not
  dirty fixtures (DOCTRINE §4).
- Guide `emit.md`: "Shell and env files": what each target writes, the name rule, `none` as `unset`, the
  bash ≥ 4.2 requirement, `. ./x.sh`, "never `source` an env file", the consumer pitfalls of §7, the cost
  rule of §6; `index.md`'s topic row mentions bash and env.

### 8.6 Units

In the style of ADR-0028 §15.2: one unit, one package or one document; opus where the unit changes what a
generated file holds or what the build refuses, sonnet for tests, wiring, examples and the guide.

| Wave | Unit | Package or document | Acceptance (one line) | Tier | After | Size |
|---|---|---|---|---|---|---|
| S1 | SPEC-SH (orchestrator) | `spec/SHELL.md` new; pointers in CODEGEN §2.1/§2.3/§2.4/§12, SPEC §14, CLI.md, GRAMMAR (line 630, §7.1), API.md B1b, LOCK.md §7, IMPLEMENTATION-PLAN §3/§4.5/§7.7/§7.8, README; DECISIONS items | the documents say §2–§7 of this report, the samples byte-exact | orchestrator | — | M |
| S2 | ERRORS-SH (orchestrator) | `spec/ERRORS.md` | rows and templates for §8.3's three new codes (10 variants) and the 8 new variants of `E8005`, `E8011`, `E8009`, `E1019` | orchestrator | S1 | S |
| 1 | DIAG-SH | `internal/diag` | `codes.go` regenerated; diag tests green | sonnet | S2 | XS |
| 1 | TESTKIT-SHELL | `internal/testkit/shell` (new) | `Find(t)` locates bash, dash, busybox; skips, or fails under `CANON_REQUIRE_SHELL`; Example | sonnet | S1 | XS |
| 2 | CHECK-SHEMIT | `internal/check` | `emit bash`/`emit env` options typed; `E8009` `prefix`, `shOut`, `envOut`; `E8002` `once`; `E8003` list; `values` names a const for these targets; a txtar per variant | sonnet | DIAG-SH | S |
| 2 | PROJECT-SHTPL | `internal/project` | `out_templates` takes `bash` (`.sh`) and `env` (`.env`); `E1019` variants with txtar | sonnet | DIAG-SH | XS |
| 3 | IR-SHPLAN | `internal/ir` | `TargetBash`, `TargetEnv`, `Emit.Prefix`, const selection; stage-E shape rule, name plan (`E8005` `shell`, `E8011` `shellName`/`shellReserved`), value walk (`nul`, `envChar`, `envEnd`, `envLine`, `emptyKey`, `int64`), large-file warning; a txtar per code and variant; reserved list vs `compgen -v` (gated) | **opus** | CHECK-SHEMIT, TESTKIT-SHELL | M |
| 4 | GEN-SH | `internal/gen/sh` (new) | `Generate`/`Paths` for both targets; SHELL.md §8's samples byte for byte; element-wise arrays with `unset`; header lines; `FuzzBashQuote` (Go single-quote reader as oracle); rule tests citing SHELL.md | **opus** | IR-SHPLAN | M |
| 4 | API-SH | `api` | `TargetBash`, `TargetEnv` and the map; B1b test | sonnet | IR-SHPLAN | XS |
| 5 | GEN-SH-RUN | `internal/gen/sh` (test files only) | fixtures sourced in bash (in a function, twice) and dash (scalars only): every name read back NUL-delimited equals the IR value; `fuzzq`'s hostile corpus as a table; the bash version logged | sonnet | GEN-SH, TESTKIT-SHELL | S |
| 5 | BUILD-SH | `internal/build` | generators, path namers, target words; the `#` marker for overwrite (`E8001`) and strays (`E8029`/`W8030`) on `.sh`/`.env`; tests | sonnet | GEN-SH | S |
| 6 | CLI-SH | `internal/cli` | `--target bash\|env`, listing order, help text; tests | sonnet | API-SH, BUILD-SH | XS |
| 7 | EX-SHELL | `examples/features/shell` (new) | goldens by `-update`, diff read; a test sources the bash golden; MANIFEST, `findings.txt` | sonnet | CLI-SH | S |
| 8 | GUIDE-SH | `internal/cli/guide` | `emit.md` section "Shell and env files", `index.md` row; guide tests green | sonnet | EX-SHELL | XS |

**12 units: 2 opus (IR-SHPLAN, GEN-SH), 10 sonnet**, plus S1 and S2 by the orchestrator, and the usual
post-wave cleanup delegation (`dup-in-repo`). Owed after 0.5.1 (not a unit): an opt-in `env-readers` check
running P1's nine-reader probe where Docker, compose, systemd and node dotenv exist.

---

## 9. Open points for the orchestrator (each with P1's recommendation)

1. **The env string rule.** B (dotenv-portable: Docker, compose, systemd, node dotenv, godotenv, gotenv agree;
   interior spaces and `; & | < > ( ) ~` allowed; unsafe to `source`) or A (also POSIX-sh-safe; refuses
   82% of real label strings). **Recommend B**, with the guide's "never source an env file" and the `bash`
   target as the shell's file. Rejected middle grounds: an option (`sourceable: true`) — two rules behind one
   target for a point release.
2. **`Duration`**: integer milliseconds (recommend) vs honouring `@json(unit:)` vs Canon's text form.
3. **Default selection**: every public const and let (recommend; 194 of 5,550 real consts are collections and
   would need `values`) vs lets only by default.
4. **Variants** refused in 0.5.1 (recommend); the static-name design (`N_KIND` + every case's leaves) is
   recorded for later.
5. **No name override** (`@bash(name:)`/`@env(name:)`) in 0.5.1 (recommend): `prefix` and naming the
   declaration reach every Docker name; an override adds an annotation family to four documents.
6. **No bash version guard** in the file (recommend): the shell's own error names the line.
7. **A stray hidden `.env`** is not seen by the stray scan (which skips hidden files): accept and document
   (recommend; `canon` never deletes a stray anyway) vs teach the scan the name `.env`.
8. **Frozen contracts**: `ir.Target`, `ir.Emit.Prefix` and `api`'s `Target` constants change under
   IMPLEMENTATION-PLAN §4's review rule, as `TargetBin` did (recommend); CLAUDE.md names `api/canon.go`
   among the "ask Louis" contracts outside that rule.
9. **The nine-reader probe** as an opt-in target: owed after 0.5.1 (recommend), P1's tools are the record.
10. **The large-file warning** at 100,000 array elements, no error (recommend).
11. **Retired entries** written, flagged in `N_RETIRED` (recommend; LOCK.md §7 says every output) vs left out.
12. **`Bool`** as `true`/`false` (recommend) vs `1`/`0`.
13. **ShellCheck directive** `disable=all` (recommend; ShellCheck ≥ 0.8) vs the explicit 0.11 list.
14. **Language version** `canon: "0.2"` unchanged (recommend: the targets are additive, as `emit bin` was in
    0.5 per ADR-0028 §14); not checked against every DECISIONS rule on target words.
15. **Target words** `bash` and `env` (recommend; `env` is only a contextual keyword after `from`) vs `sh`
    (would promise POSIX) or `dotenv`.

## 10. Not verified

- bash 3.2 and 4.2–5.0 (no binary here): the 4.2 floor is from the documented constructs, not a run;
  bash 5.2.21 is present but was not fuzzed.
- python-dotenv, Podman's `--env-file`, kustomize/Kubernetes env files, Docker Desktop on other OSes;
  `docker run` itself (it shares `docker create`'s parser); systemd's line limit.
- The prototype reads `emit json` data files, not the IR: Float and Int texts are identical bytes there (WIRE
  §7.2), but enum, ref and `Duration` mapping, `input` skipping, const selection and the type-level shape rule
  are specified, not exercised. Its names use the JSON wire names of `items` (`dwItemKind1`), so real byte
  counts will differ slightly with Canon names.
- CPU numbers on a machine at load 9–11: ±20%; RSS is stable.
- No collision or reserved-name count on the real project (needs the IR's Canon names).

## 11. Commands and files

All under `/var/tmp/canon-05x-plan/P1/` unless absolute.

```sh
# real data
cp -r /var/tmp/canon-05x-plan/measure/proj/Resource/Config proj/Resource/   # + Source/Config/Sys_*.h, Source/Tools/mountvfx
# items/p1emit.canon, services/admin/p1emit.canon: emit json { out: "p1json/", values: [...] }
cd proj/Resource/Config && /usr/bin/time -f 'TIME %M KB %e s %U user-s' nice -n 19 /var/tmp/canon-05x-plan/bin/canon build items services.admin   # build1.log
cp proj/Resource/Config/{items,services/admin}/p1json/*.json data/
# prototype
cd proto && go test ./shq/ && go build -o ../bin/{fuzzq,envprobe,emitsh,envstat} ./cmd/<name>
cd proto-dotenv && GOFLAGS=-mod=mod GOPROXY=off GOSUMDB=off go build -o ../bin/p1dotenv .
localedef -i zh_CN -f GBK locales/zh_CN.GBK   # and zh_TW BIG5, ja_JP SHIFT_JIS
# quoting proof
bin/fuzzq -n 2000 -seed 7 (fuzzq-seed7.txt) ; bin/fuzzq -n 2000 -seed 11 (fuzzq-seed11.txt) ; bin/fuzzq -n 2000 -seed 31 (fuzzq-elements-seed31.txt)
bin/fuzzq -only docker -n 300 -seed 23 (fuzzq-docker-elements.txt) ; bin/fuzzq -only docker -compound -n 60 -seed 23 (fuzzq-docker-compound.txt)
bin/fuzzq -n 20 -naive dq|noesc -dir fuzzmut
ctlesc/: python generator, docker run … bash reader.sh ./{compound,element,scalar}.sh {l,a,s}
# env
bin/envprobe > envprobe-chars.txt ; bin/envprobe -accepted 400 > envprobe-accepted.txt ; bin/envprobe -accepted 300 -loose > envprobe-loose.txt
bin/envstat data/*.json > envstat.txt
probe/L65535.env…L65537.env with docker create and bin/p1dotenv (the line limit)
# emit and measure
bin/emitsh -form assoc|flat|env [-lines|-elements] -src <dir>/ -o out/<v>.<form>.sh data/<v>.json
./measure.sh bash out/*.sh ; ./measure.sh dash ./out/itemTexts.flat.sh ; bash lookup.sh ./out/items.{assoc,flat,elements}.sh assoc|flat
scale/gen.py R F scale/t_RxF.sh ; ./measure.sh bash ./scale/t_*.sh   (measure-scale.txt; the 195 MB of t_*.sh were deleted after, regenerate with gen.py)
shellcheck probe/sc-all.sh, sample/*.sh ; /usr/bin/time shellcheck on out/items.assoc.sh, out/itemTexts.assoclines.sh
```

Result files: `build1.log`, `fuzzq-*.txt`, `measure-assoc.txt` (transcribed lookups and ShellCheck costs), `envprobe-*.txt`, `envstat.txt`, `measure-*.txt`, `out/`,
`sample/`, `ctlesc/`, `probe/`. The `envwork/` directory holds the 32 files sh created while sourcing rule-B
env files.
