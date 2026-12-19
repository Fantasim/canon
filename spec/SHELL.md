# Canon shell and env files

Status: **normative** companion of [SPEC.md](../SPEC.md). Defines the files `emit bash` and `emit env` write: which
values they hold, the names and forms of their variables, the quoting, and what a reader may rely on.

**An env file is never sourced.** `emit env` writes a file for Docker `--env-file`, docker compose `env_file`, systemd
`EnvironmentFile=` and the dotenv libraries (§9). Its strings are not quoted for a shell: `. ./app.env` or
`set -a; . ./app.env` in sh or bash runs or redirects whatever a value's space, `;`, `&`, `|`, `<` or `>` says. A shell
script reads the file of `emit bash`.

Owned rules: SH-01..SH-26.

Related documents:

| Document | What this document assumes from it |
|---|---|
| [WIRE.md](WIRE.md) | the values written (§5); wire names and the `upper_snake` conversion (§5.5.2); enum wire values (§5.3); number text (§7.2); map keys (§5.8); refs, assets, unions and dependent types (§5.9) |
| [CODEGEN.md](CODEGEN.md) | the typing of emit options, copies, templates and `out` rules (§2.1); output files, markers, ownership and strays (§2.3, §2.4); declaration order (§2.7); `E8005` and `E8011` (§3.5) |
| [LOCK.md](LOCK.md) | retired entries in every output (§7) |
| TYPES.md | integer and `Duration` ranges (§7.2) |
| [API.md](API.md) | a field renamed by `canon edit` keeps its wire name (E34); generated names follow a rename at the next build (E36) |
| [ERRORS.md](ERRORS.md) | the messages of §11's codes |

Words: **must** and **is an error** are requirements. A code in brackets is the diagnostic emitted when a requirement
is broken; §11 lists them.

## 1. Terms

- **Selection**: the declarations an emit writes (SH-04).
- **Shell form** of a type at a name `N`: the variables a value of that type writes, with their names (SH-08).
- **Leaf**: a scalar reached from a declaration through record fields, and at most one collection (SH-08).
- **Name**: a full variable name the file writes, its prefix included (SH-14).
- **Element assignment**: one line `N[i]=…` or `N['k']=…` (SH-20).

## 2. The emits

**SH-01. Declaration.**

```
emit bash { out: "<file>.sh", values: [d1, d2, …], prefix: "<PREFIX>" }
emit env  { out: "<file>.env", values: [d1, d2, …], prefix: "<PREFIX>" }
```

- Options: `out` (required, `E8009` `missing`), `values` and `prefix` (optional). Any other option, `mode` included, is
  `E8003` `option`. The options are typed as CODEGEN.md §2.1 types every emit's: nothing in them is evaluated or
  resolved in scope; `prefix` is a constant string (`E1132` for an interpolation, `E8009` `kind` for another kind of
  value); an option given twice is `E8009` `optionTwice`.
- A package has at most one `emit bash` and one `emit env` (`E8002` `once`, CODEGEN.md §2.1).
- `out` is a constant string, or a root name with a `bash` or `env` template of `out_templates` (CODEGEN.md §2.1,
  "Templates"), or a non-empty list of them. Each entry is a copy (CODEGEN.md §2.1, "Copies"; DECISIONS 229): the same
  file, byte for byte, written at that place. Every rule of CODEGEN.md §2.1 and §2.4 that judges an `out` entry judges
  each entry once expanded: `outChars`, `outEmpty`, `outRoot`, `outTemplate`, `outQuoted`, `E8152`, `E8026`, `E8027`,
  `E8028`, absent and consumer roots, and ownership (SH-05).

**SH-02. File names.** The last segment of each `out` entry, once expanded:

- `bash`: ends in `.sh`, has at least one character before it, and does not start with `.` (`config.sh`) [`E8009`
  `shOut`]. A hidden file escapes the stray scan (below), and a script's file has no reason to hide;
- `env`: is `.env`; or `.env.` followed by one or more of `A-Z a-z 0-9 _ -` (`.env.production`, compose's
  convention); or ends in `.env`, has at least one character before it, and does not start with `.` (`app.env`)
  [`E8009` `envOut`]. `.env` and `.env.<word>` are the exception because they are the names their readers look for.
  `<word>` is never `canon-tmp`: `.env.canon-tmp` ends in the staging suffix and is the fixed staging name of a
  file named `env` (DECISIONS 351), so the build could not tell it from its own staging file (DECISIONS 715). A
  template is not judged on this word: its expansion is (`E8009` `envOut`), as for every hidden name.

The forms are case-sensitive, as CODEGEN.md §2.1's `.ts` is: `App.ENV` is `envOut`. A template of `out_templates`
(GRAMMAR.md §7.1) has two placeholders (`internal/project/constants.go:136`): `{dir}`, the package path with `.`
replaced by `/`, and `{dotted}`, the package path as written (`internal/project/templates.go:53-54`). A package path's
segments are identifiers, so `{dir}` expands to identifiers and `/`, `{dotted}` to identifiers and `.`, and neither
starts with `.`. The template's last segment is judged on its fixed text, a placeholder standing for one or more of
those characters and **never supplying an ending**: a `bash` template's last segment ends in `.sh` written as text
after at least one character (`{dotted}.sh`); an `env` template's is `.env` or `.env.<word>` written as text, or ends
in `.env` written as text after at least one character (`{dotted}.env`). Otherwise it is `E1019` `sh` or `env`:
`{dir}` alone is refused, and so is `{dotted}` alone, even for a package whose last segment is `env` (`config.env`
would expand to a valid name), since one template serves every package under its root. Each `out` entry's expansion
is then judged as above (`E8009` `shOut`, `envOut`).

A file named `.env` or `.env.<word>` is hidden. `canon build` writes and owns it as any other output (SH-05), and never
takes it for one of its own staging files (whose names end in `.canon-tmp`). The stray scan of CODEGEN.md §2.4 skips
hidden files, so a `.env` that no emit writes any more is never reported (`E8029`, `W8030`): delete it by hand.

**SH-03. `prefix`.** A constant string, `""` (the default) or matching `^[A-Z][A-Z0-9_]*$` [`E8009` `prefix`]. It is
prepended to every name as written, so the user chooses the separator: `prefix: "RS_"` gives `RS_CONFIG_SERVER_PORT`.
Upper case because every name SH-14 derives is upper case: a prefix of the same case keeps one convention in the
file, never starts with a digit, and holds no character a reader of §9 refuses in a name.

**SH-04. Selection.**

- `values` lists public top-level `let`s **and `const`s** of the package, each once [`E8009` `valuesTwice`]; a name
  that is neither is `E8009` (`shellValues`), and an empty list is `E8009` `valuesEmpty`: omit `values` to mean every
  declaration (DECISIONS 319). For every other target `values` lists `let`s only (CODEGEN.md §2.1).
- Without `values`, the selection is every public `const`, then every public `let`, each in declaration order
  (CODEGEN.md §2.7: files of the package in byte order of their path, then source order). With `values`, its order.
- Never written: types, functions, `$fns` and the `$` results of export functions, `input` fields (they have no value
  in the build, WIRE.md §5.5.4), `local` declarations. `@deprecated` fields are written.
- A selected declaration may hold records, enums and refs of other packages. The file holds data and never a type, so
  those packages need no emit of this target (no `E8004`).
- **An emit that writes nothing is refused** [`E8009` `shellEmpty` (new variant), at the target word; the way out is
  to remove the emit], as `E8009` `textEmpty` and `definesEmpty` refuse theirs (DECISIONS 25). "Writes nothing" is
  judged on types, never on values, by `check` from the declarations' types: the emit's name plan (§5) holds no name,
  because the package has no public `const` or `let`, or because every selected declaration's form writes nothing (a
  record whose every field, recursively, is an `input`). A type-level refusal wins: `check` counts every other
  declaration as writing a name, so a declaration SH-13 refuses gives its `E8019` (or `E8151`) alone, never
  `shellEmpty` too. An emit whose plan holds names writes them whatever the values: an `env` emit whose values are all `none` writes its header line
  alone.

## 3. The file

**SH-05. Header lines and ownership.**

- Line 1 of both files: `# GENERATED by canon from <dir>/. DO NOT EDIT.`, `<dir>` as CODEGEN.md §2.4 says (the package
  directory relative to the project root, `/`-separated). It is the form of `canon.outputs`' marker (DECISIONS 326).
  Every reader of SH-26 reads it as a comment.
- Line 2 of a `bash` file: `# shellcheck shell=bash disable=all`. A data file has nothing to lint, and the checks a
  literal value triggers grow with ShellCheck's versions (SC1003, SC1112, SC2016, SC2034, SC2088 in 0.11.0); ShellCheck
  0.8 and later read the directive. A consumer's own script, checked with `shellcheck -x`, keeps its own findings.
- `canon build` overwrites an existing output of either target only if its first line matches
  `^# GENERATED by canon\b.* DO NOT EDIT\.$`; otherwise `E8001`, and nothing is written: delete or move the
  hand-written file, since neither target's file is ever adopted (`--adopt` refuses it). `canon.outputs` never lists
  one.
- In the stray scan (CODEGEN.md §2.4; DECISIONS 356), a regular, non-hidden file whose name has one of SH-02's forms
  and whose first line matches `^# GENERATED by canon from (.+)/\. DO NOT EDIT\.$` carries a marker naming the package
  of that directory. A `#` first line on any other file is no marker: a package's `canon.outputs` is never a stray.
- A marker is forgeable (DECISIONS 356): a hand-written `*.sh` or `*.env` whose first line is the marker is taken for
  generated, overwritten when an emit writes its path, reported as a stray (`E8029`, `W8030`) when none does, and never
  deleted.

**SH-06. Layout and determinism.** Strings are written as their UTF-8 bytes. Every line ends in `\n`, never CR LF, and
the file ends with exactly one `\n`. One assignment or command per line; a quoted string holding a line break continues
over the following lines. No blank line and no comment beyond SH-05's. The bytes are a function of the selection's
values, their types, the emit's options and `<dir>`: no clock, no environment, no absolute path, no map iteration
order; every copy and every machine writes the same bytes.

**SH-07. Order.** Declarations in SH-04's order. Within one, its names in the order of its shell form: a record's
fields in declaration order, depth first; for a collection, its `_KEYS` or `_LEN` name first, then its arrays in leaf
order, then `_RETIRED`. Inside an array, elements in entry order: a table's entry order (retired entries included), a
keyed list's or a list's order, a map's insertion order.

## 4. Shell forms

**SH-08. The rule.** The shell form of a type at the name `N`:

- a **scalar** (SH-09) is one variable `N`;
- a **record** is the shell forms of its fields at `N_<F>` (SH-14), in declaration order, `input` fields left out; a
  record with no written field writes nothing;
- in **`bash` only**, a **collection** whose elements are scalars, or records each of whose leaves is a scalar, is
  arrays (SH-11). At most one collection lies on any path from a declaration to a leaf;
- everything else has **no shell form** (SH-13).

**SH-09. Scalars.**

| Canon | `bash` | `env` |
|---|---|---|
| `Bool` | `true` or `false`, bare | the same |
| every integer type | decimal, `-` for a negative, as WIRE.md §7.2; bare | the same |
| `Float`, `Float32` | WIRE.md §7.2's text (`0.1`, `1e+21`, `5e-324`; `-0` is `0`); bare | the same |
| `Duration` | its integer count of milliseconds; bare | the same |
| `String` (refined or not), an asset (its path, WIRE.md §5.9) | quoted (SH-19) | unquoted (SH-23) |
| an enum member | its wire value (WIRE.md §5.3: its name, its `= "…"` string or its `@json("…")` name), as a string; never its code, `@json(codes)` included | the same, unquoted |
| a literal union | the literal, as a string, or the base type's form | the same |
| a `ref` | its key, as a string: a table's or define table's entry key; a keyed list's key field read to its chain's leaf (WIRE.md §5.9, DECISIONS 456), an integer in decimal; a coded table's key, never its code | the same, unquoted |
| a dependent type | the form of the selected branch (a branch is a scalar, `String`, enum or `ref`, `E8017`); a `Never` branch is `none` | the same |
| `T?` holding `none` | SH-10 | SH-10 |

The JSON-only annotations `@json(int)`, `@json(unit:)`, `@json(codes)`, `@json(bits)` and `@json(none:)` change
nothing here. A number is read by shell arithmetic (integers), `awk` and `printf '%f'`; `bc` does not read `e`-notation.

**SH-10. `none`.** In `bash`, a `none` at `N` is `unset` of every name the type's form writes at `N` (each leaf of a
record; a collection's arrays and its `_KEYS`, `_LEN` and `_RETIRED`), one line each, so a newer file sourced over an
older one leaves no stale value of a name that kept its shape. A name whose shape changed from an array to a scalar
between two builds keeps the old elements above index 0 (bash assigns `N=x` to `N[0]`, and to the key `0` of an
associative array): a script that sources a newer file over an older one starts a fresh shell or unsets those names
first. Inside an array, a `none` element, a `none` leaf of an element and a `none` record element are absent from the
arrays they would fill (an absent index, an absent key); `_KEYS` still lists the entry and `_LEN` still counts it. In `env`, a `none` writes no line. A reader writes `${N-default}`, `${N+set}`, and
`${N-}` under `set -u`.

**SH-11. Collections (`bash` only).** For a collection at `N`:

| Type | Names written, in order |
|---|---|
| `[S]`, `S` a scalar (`S?` allowed) | `N_LEN`: the element count, a scalar; `N`: an indexed array, element `i` at index `i` |
| `{K: S}`, and `{e in t: D(e)}` whose type function's branches are scalars | `N_KEYS`: an indexed array of the keys, in insertion order; `N`: an associative array, key → value (a dependent value's selected branch, SH-09; a `Never` branch is `none`, an absent key) |
| `table R`, `stable table R` | `N_KEYS`: an indexed array of the entry keys, in entry order, retired entries included; one associative array per leaf of `R` at `N_<LEAF>`, keyed by entry key; `N_RETIRED`: an associative array, retired key → `true` |
| `[R] keyed by f`, `{K: R}`, `{e in t: R(e)}` | `N_KEYS`; one associative array per leaf of `R`, keyed by the entry's key |
| `[R]` | `N_LEN`: the element count, a scalar; one indexed array per leaf of `R` at `N_<LEAF>`, element `i` at index `i` |

- A key is written as a string (SH-19) in `_KEYS` and in every subscript: a table's or define table's entry key; a
  keyed list's key field read as SH-09 reads a value; a map key by its key type, as SH-09 writes a value of that type
  (`String` verbatim, an integer in decimal, an enum's wire value and never its code, `@json(codes)` included, a
  `ref`'s key, a literal union's literal or base, a dependent key's branch).
- Every plain list, `[S]` as `[R]`, its elements optional or not, writes `N_LEN`: one rule, and an array may be
  sparse (SH-10), so `[1, none]` and `[1]` differ only there. A keyed list `[R] keyed by f` is keyed, not indexed: it
  writes `N_KEYS` and no `_LEN`. `_KEYS` arrays are dense and get no `_LEN` (`${#N_KEYS[@]}` counts them).
- An index is written in decimal, bare.
- An empty collection declares its arrays empty; `N_LEN=0`.
- `R` may nest records: a leaf `a.b` of `R` is at `N_A_B` (SH-14).

**SH-12. Retired entries** (LOCK.md §7). A table's retired entries are written like live ones, in `N_KEYS` and in every
leaf array, and `N_RETIRED` holds `true` under each retired key. A table always writes `N_RETIRED`, empty when no entry
is retired: names depend on types, never on data (SH-18). `for k in "${N_KEYS[@]}"; do [ -n "${N_RETIRED[$k]-}" ] &&
continue; …; done` reads the live entries.

**SH-13. No shell form.** A selected declaration whose type has a part below is refused at the type level in stage E,
at the declaration, naming the part and the way out; `canon check` reports it without evaluating.

| Part | `bash` | `env` | Finding | Way out |
|---|---|---|---|---|
| a variant, anywhere | none | none | `E8019` `bash` / `env` | a record with an enum field and optional fields; or leave the declaration out of `values` |
| a `Case` type (`V.c`, TYPES.md §2): a variant's value, written with its tag (WIRE.md §5.6) | none | none | `E8019` `bash` / `env`, as a variant | a record holding the case's fields; or leave it out of `values` |
| a collection inside an element of a collection (`[[T]]`, `{K: [T]}`, a list field in a table's record, a table field in a list's element) | none | none | `E8019` `bash` / `env` | a `let` that projects what the script needs into one level (`let itemNames: {ItemId: String} = …`); or leave it out of `values` |
| any list, map, keyed list or table | SH-11 | none | `E8019` `env` | `emit bash`; a `String` `let` built with `join`; or leave it out of `values` |
| a record reachable from its own fields (`record R { next: R? }`): its name plan has no end, since names depend on types (DECISIONS 707) | none | none | `E8019` `bash` / `env` | hold the link as a `ref` into a table, which writes a key; or leave the declaration out of `values` |
| `Range`, a function type, `Pair`, a variant kind, the `Define` record of `load.defines` or a define table | none | none | `E8151` `shell` (new variant), as WIRE.md §5.9 refuses them in JSON | leave it out of `values` |

`E8019`'s kinds (ERRORS.md §1.4), what / way: a variant, `ShellVariant` / `WayShellVariant`; a `Case` type,
`CaseField` / `WayShellCase`; a collection inside an element, `ShellNestedCollection` / `WayShellNestedCollection`; a
collection under `env`, `ShellCollection` / `WayShellCollection` (only `env` reports it); a record that contains itself,
`RecordFieldCycle` / `WayShellRecordCycle` (DECISIONS 714). For SH-04, `check` counts such a record as writing a name.

A `ref` into a define table is a key and is written. Why: a variant's names would depend on its active case, and the
static form that avoids it (the tag at `N_KIND` and the union of every case's leaves) is new surface for a point
release (out of 0.5.1, with its trigger); bash has one array level; an `env` value is one string, and writing a
collection into it needs a separator and an escaping that Canon would choose silently. The walk of a declaration's type
stops at the outermost part that has no form: a `Range` inside a list under `env` is the list's `E8019` `env`, and
nothing below it is judged. So a record that reaches itself through a list or a map meets the collection row first
(`record R { kids: [R] }` is the nested-collection row in `bash`, the collection row in `env`), and DECISIONS 714's
row is met only through records and optionals.

## 5. Names

**SH-14. Derivation.** `U(x)` is WIRE.md §5.5.2's `upper_snake` conversion of the text `x`: its steps 1-3 split `x`
into words (`_` dropped, boundaries by letter case and digits), and the words, their ASCII letters upper-cased, are
joined with `_`. `maxQuestsPerStyle` gives `MAX_QUESTS_PER_STYLE`, `HTTPServer` `HTTP_SERVER`, `_private` `PRIVATE`,
`JWT_CLOCK_SKEW` itself.

- A selected declaration `d` is at `N = prefix + U(d's name)`. A declaration has no wire name; its Canon name is used.
- A record field is at `N + "_" + U(w)`, `w` the field's wire name (WIRE.md §5.5.2: its `@json("…")`, else its Canon
  name under the nearest `@json(case:)`, else its Canon name): `heal: Int @json("nHeal")` under `POTION` is
  `POTION_N_HEAL`. A leaf of a collection's element record is named the same way below the collection's `N`.
- The collection names add `_KEYS`, `_LEN` and `_RETIRED` to `N` (SH-11).

**SH-15. A name is an identifier.** Every name matches `^[A-Za-z_][A-Za-z0-9_]*$`:
- a name that starts with a digit or is empty comes from the declaration segment (`_1x` gives `1X`) [`E8011`
  `shellName`, a new variant because its way out is a `prefix`, or another declaration name];
- a name holding another character comes from a wire name (`@json("max-hp")` gives `MAX-HP`; under
  `@json(case: kebab)` every field of two words or more does) [`E8011` `derived`, the existing variant, whose message
  and arguments fit]. The way out is `values` without the declaration, or a `let` that projects it: another wire name
  would change the JSON.

**SH-16. Collisions.** Every name one file writes is distinct, byte for byte [`E8005` `shell`, at the later of the two
in SH-07's order, naming both Canon origins; a variant of its own because `derived`'s message offers
`@{target}(name:)`, which these targets do not have]: `fooBar` and `foo_bar` (`FOO_BAR`); a `let aB` with a field `c` and a
`let a` with a field `bC` (`A_B_C`); a table `n` whose record has a field `keys` (`N_KEYS`). The way out: rename one
declaration, give one field another wire name, or leave one out of `values`. Names depend on the selection, the
declarations, their types and the prefix only, so `canon check` finds every collision without evaluating.

**SH-17. Reserved names.** The two targets refuse different names [`E8011` `shellReserved`, a new variant because
its way out names `prefix`], each for the harm its file can do:
- **`bash`**: the file is sourced into a running shell, so a name the shell, POSIX or the dynamic loader gives a
  meaning is refused (the way out is `prefix`): assigning `IFS`, `PATH` or `PS4` changes how the reading script runs,
  and the readonly ones abort the `source`. The list is data, sorted:

`BASH BASHOPTS BASHPID BASH_ALIASES BASH_ARGC BASH_ARGV BASH_ARGV0 BASH_CMDS BASH_COMMAND BASH_COMPAT BASH_ENV
BASH_EXECUTION_STRING BASH_LINENO BASH_LOADABLES_PATH BASH_MONOSECONDS BASH_REMATCH BASH_SOURCE BASH_SUBSHELL
BASH_TRAPSIG BASH_VERSINFO BASH_VERSION BASH_XTRACEFD CDPATH CHILD_MAX COLUMNS COMPREPLY COMP_CWORD COMP_KEY COMP_LINE
COMP_POINT COMP_TYPE COMP_WORDBREAKS COMP_WORDS COPROC DIRSTACK EMACS ENV EPOCHREALTIME EPOCHSECONDS EUID EXECIGNORE
FCEDIT FIGNORE FUNCNAME FUNCNEST GLOBIGNORE GLOBSORT GROUPS HISTCMD HISTCONTROL HISTFILE HISTFILESIZE HISTIGNORE
HISTSIZE HISTTIMEFORMAT HOME HOSTFILE HOSTNAME HOSTTYPE IFS IGNOREEOF INPUTRC INSIDE_EMACS LANG LANGUAGE LC_ALL
LC_COLLATE LC_CTYPE LC_MESSAGES LC_MONETARY LC_NUMERIC LC_TIME LINENO LINES LOGNAME MACHTYPE MAIL MAILCHECK MAILPATH
MAPFILE NLSPATH OLDPWD OPTARG OPTERR OPTIND OSTYPE PATH PIPESTATUS POSIXLY_CORRECT PPID PROMPT_COMMAND PROMPT_DIRTRIM
PS0 PS1 PS2 PS3 PS4 PWD RANDOM READLINE_ARGUMENT READLINE_LINE READLINE_MARK READLINE_POINT REPLY SECONDS SHELL
SHELLOPTS SHLVL SRANDOM TERM TIMEFORMAT TMOUT TMPDIR TZ UID USER`

and every name starting with `BASH_`, `COMP_`, `DYLD_`, `LC_`, `LD_` or `READLINE_`. Sources: bash 5.3's `compgen -v`
under `env -i` and its manual's "Shell Variables"; the variables dash and busybox sh set; POSIX's environment
variables (XBD 8); the dynamic loaders' `LD_` (glibc) and `DYLD_` (macOS). A test compares the list with `compgen -v`
of the bash on `PATH` under `env -i`: every name it prints that `U` can produce is in the list or under a prefix.
- **`env`**: the file sets the environment of a process, not a shell's variables, so only the names that change what
  that process executes are refused: `PATH`, and every name starting with `LD_` or `DYLD_` (`LD_PRELOAD`,
  `LD_LIBRARY_PATH`, `DYLD_INSERT_LIBRARIES`). The way out is `prefix`, or `values` without the declaration. `TZ`,
  `LANG`, `HOME`, `USER`, `TMPDIR` and the rest of `bash`'s list are names an env file legitimately sets (`TZ=UTC` for
  a container).

**SH-18. Stability.** A file's names are a function of its selection, the declarations, their types and the prefix,
never of values. A field renamed by `canon edit` keeps its wire name (API.md E34), so its names; a declaration renamed
changes its names at the next build, as file names do (API.md E36). A field with `@json(path:)` or `@json(pairs:)`
gets no positional wire name from E34 (a positional name beside `path:` is a GRAMMAR.md error), so its shell names
follow a rename: a known limit, stated in the guide. Canon judges each file alone: two files one script
sources may collide, and a `prefix` keeps them apart.

## 6. `bash`: quoting and arrays

**SH-19. Quoting.** A string `s` is written

```
quote(s) = "'" + s with each "'" replaced by "'\''" + "'"        ("" is written '')
```

- Every string is quoted, always, even when it needs nothing: strings, enum wire values, `ref` keys, asset paths,
  map and table keys. Integers, floats, durations and booleans are bare: their texts are made of `-0-9.e+` or are
  `true` and `false`, which no shell reads specially.
- Inside `'…'` neither POSIX sh nor bash gives any character a meaning; `'\''` closes the quote, writes an escaped
  quote and reopens. No `$'…'` (bash and ksh only), no `"…"` (where `$`, `` ` ``, `\` and `!` act).
- A line break and a CR are written as they are, inside the quotes.
- Legacy multibyte locales: the quote byte 0x27 is below every trail-byte range of GBK (0x40-0xFE), BIG5 (0x40-0x7E,
  0xA1-0xFE) and Shift_JIS (0x40-0xFC), so no byte before a quote can swallow it, and every `\` written follows a
  quote.
- A string holding U+0000 is refused (SH-25): a shell variable cannot hold it.

**SH-20. Arrays element by element.** An array at `N` is written

```
unset N
declare -ga N=()
N[0]='…'
```

(`declare -gA` for an associative array, its elements `N['key']=…`), and never by a compound assignment `N=( … )` or
`declare -gA N=( [k]=v … )`: bash 5.1.16 (Ubuntu 22.04, RHEL 9) drops a byte 0x01 that precedes 0x01 or 0x7F inside a
compound assignment, in values and keys alike. `declare -g` keeps the array global when the file is sourced inside a
function. `unset N` first lets a value whose array kind changed between two builds (a list that became a map) be
sourced over the old one, and drops stale elements; SH-10 says what a change from an array to a scalar leaves.

**SH-21. The POSIX subset.** A `bash` file none of whose selected declarations has a collection in its shell form holds
only SH-05's comments and lines `N='…'`, `N=<number or Bool>` and `unset N`. It is POSIX sh: dash and busybox ash
source it unchanged (§9). A later change that writes any other construct in such a file breaks this promise.

**SH-22. Nothing else runs.** Outside single quotes a `bash` file holds only names, `=`, `[` and `]` around a quoted key
or a decimal index, number and Bool texts, the words `unset`, `declare -ga` and `declare -gA`, `()`, and SH-05's
comments. It writes no `readonly` or `declare -r` (a second `source` would fail, and abort under `set -e`), no
`export` (the reader exports what it wants; arrays cannot be exported), no `eval`, no expansion, no command
substitution and no version guard (the shell's own error names the line).

## 7. `env`: values

**SH-23. Values (rule B).** Each variable is one line `N=<text>`, its text unquoted. A string is written only when it
holds none of the characters below; otherwise it is refused (SH-25). **Rule B is the strictest option** (DECISIONS
25), not the least set the readers force. Of P1's probes of the seven non-shell readers of §9
(`envprobe-chars.txt`): read otherwise by at least one of them are a value starting with `"` or `'`, a backtick pair
at its start (`` `x` ``), white space or U+FEFF at either end, and `$`, `\` or `#` anywhere (the table below); read
alike by all seven, and refused all the same so that one rule holds whatever a character's position, are a tab, `"`,
`'` or U+0085 inside, a trailing `"` or `'`, and a lone backtick at the start, inside or at the end (lines 7, 9, 22,
24, 85-87, 100, 106); not probed, and refused, are the other C0 controls (LF and CR end the line by the file's
format), DEL and the C1 controls other than U+0085:

- no C0 control (U+0000-U+001F, tab and line breaks included), no U+007F, no C1 control (U+0080-U+009F)
  [`envChar`];
- none of `"`, `'`, `` ` ``, `$`, `\`, `#`, anywhere [`envChar`];
- no character of Unicode's White_Space property, and no U+FEFF, as its first or last character [`envEnd`].

Every other character is written as it is: letters and digits of any script, interior spaces and other interior white
space, and `! % & ( ) * + , - . / : ; < = > ? @ [ ] ^ _ { | } ~`. The empty string is the line `N=`. Numbers and
Bools always pass. Why each class is refused, by the reader that reads it otherwise:

| Character(s) | Read otherwise by |
|---|---|
| space or tab at either end | compose, systemd, node dotenv, godotenv and gotenv trim it (only Docker keeps it) |
| U+00A0, U+0085, U+2028, U+3000 at an end | trimmed by some of compose, node dotenv, godotenv, gotenv |
| U+FEFF at an end | node dotenv (JavaScript's `trim()`) |
| a tab, U+0085 at an end | trimmed by compose, systemd, node dotenv, godotenv or gotenv |
| LF, CR | end the line (the format) |
| a tab, `"`, `'`, U+0085 inside; a trailing `"` or `'`; a lone backtick anywhere; other C0, DEL, C1 | read alike (probed), or not probed: refused by the strictest option (DECISIONS 25) |
| `"`, `'` at the start | compose, godotenv and gotenv refuse the file; systemd parses a leading quote (`"a` reads `a` and a line break) |
| a backtick pair at the start (`` `x` ``) | node dotenv 16 and 17 parse it as a quoted value (line 134) |
| `$` | compose expands `$x` and `${x}` (and reads `a$` as `a$$`); gotenv expands `$HOME` |
| `\` | systemd drops it (`a\nb` reads `anb`) |
| `#` | node dotenv 16 and 17 and gotenv cut the value there (`a#b` reads `a`) |
| a line of 65,536 bytes or more | Docker refuses the file; gotenv drops the variable (SH-24) |

**SH-24. Line length.** A line `N=<text>`, without its `\n`, is at most 65,535 bytes [`envLine`].

## 8. Values refused, and size

**SH-25.** Stage E walks the evaluated value of every selected declaration (EVALUATION.md §1), so `canon check`
reports these as `canon build` does, at the declaration, naming the part by its value path. Rule B is implemented
once, in that walk; the generator only writes what it passed.

- **One finding per field**, at its first place in walk order (SH-07's order), as `E8102` is reported (WIRE.md §5.1,
  DECISIONS 511): `items.itemTexts` holds 3,665 strings rule B refuses across its five string fields (`envstat.txt`);
  in a shape `env` could write, they would give at most five findings, one per field, each at its first row. A
  scalar declaration is its own field.
- **One finding per value**: when several apply to one string, `nul` wins, then `envChar`, then `envEnd`, then
  `envLine` (a U+0000 is also a C0 control; a leading tab or a trailing U+0085 is both a control and white space at an
  end; a refused string on an over-long line is refused for its character).
- **Types first**: a field whose type SH-13 refuses (`E8019`, `E8151`) is reported there, and its values are not
  walked.

| Finding | Target | When |
|---|---|---|
| `E8156` `nul` | both | a string, a key or an asset path holds U+0000 |
| `E8156` `emptyKey` | `bash` | a map or keyed-list key is the empty string: bash refuses an empty subscript (`bad array subscript`), and the rest of the line does not run |
| `E8156` `envChar` | `env` | a string holds a character SH-23 refuses; the message names it |
| `E8156` `envEnd` | `env` | a string starts or ends with white space or U+FEFF |
| `E8156` `envLine` | `env` | a line passes SH-24's 65,535 bytes; the message gives its length |
| `W8032` | `bash` | the file writes more than 100,000 element assignments; once per emit, at its target word, whatever its copies (they write the same bytes); the message gives the count and the measured cost, about 3 µs and 150 bytes per element each time the file is sourced. Never an error: the size is the reader's choice, and `emit bin` is the form for large data |

## 9. Readers and shells

**SH-26.** The floor of a `bash` file that holds an array is **bash 4.2** (`declare -g`; `declare -A` is 4.0), from the
documented constructs; it was run on bash 5.1, 5.2 and 5.3 only. A file that holds no array is POSIX sh (SH-21).

| Reader | Target | Status |
|---|---|---|
| bash 5.3.9 (`C`, `C.UTF-8`, `en_US.UTF-8`, `zh_CN.GBK`, `zh_TW.BIG5`, `ja_JP.SJIS`, `--posix`; the `en_US.UTF-8` run sourced twice inside a function) | `bash` | verified by fuzzing |
| bash 5.1.16 (sourced twice inside a function), bash 5.2.37 | `bash` | verified by fuzzing |
| bash 4.2 to 5.0; bash 5.2.21 | `bash` | not run |
| bash 3.2 (macOS's `/bin/bash`) | `bash` | a file with an array fails at `declare -g`; a file without one is POSIX sh; not run |
| dash 0.5.12 and the host's dash, busybox sh | `bash`, files without arrays | verified by fuzzing |
| zsh, ksh, fish, csh, PowerShell | — | not supported |
| Docker `--env-file` (Docker 29.6.2), docker compose `env_file` (v5.3.1), systemd `EnvironmentFile=` | `env` | verified on the character table of SH-23; systemd's line limit not tested |
| node dotenv 16.6.1 and 17.3.1, godotenv v1.5.1, gotenv v1.4.1 | `env` | verified on the same table |
| node's `util.parseEnv` | `env` | not measured by P1; the tests' reader only once it reads rule B's 310 probe values alike (711) |
| python-dotenv, Podman's `--env-file`, Kubernetes and kustomize env files | `env` | not run; python-dotenv's documented `${VAR}` interpolation, ` #` comments and trimming are covered by refusing `$`, `#` and white space at an end |
| sh, bash (`. ./x.env`, `set -a; . ./x.env`) | — | **not a reader**: never source an env file |

## 10. For the script that reads the file (informative)

- Source with a `/`: `. ./config.sh`. dash and `bash --posix` look a bare name up in `PATH`.
- Iterate with `for id in "${ITEMS_KEYS[@]}"; do printf '%s\n' "${ITEMS_LABEL[$id]-}"; done`.
- `${A[$k]-}` and `${A[$k]+set}` are safe with any key; `[[ -v A[$k] ]]`, `(( A[$k] ))` and `unset A[$k]` expand a key
  again, so never use them with a key read from data.
- Export scalars with `set -a; . ./config.sh; set +a`.
- Sourcing a newer file over an older one is exact for every name that kept its shape. A name that was an array and
  is now a scalar keeps the old elements above index 0 (SH-10): start a fresh shell, or `unset` the names first.
- Cost: sourcing takes about 3 µs and 150 bytes per array element, every time; a 7,696-row table of 90 fields
  (35.8 MB) sources in 2.1 s and 120 MB. A lookup costs 0-2 µs.

## 11. Diagnostics

Messages are in [ERRORS.md](ERRORS.md). Stage E and `check` find every code below but the build's, so `canon check`
reports them as `canon build` does. The build's need the disk or the build's own selection (CODEGEN.md §2.4,
DECISIONS 356): `E8001`, `E8023`, `W8024`, `E8027`, `E8028`, `E8029` and `W8030`.

| Code | Variant | Package | When |
|---|---|---|---|
| `E8002` | `once` | check | a second `emit bash` or `emit env` in one package (SH-01) |
| `E8003` | `target`, `option` | check | the target list gains `bash` and `env`; an option other than `out`, `values`, `prefix` (SH-01) |
| `E8009` | `shOut`, `envOut` | check | SH-02 |
| `E8009` | `shellEmpty` | check | SH-04: an emit whose name plan is empty |
| `E8009` | `prefix` | check | SH-03 |
| `E8009` | `shellValues` | check | a `values` name that is no public `let` or `const` (SH-04) |
| `E1019` | `sh`, `env` | project | an `out_templates` template of `bash` or `env` whose last segment SH-02 refuses |
| `E8019` | `bash`, `env` | ir | SH-13's variant and nested-collection rows, and `env`'s collection row |
| `E8151` | `shell` | ir | SH-13's last row |
| `E8005` | `shell` | ir | SH-16 |
| `E8011` | `shellName`, `shellReserved` | ir | SH-15 (a leading digit), SH-17 |
| `E8011` | `derived` | ir | SH-15 (a wire name's character) |
| `E8156` | `nul`, `emptyKey`, `envChar`, `envEnd`, `envLine` | ir | SH-25 |
| `W8032` | — | ir | SH-25 |
| `E8001`, `E8026`, `E8027`, `E8028`, `E8029`, `W8030`, `E8023`, `W8024`, `E8152`, `W8031` | unchanged | build, ir | apply to both targets' files as to any output |

## 12. Samples

Byte-exact. The service example `examples/service/resourcestudio`, with `emit bash { out: "rs.sh" }` and
`emit env { out: "rs.env", prefix: "RS_" }` added beside its `emit go`. Its `config` is `{}` (every default);
`paths.iconDir` is `none`; `gen.apiKey` is an `input`, so `gen` writes nothing.

`rs.sh`:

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

`rs.env`:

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

A table with a retired entry: WIRE.md §8.3's `flow.statuses` (`open`, `closed`, `retired stale`), its record reduced to
`label: String` (its `next: [ref Status]` is a list inside a table's record, which has no shell form, SH-13), under
`emit bash { out: "flow.sh" }`:

```sh
# GENERATED by canon from flow/. DO NOT EDIT.
# shellcheck shell=bash disable=all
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

Constants: a package of scalar `const`s with `Duration`s (`const JWT_CLOCK_SKEW: Duration = 30s`, `const
BEARER_PREFIX = "Bearer "`, …) writes, under `emit bash`, `JWT_CLOCK_SKEW=30000` and `BEARER_PREFIX='Bearer '`; under
`emit env` the trailing space of `BEARER_PREFIX` is `envEnd`, and the way out is a `values` list without it.
