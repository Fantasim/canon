# Canon type rules

Normative companion to [SPEC.md](../SPEC.md) §4–§9. Version: **0.1 (draft)**.

This document says which programs are well typed, what every name means, and which checks
are static (reported before evaluation) and which are deferred to evaluation. It applies
DECISIONS 17 (strict optionals) and 19, and the accepted answers of AUDIT RES-*, TYP-* and
DEP-*.

Related documents:

| Document | Relied on for |
|---|---|
| [GRAMMAR.md](GRAMMAR.md) | the syntax. Used: postfix `!`, the type `fn(T, U) -> R`, `refType = "ref" qualifiedIdent`, `"is" qualifiedWord`, one generic brace-literal node, an assignment target parsed as an expression (§12.7 accepts only a name followed by index segments), and `none` as a match pattern |
| [EVALUATION.md](EVALUATION.md) | when deferred checks run, poisoning, provenance, the step budget, layers, runtime inputs |
| [STDLIB.md](STDLIB.md) | signatures of every built-in function and method |
| [WIRE.md](WIRE.md) | how loaded data is decoded against a type (codes E3203, E3315–E3318, E7xxx) |
| [CODEGEN.md](CODEGEN.md) | how each type is emitted |

Conventions. "Static" means reported in the resolve-and-check phase, with no evaluation. "At
evaluation" means reported by the evaluator, at the location given in EVALUATION.md. `T`, `U`,
`K`, `V` are types. `≤` is the assignability judgment of §6. Messages in the Diagnostics
table use `{…}` for inserted text and print types in Canon syntax (`[ref Status]`,
`Int(0..=100)`, `Weapon?`).

---

## 1. Checking model

Name resolution and type checking are **one phase** (phase 2 of EVALUATION.md §1, which gives
the full list): a bidirectional type checker that resolves names while it checks types (RES-01).

The checker works in this order, over every loaded package (dependencies first, see §3.1):

1. Collect every declaration of every file into its package namespace (§3.2).
2. Resolve type expressions: aliases, field types, parameters, return types, `let`
   annotations. Constant expressions used inside types (refinement bounds, `..=FARM_MAX_MODELS`)
   are folded by the evaluator at this point (§15).
3. Check every body: field defaults, `let` initializers, function bodies, checks, tests,
   `entry` declarations, layer files (all of them, active or not: EVALUATION.md §9.1), views
   and translation templates (VIEWMODEL.md and I18N.md apply these rules to their expressions).

Every expression is checked in one of two modes:

- **synthesize** `e ⇒ T`: compute the type of `e` from `e` alone;
- **check** `e ⇐ E`: `e` must have a type assignable to the expected type `E` (§6), and `E`
  may guide how `e` is read (contextual names §4, brace literals §5.2, lambdas §12.4, `none`,
  `[]`, integer literals as `Float`).

When check mode reaches an expression that has no special rule, it synthesizes `T` and requires
`T ≤ E` (else `E3002`).

A bare identifier whose expected type is `ref C` (or contains such a branch) and which resolves
to no name (§4.1) is recorded as a **symbolic key**. Its existence is checked at evaluation
(`E3501`, §9.4). The ambiguity test of §4.2 uses declared names only, never loaded keys.

A declaration with a static error is **broken**. So is every declaration, and every layer file,
whose body names a broken declaration; the let an `amend` block targets is not such a name, since
its own break poisons it (DECISIONS 514). Broken values are never evaluated (EVALUATION.md §1), which keeps one
error from cascading. After an error the checker gives the expression the *error type*, which
is assignable to and from every type and produces no further diagnostics. A sub-expression
checked against the error type (an item of a literal in error, a misplaced item, the
context-dependent operand of a comparison or an `in` whose other operand is in error, the index of
a receiver in error) reports nothing that depends on the missing expected type (a bare name or
symbol that could be a member or a key, an empty or `none` literal, a lambda), and everything that
would be reported under any expected type (a call, a field access, a nested typed literal, an
unknown name as an operand of an arithmetic operator, or of a comparison whose other operand has a
type); nothing else is silenced (DECISIONS 364, 427).

---

## 2. Type representation

Every type is one of the kinds below. Implementations represent them as a tagged union
(`types.Type`). "Static identity" is what the checker compares. Refinements never take part
in it (§6.1): they are a layer over a type, not a kind (see below the table).

| Kind | Written | Carries | Notes |
|---|---|---|---|
| `Bool` | `Bool` | | |
| `Int` | `Int`, `Int8`…`Int32`, `UInt8`…`UInt64` | `width` (64, or the sized type) | every integer type is `Int` statically; the width is an implicit range refinement (§7.2) |
| `Float` | `Float`, `Float32` | `width` (64 or 32) | the width is part of the static type: `Float32` arithmetic is binary32 and a float converts to the width a position expects (§6.2, §7.3); static identity ignores it (§6.1) |
| `String` | `String` | | |
| `Duration` | `Duration` | | millisecond precision; limited to ±9,223,372,036,854 ms (§7.2) |
| `Enum` | declared name | declaration | nominal |
| `Record` | declared name, `R(args)` | declaration, type arguments | nominal; arguments are erased statically (§11.3) |
| `Variant` | declared name | declaration | nominal |
| `Case` | `V.c`, or a narrowed variant | variant, case | the type of a case literal, a match binding or a narrowed path |
| `Kind` | not writable | variant | the type of `v.kind`: an enum whose members are the cases (§8.3) |
| `Optional` | `T?` | inner type, never `Optional` | `T??` is `E3401` |
| `List` | `[T]`, `[T] keyed by f` | element type; for a keyed list, the key field of the element record type | `[T] keyed by f` is a keyed list: a list with unique keys and key lookup (§9.1) |
| `Map` | `{K: V}` | key type, value type | keys restricted (§9.2) |
| `DepMap` | `{k in c: T(k)}` | binder, collection, type function application | §11.5 |
| `Table` | `table T`, `stable table T` | element record type, `stable` | §9.3 |
| `Ref` | `ref T`, `ref name` | target collection (§10.2), element type | |
| `LitUnion` | `A \| "lit"` | base type, string literals | §13.2 |
| `Never` | `Never` | | no values |
| `Range` | `Range` | | integer ranges only (§13.3) |
| `Func` | `fn(T, U) -> R` | parameter types, result type | §12.3 |
| `Pair` | not writable | two component types | produced by `enumerate`, `zip`, `pairs` and map iteration (§12.5) |
| `TypeApp` | `Param(eventType)` | type function, argument expressions | a dependent type (§11) |
| `DepUnion` | not writable | type function | the static view of a dependent value, printed `Param(*)` (§11.4) |
| `Define` | `Define` | | the built-in element record of `load.defines` tables: `value: Int` |
| `Any` | `_` | | only in widget parameter types (SPEC §16.11) |
| `None` | not writable | | the type of the literal `none` before context gives it a type |
| `Error` | not writable | | the result of a static error; silences cascades |

A **refinement** (`B(lo..hi)`, `B(/re/)`, `B where p`) is not a kind: a refined type has the
kind of its base type `B` and carries the base type and its list of refinements. It never
changes static identity (§6.1). Aliases (`type Penya = Int(0..)`) are expanded wherever a type is
used. They are not a kind (§13.1). `asset(root, ext: […])` is `String` with an asset refinement
(§13.4).

---

## 3. Declarations and names

### 3.1 Packages and imports

- A file declares the package of its own directory or of an ancestor directory. Declaring
  any other package (for example a descendant, as in GEN-03) is `E2006`.
- A directory holding files of two packages, neither being the package of the directory, is
  `E2001`.
- `import p` needs a package `p` in the project (`E2003`). Imports are acyclic (`E2002`,
  naming the cycle).
- **Tiers** (DECISIONS 380). When `project.canon` declares `tiers` (GRAMMAR.md §7.1), a package
  belongs to the tier of the path that places it and may import packages of its own tier and of the
  tiers written before it; any other `import` is `E2007`, at its path. Only `import` lines count:
  layer and translation files hold none, `load` reads files, and a view's use of the studio package
  needs no import (SPEC §16.11); an explicit one is judged. An import of no package (`E2003`), or
  from or of a package no tier places (`E1018`), is not judged. An analysis judges the imports of
  every package it loads, the selected ones and those they import (log-2026-10-14).
- `import p { A, B }` binds `A` and `B`. Each must be a public declaration of `p` (`E2004`).
  `import p` binds `p` for qualified use (`p.A`); `import p as q` binds `q` instead.
- **Imports are per file**, as in Go: the names an `import` binds are visible only in the file
  that writes it. Two files of one package may import the same package (game.items's
  `item.canon` and `item.view.canon` both `import studio`).
- Two imports **of one file** binding the same name, or an import binding a name that the
  package also declares (in any file), is `E2005`, at the second binding.
- Packages are ordered for every deterministic traversal: dependencies before dependents,
  ties broken by the byte order of the qualified name.

### 3.2 One namespace per package

All top-level declarations of a package (constants, types, enums, records, variants,
functions, lets, widgets) share **one namespace**. Two declarations with the same name are
`E2106`, naming both locations. The position of a use decides which kinds are acceptable: a
type name in value position is `E2110`, except where §4.3, §5.2 and STDLIB.md §2.1 give it a
meaning (`Weekday.Mon`, `TimeOfDay { … }`, `Int(f)`).

Inside a declaration, these must also be unique (`E2106`): the fields of a record or case,
record methods, the members of an enum, the cases of a variant, the parameters of a function.

### 3.3 Lookup order

A bare identifier in **value position** is resolved in this order. The first step that finds
it wins, except for the ambiguity rule of §4.2.

1. **Contextual**, against the expected type (§4).
2. **Local scopes**, innermost first: match bindings, lambda parameters, comprehension
   variables and `let` clauses, block `let`/`var`, loop variables, function parameters.
3. **Record body**: inside a record or case body (field defaults, checks, methods), its
   fields and its user methods. A bare method call `name()` means `self.name()`. `self` is
   the record value (§8.1).
4. **Package** declarations, from every file of the package.
5. **Imports** of the current file (§3.1): names bound by `import p { … }`, then the package
   names bound by `import p` or `import p as q`.
6. **Built-ins**: the built-in types (`Int`, `Float`, `String`, `Bool`, `Duration`, `Range`,
   `Never`, `Define`, the sized types) and the free functions of STDLIB.md (`min`, `max`,
   `abs`, `clamp`, `floor`, `ceil`, `round`, `sqrt`, `pow`, `bitAnd`, `bitOr`, `bitXor`, `bitNot`, `shiftLeft`, `shiftRight`, `reachable`, `cycles`, `topoSort`),
   and `fail` (GRAMMAR.md §4.2: a predeclared identifier, callable only inside a `check { }`
   block, `E1105`). `warn` and `load` are reserved words (GRAMMAR.md §4.1): syntax, not names.

A quoted word (GRAMMAR.md §2.3) is an identifier whose name is the word between its backticks,
looked up as that identifier would be. No declaration, local, parameter, field, import or package
is named by a quotable word (`E1125`), so steps 2 to 6 never find one: it is a member, case or
static key of the expected type (step 1, §4.1), a symbolic key of a `ref` with dynamic keys, or a
symbol of a dependent type (§11.4); anything else is `E2102`. It needs no import: `` leg: `in` ``
in a layer file names the member `in` of the expected enum, whatever its package.

So a user declaration shadows a built-in: in `record LevelRange { min: Int, max: Int }`, `min`
inside the body is the field. Built-in **methods** (`len`, `count`, `filter`…) are looked up
only after `.` and never in scope.

A name found nowhere is `E2102`, with the closest spelling in scope as a hint.

In **type position** the order is: type parameters of the enclosing declaration, package
declarations, imports, built-in types. Only types, enums, records, variants and aliases are
acceptable there, plus let names after `ref` (§10.2).

### 3.4 Local names

- `let`, `var`, loop variables and parameters are block-scoped.
- Declaring a name that is already declared **in the same block** (or a parameter redeclared
  in the function's top block) is `E2107`. Shadowing a name of an outer scope is allowed.
- `self` outside a record, case or variant body is `E2108`. `it` outside a refinement predicate
  (`where`) is `E2109`, in every position, keys and callees included: it is never a symbolic key
  (DECISIONS 334), unless step 1 of §4.1 finds a member or static key named `it`. Inside a
  predicate, `it` is found after steps 2–6 of §3.3, so a local, parameter or package value named
  `it` hides it; and it is the predicate's value in every position, step 1 included: a member or
  static key named `it` never takes it there, so one predicate never gives `it` two meanings.

### 3.5 `.name`: field, entry or method (RES-05)

- `x.k(args)` is always a **method** call: a user method of the receiver's record or case, or
  a built-in method (STDLIB.md).
- `x.k` without parentheses is, depending on the receiver's static type:
  - record or case: the field `k`, else a built-in member (`id`, `retired` on entries, `kind`
    on variants, `name`/`index`/`wire`/`code` on enums, `start`/`end` on ranges);
  - `table T`, or `[T] keyed by f` with a `String` key field (or a ref key field whose chain's leaf
    key is a `String` or a table id, DECISIONS 456): the **entry** with key `k`
    (`jobH.MAX_JOB_LEVEL`, `flags.blocking`). A missing key is `E4002` at evaluation;
  - `ref T`: as for `T` (implicit dereference);
  - `Map`: never; `m.k` is `E3003` (write `m[k]`).
- A name that is none of these is `E3003`.

So the table entry `units.count` is the entry, and `units.count(pred)` is the method.

### 3.6 Name clashes

- A record or case with a field and a method of the same name: `E2104`.
- A record used as the element type of a `table` may not declare a field or method named
  `id` or `retired` (`E2105`). A keyed-list element may (`record Potion { id: … }`).
- A case may not declare a field or method named `kind` (`E2105`). A record field `kind`
  holding a variant is fine: `e.kind.kind`.
- Enum members, variant cases and table keys may be any identifier, including reserved words
  where GRAMMAR.md allows them. They never clash with declarations: they live in their type or
  collection, not in the package namespace. Some names are reserved per kind (`E2105`): `members`,
  `typeName` and `named` on an enum (`E.members`, `E.typeName`, `E.named`; DECISIONS 299, 306,
  372), as `id`/`retired` on
  table elements and `kind` on cases.

### 3.7 Public signatures

A `local` type is never emitted and a public one always is (SPEC §4, CODEGEN.md §2.1), so what a
`go`, `cpp`, `c` or `ts` emit writes as a type MUST NOT expose a `local` record, variant, enum or
alias: the field types of a public record or of a public variant's cases, a public alias's body
(a type function's arms included), the parameters and results of an `export fn` and of a public
record's or variant's methods, the type of a public `const` (constants are emitted in every mode),
and the annotation of a public `let` that such an emit of the package selects (a malformed `mode`
or `values` selects none). The parameter types of a parameterized record or type function are
not exposed by themselves (the record is emitted without its parameter, CODEGEN.md §5.7). These may name a `local` type only as the target of a `ref` (held by its key,
§10.2). Anything else is `E2111`, at the type expression that names it. A public `fn` that is not
exported, and a public `let` no such emit selects (one only written as JSON, say), may use
`local` types: neither is emitted as a type. Nor is a `@text` fn, a file and not API (CODEGEN.md
§2.9): its result may name `local` types (DECISIONS 308). A `@go`, `@ts` or `@cpp` annotation on a
declaration no generator writes (a `local` one, a `fn` or method without `export`, a `@text` fn, a
`check`, a plain alias) is `E1118` (GRAMMAR.md §8.3).

---

## 4. Contextual names

### 4.1 Step 1

When a bare identifier `n` is checked against an expected type `E`, step 1 of §3.3 looks it up
in `E`, after expanding aliases and removing refinements:

| `E` | `n` resolves to |
|---|---|
| enum `Tn` | the member `Tn.n` |
| `Kind` of a variant `V` | the case `n` of `V` (as a kind value) |
| variant `V`, case type `V.c` | the case `n`, written without fields (§8.2) |
| `ref C`, where the keys of `C` are known statically | the entry of `C` with key `n` |
| `ref C`, keys not known statically | see below |
| `T?` | as for `T` |
| `A \| "lit"` | as for `A` |
| `DepUnion` (§11.4) | kept **symbolic**, resolved at evaluation against the computed branch |

The keys of `C` are **known statically** when `C` is a top-level `let` whose initializer is a
table literal (possibly `{}`); the keys are those of the literal plus every `entry C.k`
declaration. Every other collection (loaded, computed, keyed lists) has dynamic keys.

For `ref C` with dynamic keys, steps 2 to 6 are tried first. A name that resolves there is that
name, whatever its type, and never a key (DECISIONS 318, amending 303): a value assignable to
`ref C` is used; a value of type `ref C?` is `E3403` (§6.5); a ref into another collection,
optional or not, is a wrong type, `E3002` (`E3309` in a comparison, §7.5), never a key; a value of
any other type, save a ref, or a name that is not a value (a type, a built-in, a widget, a
package), is `E3027`, whose message says to write the key as a string (`"n"`), as a member of an enum key,
or, where the key read at its chain's leaf is an integer type, as a literal of that type (DECISIONS
318, 493, 495). The same holds wherever a key is expected: a key argument of `hasKey`, `get`, `find` and `xs[k]` (STDLIB.md §5, DECISIONS 318). Only
a name that resolves nowhere becomes a **symbolic key** of `C`, checked at evaluation (`E3501` where it is the value of a `ref C` field or `let`, §9.4; `E4002` where it is the key of `xs[k]`, which is missing; `get`, `find` and `hasKey` give `none` or `false`, STDLIB.md §5, DECISIONS 490).
`II_GEN_GOLD` in a `ref items` field is a symbolic key. For a dependent field (§11.4) the rule applies when some branch takes
dynamic keys; when every ref branch has static keys, a bare name stays one of those keys.
A map literal key against a key type with static keys (an enum, a table literal) is that key when
it names one; otherwise a name in scope whose type is not the key type is `E3027` (whose message, for a key
type with no string form such as an enum, says to write a member of it), and only a name found
nowhere is `E2102` (DECISIONS 334).

A string literal or an integer literal checked against `ref C` is a key too, if it is a
literal of the key's type: a table key is written as an identifier or a string; a keyed-list
key as a literal of the key field's type (`3` in a `ref modelTypes`, RES-09). When the key field is
itself a ref, the key's type is its chain's leaf key's, the first key down the chain that is not a
ref: an integer for an `Int` leaf, a member name for an enum leaf (DECISIONS 456). The same holds
for a key argument of `hasKey`, `get`, `find` and `xs[k]`. A literal is a token here (§5.3): `-(5)`
is no key literal (DECISIONS 460). A key position of a list keyed by a ref takes any expression of
its chain's leaf type, as a list keyed by that leaf does, and a value of the key field's own type;
where the key, read at its leaf, is an enum, step 1 of §3.3 comes first, so a bare member name is
the member, save a name holding a value of the key field's own type (DECISIONS 490).

Expected types reach nested positions (§5), so `next: [taken, wont_do]` resolves `taken`
against `ref Status`, and `{ Stage_1: 20 }` resolves `Stage_1` against the map's key type.

### 4.2 Ambiguity (RES-02)

A step-1 match wins over steps 2 to 6 **silently**, except in one case: if a local name,
parameter or in-scope record field (steps 2 and 3) has the same name **and** a type assignable
to `E`, the use is `E2101`. Write it qualified (`Icon.columns`) or rename the local. Package
and imported names never make a step-1 match ambiguous: `icon: columns` in taxonomy.canon is
the `Icon` member, although `let columns` exists.

### 4.3 Qualified forms

`Enum.member`, `Enum.members` (STDLIB.md §3, DECISIONS 299), `Enum.typeName` (DECISIONS 306),
`Enum.named(s)` (DECISIONS 372),
`Variant.case`, `pkg.Name`, `alias.Name`, `pkg.Enum.member` and `table.key` (value position) are
always accepted and never ambiguous.

**Through a type function** (DECISIONS 306). In value position, `F(a…).members` and
`F(a…).typeName` are accepted when every branch of the type function `F`, `_` included, is an
enum: not `Never`, not an optional.

- The arguments are ordinary expressions, not the paths of §11.1, checked against `F`'s
  parameters: wrong arity or type, an optional argument included, is `E3806`.
- `.members` has the type `[F(*)]` (§11.4); `.typeName` has the type `String`.
- Any other member after `F(a…)`, or an `F` with a branch that is not an enum, is `E3804`. A bare
  `F(a…)` in value position stays `E3005` (§12.2).
- Evaluation selects the arm as §11.6 does and returns that enum's `E.members` or its name
  (`E.typeName`). EVALUATION.md §12.1 gives the cost.

**Lookup by name** (DECISIONS 372). `E.named(s)`, with `E` naming an enum (qualified forms
included) and `s` a `String`, has the type `E?`: the member whose `.name` is `s`, retired members
included, else `none`. A wrong argument count or type is `E3806`; `F(a…).named` is `E3804`; a bare
`E.named` not called is `E3016` (§12.3). It costs 1 step for the call plus its argument's nodes;
the callee `E.named` is not charged (EVALUATION.md §12.1).

**A scan by name is a warning** (`W3002`, DECISIONS 372). `E.members.first(p)`, `.any(p)` or
`.filter(p)`, with `E` naming an enum (qualified forms included) and `p` a
one-parameter lambda whose body is, or has as an `and` operand (nested, parenthesised), `m.name ==
x` or `x == m.name` (`m` the parameter, `x` a `String`, not optional, not naming it), warns once
at the call:
`E.named(x)` reads the same member without visiting every other. A shorthand cannot express the
comparison (GRAMMAR.md §5.11); `.all` (true only when every member has that name), a list held in
a local, `F(a…).members`, `.wire`, and a comparison under `or` or `not` do not warn.

**Enum reflection sees every member** (DECISIONS 372). `E.members`, `E.named` and `E.typeName`
read the enum's complete member list wherever they appear, a constant folded during declaration
checking included, whatever the order of declarations in the file or project.

---

## 5. Expected types

### 5.1 Positions that supply an expected type

Every position below checks its expression against the stated type. Positions not listed
synthesize.

| Position | Expected type |
|---|---|
| `let x: T = e` (top-level or local), `var x: T = e` | `T` |
| assignment `x = e`, `x[i] = e` | the declared type of `x`, or of its element |
| compound assignment `x op= e` | the right operand type of `op` for `x`'s type (§7.1) |
| record or case literal field `f: e` | the declared type of `f` (for a dependent type see §11.4) |
| field default `f: T = e` | `T` |
| spread `...e` | the literal's record or case type |
| function argument, positional or named | the parameter type (after binding type parameters, §12.2) |
| parameter default | the parameter type |
| `return e` | the declared return type |
| lambda body | the result type of the expected function type, when it contains no unbound type parameter |
| list literal element | the element type of the expected list |
| map literal key / value, map comprehension key / value | `K` / `V` of the expected map |
| dependent map literal value `k: e` | `T(k)`, erased (§11.5) |
| table literal entry `k { … }` | the table's element type |
| typed literal `Name { … }` | the named record or case type |
| `if` expression branches, `match` expression arms | the expected type of the whole expression |
| `a ?? b` | `a ⇐ E?`, `b ⇐ E`; without `E`: `a` synthesizes `T?`, then `b ⇐ T` with `T` taken without its refinements (a join, §6.4; DECISIONS 691), where the literal `none` (through parentheses) or an operand of type `T?` is accepted and makes the whole `T?` (DECISIONS 657) |
| `a == b`, `!=`, `<`, `<=`, `>`, `>=` | one operand is synthesized, the other is checked against its type (§7.5) |
| arithmetic `a op b` | as for comparisons; the operator table (§7.1) then gives the result |
| `x in xs` | `xs` synthesizes; `x ⇐` its element type (list, keyed list, table, `Range`; a `ref T` is also an element of a keyed list or table) or key type (map). A key of a keyed list or table is `E3026`, whose message names `hasKey` (STDLIB.md §5, DECISIONS 317) |
| `x is c` | `c` is a case of the variant type of `x` (§8.3) |
| `if` / `while` condition, `and`/`or`/`not` operands, `check`/`warn` condition, `where` predicate, comprehension `if`, `expect` comparison | `Bool` |
| index `xs[i]` | `Int` (list), `Range` (slice), the key type (keyed list, table: `String` or `ref`), `K` (map) |
| type argument `Param(eventType)`, `HourlyTarget(e)` | the declared type of the type parameter |
| refinement bound | the refined base type (`Int`, `Float`, `Float32`, `Duration`) |
| enum member value `= lit` | `String` (wire value) or the `@codes` type |
| `fail(at, m)`, `warn(at, m)` | `at` synthesizes (any type); `m ⇐ String` |
| amend path value | the static type at the path (EVALUATION.md §9) |
| annotation arguments | per the annotation catalogue (GRAMMAR.md §8); `@json(none: x)` per WIRE.md; an `@json` form that does not apply to the field's type is `E3316` (WIRE.md §4.1) |
| `load(…)` | the expected type of the `load` expression itself, given directly by its context; none is `E7002` (WIRE.md §6.1). A unary `-` does not pass one on to it: `-load(…)` is `E7002` (DECISIONS 272) |
| unary `-e`, `(e)` | passes the expected type through; a negated literal's range is its value's (§5.3) |

For a comparison or arithmetic operator, the operand that is **context-dependent** is the one
checked: a bare identifier not resolvable in steps 2–6, `none`, `[]`, `{}`, a numeric
literal, or `(e)`, `-e` or an arithmetic `a op b` whose operands are context-dependent.
Otherwise the left operand is synthesized and the right one checked. If both operands are
context-dependent, an arithmetic expression whose expected type is `Int`, `Float`, `Float32` or a list type (aliases, refinements, integer sizes and one `?` removed) checks both against that type, so `f32 < 1.0 / 3.0` divides two `Float32` literals in binary32 (§7.3); any other is
`E3008`, unless an operand holds a bare name: that name is then `E2102` (§3.3, with the closest
spelling in scope as a hint) and the operator reports nothing more (§1, DECISIONS 333). So `tone == warning` and `warning == tone` both resolve `warning` against `Tone`; `x ==
0 - 20` and `0 - 20 == x` (with `x: Int`), `let w: Int = 7 * 1440` and `let v: Int = (1 + 2) *
3` are well-typed, `let f: Float = 1 / 2` is a `Float` division (`0.5`); `1 == 2`, `let d:
Duration = 2 * 3`, an untyped `let n = 1 + 2` or `const WEEK = 7 * 1440` is `E3008` (`const
WEEK = 7 * DAY`, with `const DAY = 1440`, is an `Int`). `f32 == 0.1` reads `0.1` as a `Float32` literal (§5.3).

An operand that is a list literal, or a brace literal beside a map (one checked against a map
type), is checked against the other operand's type, so its keys and its context-typed parts
(`none`, `[]`, enum members, ref-key strings, record literals) take it; record literals stay
outside this rule (DECISIONS 572). A **float position** is the path of list-element and
map-value steps from the operand, through `if`, `match` and `??` results at any depth; all values
at one path share it. At each float position a non-literal keeps its own width, and a numeric
literal (negated, parenthesised, or arithmetic of literals only) takes the join of the
non-literal floats at that position, or the other operand's width when there is none. Its static
checks (`E3202`, refinements) apply at that width; a map key's checks run at the type it was
checked against. The operand's type is built from those widths (§6.4), so an operator never
rounds an operand's own value.

### 5.2 Brace literals (GRM-10)

The parser produces one brace-literal node. The checker classifies it from its items and the
expected type `E` (aliases expanded, refinements and one level of `?` removed):

| Condition | Classification |
|---|---|
| `expr : expr` followed by a `for` clause | map comprehension. `E` must be a map (or absent). Keys are **expressions**, never contextual field names |
| `E` is a record `R` or a case `V.c` | record literal: items are `name: expr` fields and at most one leading spread |
| `E` is a `table T` | table literal: items are `key { … }` entries (with optional doc comments and `retired`) |
| `E` is a map `{K: V}` or a dependent map | map literal: items are `key: value` |
| `E` is a variant `V` | `E3002`: a variant value needs a case (`nothing`, `item { … }`) |
| `E` absent, first item `...e` | record literal of the static type of `e` (a record or case, else `E3002`) |
| `E` absent, every item `"string": v` | map `{String: V}`, `V` the join of the values (§6.4) |
| `E` absent, `{}` or any other items | `E3305` |
| `E` is any other type | `E3002` |

Keys of a map literal:

- `K` an enum, `ref`, `Kind`, `LitUnion` or `DepUnion`: `ident:` is resolved contextually
  against `K` (§4), then in scope. `{ pve: …, pvp: … }` is a `{Profile: Int}`.
- `K` is `String` or an integer type: `ident:` is `E3304`. Write `"ident":`, or `(ident):` to
  use a variable.
- Any key may be a parenthesised expression or a literal.

Item kinds that do not fit the classification (a table entry in a record literal, a field in a
map, a spread in a map or table) are `E3320`. In a record literal:

- an unknown field is `E3301`, a missing required field `E3302` (a field whose declared type holds
  the error type anywhere, key, element, ref target or value, is not required: its own finding
  stands alone, §1), a field given twice `E3321`;
- a spread must be the first item and appear once (`E3323`). Its type must equal the literal's
  type (`E3303`). A case spread requires the same case. Later fields override;
- input fields may not be given (`E3312`, §14).

A duplicate key in a map literal is `E3322`: static when both keys are constants or
identifiers, otherwise at evaluation.

A **typed literal** `Name { … }` names its type: `Name` resolves to a record or an alias of
one, to `V.c`, or (as a bare name, when the expected type is a variant) to a case. The literal
is then checked as above and its type checked against `E`.

`event.canon`'s `expect { ...sample, schedule: […] } fails "…"` is therefore an `Event` literal,
typed by its spread.

### 5.3 Other context-dependent literals

- `none` has type `None`. Checked against `T?` it is fine; against a non-optional `T` it is
  `E3403`. Synthesized alone (`let x = none`) it is `E3008`.
- `[]` checked against `[T]` has type `[T]`. Synthesized alone it is `E3008`, unless a join
  gives it a type (§6.4). `{}` follows §5.2.
- A **float literal** (a literal token, with an optional leading `-`, parenthesised or not) takes the float type its context expects. Checked against `Float32` (aliases, refinements and one `?` removed) it is a `Float32` literal: its value is the literal's exact decimal value rounded once to the nearest binary32 value, ties to even, never through binary64 (`1.00000005960464477550` is `1.0000001`); one that rounds to an infinity is `E3202` (static). Anywhere else it is a `Float`, rounded once to binary64. A literal is checked against `Float32` at every position of §5.1 whose expected type is `Float32`, as the operand of an operator or comparison whose other operand is a `Float32` (§5.1), as a branch joined with `Float32` branches (§6.4), as an argument of a built-in whose type parameter its other arguments bind to `Float32` (STDLIB.md §1.1), as the argument of `Float32(…)`, and as a bound of a `Float32` refinement (§7.4). With no expected type it is a `Float`: `let x = 0.1` and `const K = 0.1` are `Float`s, and `f32 * K` is a `Float` (`K` is no literal: write `Float32(K)`).
- An **integer literal** is accepted where a `Float` or a `Float32` is expected, and becomes that float value, rounded once to its width (TYP-10). It has no 64-bit limit: `99999999999999999999` is `1e20`, a `Float32` is rounded directly from the decimal, never through binary64, and the float literal's static checks apply (`E3202` where it rounds to an infinity at its width, a refinement's `E3204`). A negated integer literal (`-99999999999999999999`) is the negated float literal there; `-(e)` stays an `Int` expression (DECISIONS 460, 582). A float literal past binary64 is `E3202` wherever it stands, an expected type or not. Any other `Int` expression where a float is expected is `E3311` (write `Float(n)` or `Float32(n)`).
- An integer literal checked against an integer type must fit its range (`E3201`, static). A
  literal checked against a refined type that it statically violates is reported at once with
  the refinement's code (§7.4). Against a `ref` the literal is checked against the chain's leaf key
  field, whose range and refinement apply (DECISIONS 456).
- A **negated literal** `-e`, `e` a literal (parenthesised or negated again), is judged by these
  range checks by the value the negation yields, as the folded token is: `let x: Int8 = -(128)`
  fits, `-(129)` reports `-129`. Its operand is still a 64-bit `Int` (§7.2), so
  `-(9223372036854775808)` is `E3201` on the operand, with or without an expected type, and
  `-(-9223372036854775808)` is `E3201` on its value; a `Duration` negation is computed without
  wrapping. Which declaration a range finding names follows API.md F12. Whether a literal is one at all (a key literal, the `Float` rule above) keeps the token
  definition (DECISIONS 460, 461).

---

## 6. Assignability, conversion and joins

### 6.1 Static identity

Two types are **the same** when, after expanding aliases:

- refinements are removed (`Int(0..)` is `Int`, TYP-04), including `where` and asset
  refinements;
- every integer type is `Int` and `Float32` is `Float`;
- records, enums and variants are compared by declaration; record arguments are ignored
  (`HourlyTarget(e)` is `HourlyTarget(_)`, TYP-18);
- refs are the same when they target the same collection (§10.2);
- lists, keyed lists, maps, optionals, pairs and function types are compared component-wise;
  a keyed list also compares its key field.

### 6.2 Assignability `S ≤ E`

`S ≤ E` means a value of static type `S` may be used where `E` is expected. Some rules
**convert** the value, and some leave a check for evaluation.

| Rule | Conversion | Deferred check |
|---|---|---|
| `S` same as `E` (§6.1) | a float takes `E`'s width: a `Float` where a `Float32` is expected is rounded to the nearest binary32 value, ties to even (TYP-11); a `Float32` where a `Float` is expected is widened exactly. Refinements of `E` are checked | `E3202` if the rounding overflows; `E32xx` (§7.4) |
| `Error ≤ E`, `E ≤ Error`, `Never ≤ E` | | |
| `None ≤ T?` | | |
| `T ≤ T?` (and `S ≤ T` implies `S ≤ T?`) | wraps | |
| `S? ≤ T?` if `S ≤ T` | the conversion of `S ≤ T` applies to a present value; `none` stays `none` | the deferred check of `S ≤ T`, on a present value |
| `T? ≤ T` | **never**: `E3403` (DECISIONS 17; use narrowing, `!` or `??`, §6.5) | |
| `ref T ≤ T` | dereference | `E3501` if the key does not exist |
| `T ≤ ref T` (TYP-02) | the entry becomes a ref | `E3503` unless the value is an entry of the ref's target collection |
| `ref C ≤ ref D`, `C ≠ D` | never: `E3002` | |
| `V.c ≤ V` (case to variant) | | |
| `Kind(V)` | only to itself | |
| `[S] ≤ [T]` if `S ≤ T` | element-wise | element checks |
| `[T] keyed by f ≤ [T]`, `table T ≤ [T]` | entries keep their identity | |
| `[S] ≤ [T] keyed by f` if `S ≤ T` | element-wise | `E3102` if two keys are equal |
| `{K1: V1} ≤ {K2: V2}` if `K1 ≤ K2` and `V1 ≤ V2` | entry-wise | |
| `{K: V} ≤` dependent map over `ref C` if `K ≤ ref C` | entry-wise | `E3802` per value (§11.5) |
| `Pair(A, B) ≤ Pair(C, D)` if `A ≤ C`, `B ≤ D` | | |
| `"lit" ≤ A \| "lit"`; `S ≤ A \| "lits"` if `S ≤ A` | | |
| string literal `≤ String`-based `LitUnion` alternatives | | |
| `S ≤ DepUnion` or `TypeApp` | the value is kept | `E3802` against the computed type (§11) |
| `Func(P) -> R ≤ Func(P') -> R'` if `P` same as `P'` and `R ≤ R'`, and every float in `P` and `R` has the width of its counterpart in `P'` and `R'`, through one `?` on either side (DECISIONS 573) | never converted: `fn(Float) -> Float32` is not a `fn(Float) -> Float` (`E3002`; the way out is a lambda) | |
| integer literal `≤ Float` or `Float32`; float literal `≤ Float32` | the literal's value at that width, rounded once (§5.3) | static `E3202` if a `Float32` literal overflows |

Anything else is `E3002`. Notably there is no conversion between `Int` and `Float` (except
literals), `Int` and `Duration`, enums and `String`, or `[T]` and `table T`.

A float converts to the width of every position that expects one, storage point or not (a branch, a `??` operand, an `in` element, a built-in's bound parameter); operators never convert one operand to the other's width: their table (§7.1) widens a mixed pair to `Float`.

**Storage points** are the positions where a value is converted to a declared type and where
refinements are checked at evaluation (TYP-04): annotated `let` and `var` (each assignment
too), record and case fields (literal, default, loaded, spread override), elements, keys and
values of a list or map whose type is declared, function arguments, function results, amend
values, and loaded values. EVALUATION.md §4.3 specifies the check. At a function argument the
float width converts where the argument is written, before the next argument is evaluated; every
other conversion and check runs at the callee's entry (DECISIONS 587).

### 6.3 Identity of entries (TYP-02)

- Static types are `T` and `ref T`. There is no separate "entry type".
- At evaluation, an element of a table or keyed list carries an **identity**: its collection
  and its key. An entry keeps the identity of the field that holds it (that field and its owning
  instance); a let path (§10.2) is only how a ref names it (DECISIONS 315). Copying, binding,
  passing and returning keep it. A spread (`{ ...e, … }`) or any
  other construction makes a new value without identity.
- `self` in a record body is an entry when the value is one.
- Implicit conversions between `T` and `ref T` follow §6.2. `==` uses identity when both
  sides have one (§7.5).

### 6.4 Joins (TYP-05)

When several branches must agree without an expected type (`if` expression, `match`
expression, list literal elements, `??` without context, the values of a string-keyed map
literal), their types are joined pairwise:

| Operands | Join |
|---|---|
| same type (§6.1) | that type, **without refinements** |
| `None` and `T`, or `T?` and `T` | `T?` |
| `[]` (unknown element) and `[T]`; `{}` and a map | the other operand |
| `T` and `ref T` | `T` |
| two cases of one variant, or a case and its variant | the variant |
| integer literal and `Float` | `Float` |
| `Float32` and `Float` | `Float` |
| integer or float literal and `Float32` | `Float32` (the literal takes it, §5.3) |
| `ref C` and `ref C` | `ref C` |
| lists, maps, optionals | component-wise |
| anything else | `E3308`, naming both types |

A literal joined with a refined operand is not held to the refinement, since the join has none:
`if c { x } else { 5.0 }` with `x: Float32(0.0..=1.0)` is `Float32`, and so are `o ?? 5.0` and the
binding of a numeric built-in's arguments (DECISIONS 691). Two integer types are the
same type for this table, and the join is the first operand's: `if c { b } else { i }` with `b: UInt8` and
`i: Int` is a `UInt8`, `[s, b]` with `s: UInt16` a `[UInt16]`; an integer literal is an `Int`, so
`[5, b]` is an `[Int]`. A later integer literal outside the width the join has so far makes the join `Int`
(an optional's value counts as its value type): `[b, 300]` is an `[Int]`, `o ?? -345` an `Int`, and so for
the arms of `if` and `match` and a map literal's values; the rule holds per join, and `[S] + [...]` is not
one (`u8s + [300]` is `E3201`). A literal past 64 bits in the join leaves every literal checked against the
width. A later operand that is no literal is not checked against the width statically (DECISIONS 704).

`if c { [1] } else { [] }` is `[Int]`. With an expected type, each branch is checked against
it and no join is computed.

### 6.5 Optionals (DECISIONS 17)

A value of type `T?` is never used where `T` is expected. Code proves presence in one of
four ways:

| Form | Type | At evaluation |
|---|---|---|
| narrowing: `x != none` in a condition (§6.6) | `x` is `T` where the condition holds | |
| `x ?? y` | `T`, as a join gives it (§6.4), if `y: T`; `T?` if `y: T?` | `y` is evaluated only if `x` is `none` |
| `x!` (postfix) | `T` | `E4001` at the `!` if `x` is `none` |
| `x?.f`, `x?.m(…)` | the chain's type, made optional | the rest of the chain is skipped if `x` is `none` |

Static errors on optionals:

- `.f`, `.m(…)`, `[i]`, a call, iteration (`for … in x`, `… in x`), or arithmetic on a value
  of type `T?` is `E3402`. The message suggests `?.`, `!`, `??` or a `!= none` test.
- A `T?` where a `T` is expected (argument, field, return, operand of `<`, condition, …) is
  `E3403`.
- `!`, `?.` or `??` on a non-optional left side, and `x == none` / `x != none` with a
  non-optional `x`, are `W3401` (redundant; the comparison is constant). For `?.` the left side
  is the **receiver segment** as the chain has typed it so far: after an earlier `?.` has
  unwrapped the chain, a `?.` whose receiver segment is not optional is `W3401` (`w?.item?.id`
  with `item: ref itemH` is `W3401` at the second `?.`; write `w?.item.id`).
- `==` and `!=` accept `T?` against `T` or `T?` (§7.5). `x in xs` accepts `x: T?` (a `none` is
  never a member). Interpolation prints `none`.

**Optional chaining.** A postfix chain is a primary followed by suffixes `.f`, `?.f`, `[i]`,
`(args)` and `!`. When a `?.` finds `none`, the **whole rest of the chain** is skipped and the
chain is `none` (as in Swift, C# and TypeScript). Statically, each `?.` unwraps its receiver
for the suffixes after it, and the chain's type is made optional once at the end: the type of
the last segment `T` becomes `T?`, and a last segment that is already optional (`U?`) stays `U?`
(never `U??`). So `etcJobs.first(…)?.jobBase`, with `jobBase: String?`, is `String?`.

```
w?.item.id ?? ""          // w: Weapon?, item: ref itemH: `w?.item.id` is String?, the whole is String
a?.b.c                    // b: B?: `.c` is E3402; write a?.b?.c
(w?.item).id              // parentheses end the chain: E3402
a?.b!.c                   // none if a is none; E4001 if a is present and b is none
```

`!` binds as a postfix operator (SPEC §7.1 level 10). `x!=y` is `x != y`: write `x! == y`.

### 6.6 Flow narrowing

A **stable path** is:

- a root: a local `let`, a `var` (see kills below), a parameter of a function, method or
  lambda, a loop or comprehension variable, a comprehension `let`, a match binding, `self`, a
  field name in scope in a record body (it means `self.f`), a top-level `let` or `const` of any
  package, or `it`;
- followed by any number of `.f` segments, where `f` is a record or case field, or a table or
  keyed-list entry key (`flags.sensitive.hint`). Going through a `ref` is allowed (implicit
  dereference).

Index segments, method calls, `!` and parenthesised expressions end a stable path. Two paths
are the same when they have the same root declaration and the same segments.

A **fact** is "path `p` is not `none`" (and, for `is`, "path `p` is case `c`", §8.3).
Every Boolean expression `C` has two fact sets: `T(C)`, true when `C` evaluates to `true`, and
`F(C)`, true when it evaluates to `false`:

| `C` | `T(C)` | `F(C)` |
|---|---|---|
| `p != none`, `none != p` | `{p}` | `{}` |
| `p == none`, `none == p` | `{}` | `{p}` |
| `p == e`, `e == p`, with `e` of non-optional type | `{p}` | `{}` |
| `p != e`, `e != p`, with `e` of non-optional type | `{}` | `{p}` |
| `p is c` | `{p, p is c}` | `{}` |
| `not C1` | `F(C1)` | `T(C1)` |
| `C1 and C2` | `T(C1) ∪ T(C2)` | `F(C1) ∩ F(C2)` |
| `C1 or C2` | `T(C1) ∩ T(C2)` | `F(C1) ∪ F(C2)` |
| `(C1)` | `T(C1)` | `F(C1)` |
| anything else | `{}` | `{}` |

When `p` is written as an optional chain of stable segments (`w?.item != none`), the fact
covers every prefix of the chain (`w` and `w.item`).

Facts apply as follows. A fact `{p}` gives `p` the type `T` instead of `T?`. A fact `p is c`
gives `p` the case type `V.c`. The facts of one path on the two sides of a ∪ join: the path is
present when either side proves it present, and of case `c` when either side proves it
(`{p, p is c} ∪ {p}` is `{p, p is c}`).

| Construct | Facts that hold |
|---|---|
| `C1 and C2` | `C2` is checked under `T(C1)` |
| `C1 or C2` | `C2` is checked under `F(C1)` |
| `if C { A } else { B }`, statement or expression | `A` under `T(C)`, `B` under `F(C)`; `else if C2` is checked under `F(C)` |
| `while C { B }` | `B` under `T(C)` |
| comprehension clause `if C` | every later clause and the element (or key and value) under `T(C)` |
| `check C else "m"`, `warn C else "m"` | the message template under `F(C)` |
| `match p { none => … , arms }` | every other arm under `{p}`; an arm `c(x)` or `c` on a variant under `p is c` |
| lambda | its body under the facts holding where the lambda is written (captures are copies) |

**Facts after a statement.** In a block, facts flow from one statement to the next:

- After `if C1 { A1 } else if C2 { A2 } … else { B }` (a missing `else` is an empty one), the
  facts are the **intersection**, over the branches that can complete normally, of the facts
  holding at the start of that branch: `T(C1)` for the first branch, `F(C1) ∪ T(C2)` for the
  second, …, `F(C1) ∪ … ∪ F(Cn)` for the `else`. So after `if x == none { return … }` the rest
  of the block has `{x}`.
- A block **cannot complete normally** if its last statement is `return`, `break` or
  `continue`, or an `if` with an `else` whose branches all cannot complete normally, or a
  `match` statement whose arms all cannot complete normally. `fail(…)` and `warn(…)` complete
  normally.
- After `while C { B }` with no `break` of this loop in `B`: `F(C)`, plus the facts before
  the loop.

**Kills.** A `var` can be narrowed, but an assignment ends it:

- after an assignment to `v` (`v = e`, `v op= e`), every fact rooted at `v` is removed. The
  right-hand side is checked **before** the kill, so `at = etcJobs.first(j => j.id ==
  at.jobBase)` still sees `at` narrowed;
- at the start of a loop body, and after the loop, facts rooted at any `var` assigned
  anywhere in that loop body are removed (the loop may have run the assignment before);
- element assignment (`v[i] = e`) kills nothing: index paths are never narrowed;
- facts rooted at immutable roots are never killed.

**Conditions in error.** A row whose operand has the error type (§1) gives, on the side that row
fills, an *unsure* fact for each path some reading of that operand would give: the paths that
differ from `p` only in its part in error and whose root is declared before the condition, or `p`
itself on both sides when the other operand of `p == e` is in error, or `p` with no case when the
case of `p is c` names none (`E3605`), and then, when `p`'s type (an optional unwrapped) is a
variant `V`, `p` of *some case* of `V`. Likewise a `match` arm whose single pattern is a name that is no case of
the variant `V` it matches (`E3603`; a `none` pattern is no name) gives its body, when the scrutinee is a stable path `p`, `p` of *some case* of `V`
as an unsure fact, as `p is c` would (DECISIONS 555, 603). A condition in error that is no row gives no facts. An
unsure fact narrows `T?` to `T`, never to a case, and silences only the findings on that path's
presence (`E3402`, `E3403`, `W3401`, a missing `none` arm, a `none` pattern) and, for a path of
some case of `V`, those that some case of `V` avoids. Such a fact holds the set of cases of `V` a
reading may prove `p` is: every case, from `p is c`. Under ∪ the sets join, and a case fact either
side gives wins; under ∩ they intersect, a fact `p is c` counting as `{c}`, and an empty set leaves
no such fact. A field of `p` that a case in the set declares is no `E3003`, and has that field's
type when every case in the set declaring it gives the same type, else the error type; such a read
is a stable path. `!` ends a stable path: `c.w!.x` takes no some-case fact. A method that one case in the set declares is called as that case's, and one
that several declare has the error type, its arguments checked alone. `p` where the case type of a
case in the set is expected is no `E3002`. What every reading reports stays: a member no case in
the set declares is `E3003`, a field every declaring case in the set marks input is `E3313`, one
every such case deprecates is `W3301`, and every other use of `p` is judged at `V`. A local with no type annotation that an unsure read initialises keeps its `T?`, or its
some-case fact, under an unsure fact, which kills remove. The facts after a statement keep no
unsure fact that both sides of its own condition added (DECISIONS 516, 555).

Examples (all well typed):

```
// a var narrowed by a while condition (sweep_plan.canon's lineage walk, written as a loop)
var at = etcJobs.first(j => j.id == job)            // EtcJob?
while at != none and at.jobBase != none {
  out += [at.jobBase]                               // at: EtcJob, at.jobBase: String
  at = etcJobs.first(j => j.id == at.jobBase)       // kill after the right-hand side
}

// or-chain (sweep_plan.canon's linkAccepts writes it as an if statement)
link == none or kind in (LINK_FAMILIES.get(link) ?? [link])

// rules.canon: and-chain on a local
if tier != none and not tier.totems { … }

// adventurequest.canon: comprehension if-clause
let priorities = [a.priority for a in amps if a.priority != none]   // [Int]

// early exit
fn label(f: Flag) -> String {
  if f.hint == none { return f.label }
  return f.hint                                     // String
}
```

Not narrowed: `xs[0] != none` (index), `f() != none` (call), a `var` inside a loop that
assigns it, and anything after `expect x != none` (a failed `expect` does not stop the test).

---

## 7. Scalars and operators

### 7.1 Operator table

`Num` is `Int`, `Float` or `Float32`. Operands must have the listed types after narrowing. A literal stands for an operand of the other operand's float type (§5.3). Anything else is `E3007`, naming the operator and both
types.

| Operator | Operands | Result |
|---|---|---|
| `+ - * /` | `Int, Int` | `Int` (`/` truncates toward zero) |
| `+ - * /` | `Float, Float` | `Float` |
| `+ - * /` | `Float32, Float32` | `Float32`, computed in binary32 (§7.3) |
| `+ - * /` | `Float32, Float` or `Float, Float32` | `Float`, the `Float32` widened exactly |
| `%` | `Int, Int` | `Int` (sign of the left operand) |
| `+ -` | `Duration, Duration` | `Duration` |
| `*` | `Duration, Int` or `Int, Duration` | `Duration` |
| `/` | `Duration, Int` | `Duration` (truncates toward zero, in ms) |
| `/` | `Duration, Duration` | `Float` |
| `+` | `String, String` | `String` |
| `+` | `[S], [T]` | `[S ⊔ T]` (a plain list) |
| unary `-` | `Int`, `Float`, `Float32`, `Duration` | same |
| `== !=` | comparable (§7.5) | `Bool` |
| `< <= > >=` | orderable (§7.5) | `Bool` |
| `and or` | `Bool, Bool` | `Bool` |
| `not` | `Bool` | `Bool` |
| `in` | `T` and `[T]`, keyed list, table, `{T: V}`, `Range` | `Bool` |
| `is` | variant or `V?`, case name | `Bool` |
| `..`, `..=` | `Int, Int` | `Range` |
| `??` | `T?, T` / `T?, T?` | `T` / `T?` |

Not defined, and therefore `E3007`: `%` on `Float`, `Float32` or `Duration`; `Duration * Float` or `Float32`; `+` on
maps; arithmetic mixing `Int` and `Float` or `Float32` variables; arithmetic on `Bool`, enums or refs.
Evaluation errors (overflow, division by zero, NaN) are in EVALUATION.md §6.

Canon has no bitwise operators (`&`, `^`, `~` are not tokens, GRAMMAR.md §1; `|` is union): the bit functions of STDLIB.md §2.5 take their place.

Compound assignment `x op= e` is `x = x op e`, typed with the table above and assigned back
to `x`'s declared type.

### 7.2 Sized integers (TYP-03)

In expressions every integer type is `Int` (64-bit signed). A sized type is `Int` plus an
implicit range: `Int8` −128..=127, `Int16`, `Int32` likewise, `UInt8` 0..=255, `UInt16`,
`UInt32`, and `UInt64` limited to `0..=9223372036854775807` in this version. The range is
checked at storage points (`E3201`) and, for literals, statically. `code: UInt16` holding
70000 is `E3201`. `code + 1` is an `Int`, and a join or a binding whose later literal lies outside the width is an `Int` (§6.4):
`min(b, -345)`, `o ?? -345` and `[b, 300]` with `b: UInt8` hold `Int`s. An integer literal past 64 bits is `E3201` against the
integer type expected ("does not fit `UInt64`", with the declaration's note); with no expected type,
and as the operand of a `-` that is not folded (§5.3), it is "does not fit `Int`".

**Durations** follow the same model. A `Duration` is a signed 64-bit count of milliseconds in
expressions (overflow is `E4101`, EVALUATION.md §6.3), and a stored `Duration` is limited to
**±9,223,372,036,854 ms**, the range of Go's `time.Duration`, which generated Go getters return
(CODEGEN.md §4.1). The limit is an implicit range, checked like a sized type: at storage points
(`E3201`), statically for literals, on loaded values (WIRE.md §5.1) and on the parameters and
results of translated functions (CONFORMANCE.md §2.3).

### 7.3 Floats

`Float` is IEEE 754 binary64 and `Float32` is IEEE 754 binary32. A float's width is part of its static type (§2): static identity ignores it (§6.1), arithmetic and conversions do not.
- An operation whose float operands are all `Float32` (`+ - * /`, unary `-`, and `abs`, `min`, `max`, `clamp`, `sqrt` and `sum` of STDLIB.md) is computed in binary32: its result is the exact result rounded once to the nearest binary32 value, ties to even, at each operation, never fused with another operation and never held in a wider format.
- An operation with a `Float32` and a `Float` operand widens the `Float32` exactly and is computed in binary64 (§7.1). An `Int` and a float never mix (`E3007`; write `Float32(n)` or `Float(n)`).
- A position that expects a `Float32` rounds a `Float` to the nearest binary32 value (TYP-11; `E3202` if that overflows), and one that expects a `Float` widens a `Float32` exactly (§6.2). A literal takes its context's width (§5.3). `Float32(x)` rounds and `Float(x)` widens explicitly (STDLIB.md §2.1).
- NaN and infinities are never values. Storing one, or rounding a `Float` to a `Float32` at a position that expects one when it overflows, is `E3202`; an operation that produces one at its width (a binary32 overflow, a zero divisor, `Float32(x)` of a `Float` beyond binary32) is `E4104` (EVALUATION.md §6.2). A binary32 result below the smallest normal value is the nearest subnormal or signed zero, as IEEE 754 defines.

### 7.4 Refinements

A refinement never changes the static type (§6.1). It is a predicate checked at storage
points (§6.2), reported at the value's location (EVALUATION.md §4.3):

| Refinement | Allowed on | Holds when | Code |
|---|---|---|---|
| `(lo..hi)`, `(lo..=hi)`, `(lo..)`, `(..=hi)`, `(..hi)` | `Int` (all widths), `Float`, `Duration` | the value is in the range | `E3204` |
| the same | `String` | the length in **bytes** is in the range | `E3204` |
| the same | `[T]`, keyed lists, maps | the number of elements is in the range | `E3204` |
| `(/re/)` | `String` | RE2 **search** finds a match (STD-03) | `E3205` |
| `where p` | any type | `p` evaluates to `true` with `it` bound to the value | `E3206` |
| implicit sized range (§7.2) | integer types | | `E3201` |
| implicit finiteness | `Float`, `Float32` | | `E3202` |
| asset (§13.4) | `String` | the file exists | `E3701`–`E3703`, `E3705`, `E3706` |

Rules:

- Bounds are constant expressions (§15) of the base type (`E3015`); an integer literal is accepted as a `Float` or `Float32` bound. The bounds of a `Float32` refinement are `Float32` constants: a literal bound is a `Float32` literal (§5.3) and a `Float` constant is rounded to binary32, so `Float32(..=0.1)` admits the stored `0.1` and `Float32(..0.7)` excludes it.
- A field's default that is a constant expression (§15), or that reads a field of a record literal built of constants (`(T {}).a`), is checked against the field's refinements as the literal it folds to: at the default, whether or not a value takes it. A `Float32` literal or constant is compared after rounding to binary32, as stored (§7.3) (DECISIONS 412). A default whose type holds a record or a variant is not folded, nor one met once its package's budget is spent (`E4401`, EVALUATION.md §12.2): storage checks it (EVALUATION.md §4.3). A default whose fold reports a finding, a storage finding included, breaks its record (§1), as a constant's fold does (DECISIONS 150, 454). A default that is a list or map literal holding a constant, at any depth, is folded whole: each element that is not itself a literal is checked as a folded default is, at the default, while literal elements and a list literal's own count keep the literal check; a value past binary32 where a `Float32` is stored (a scalar, an element, a map value or a bound) is `E3202` at that value's location, as the evaluator's fold locates it, never a range finding; an enum member written as a value is a literal here; a failing constant read by several defaults or bounds breaks every record that reads it, whatever the order (DECISIONS 412; log 2026-11-28).
- A range refinement on `Bool`, an enum or a record, or a regex on anything but `String`, is
  `E3023`. An invalid RE2 pattern is `E1114` (GRAMMAR.md).
- A range that admits no value of its type is empty, `E3023` (DECISIONS 589): the type's own
  values (each sized integer's and `Duration`'s limits, the finite values of `Float` or `Float32`
  with bounds at that width, a length or a count from 0), narrowed by a named type's own
  refinements (below), are intersected with the range as written, an exclusive end leaving its
  bound out and a missing end open. A range with `lo > hi` (after normalising `..=`) is one.
  `Int8(..-128)`, `Int8(200..)`, `String(..0)`, `Float32(..-3.4028235e38)` and, with `type P =
  Int(0..)`, `P(-5..-1)` are empty; `UInt8(255..=300)` holds 255 and is not. A bound with its own
  finding (`E3015`, `E3201`, `E3202`) is not judged again.
- A refinement on a named type adds to the named type's own refinements: `Penya(..=1000)` with
  `type Penya = Int(0..)` means `0..=1000`. Both are checked. Chained refinements in one type
  expression (`Int(0..)(..=5)`) are `E1103` (GRAMMAR.md).
- On `T?`, a refinement or `where` applies to the non-`none` value only: `Int? where it > 0`
  accepts `none` (GRM-06). In a union, `where` binds to the last alternative.
- `it` in a `where` predicate has the refined type without the refinement being defined (the
  predicate may call functions). `it` is never optional.
- A literal checked against a refined type that it violates is reported statically with the
  same code (`stack: Int(1..) = 0` is a static `E3204`).
- Generated decoders check range and length refinements when they read a value (CODEGEN.md §5.15).

### 7.5 Equality and ordering (TYP-08)

**Comparable** (`==`, `!=`): both operands have the same type (§6.1) up to optionality and up
to `ref T`/`T`. `none == none` is `true`; `none` equals only `none`. Comparing refs into two
different collections is `E3309`. Comparing function values is `E3007`. Other mismatches are
`E3002`.
A string or integer literal compared with a `ref C` or `ref C?`, in either order, is checked against `ref C`, so it is a key (§10.1; DECISIONS 656): `one == "max"`, `"max" == one`. Any other operand that is no ref stays `E3002` (DECISIONS 495).

Equality at evaluation:

| Values | Equal when |
|---|---|
| `Bool`, `Int`, `String`, `Duration`, enum | same value (strings byte-wise) |
| `Float`, `Float32` | IEEE `==` (`-0.0 == 0.0`); a `Float32` against a `Float` after widening it exactly |
| both carry an identity (refs, entries) | same collection and same key |
| records, cases | same type and case, and every field equal (identities ignored) |
| lists, keyed lists | same length and elements equal in order (a keyed list equals a plain list with the same elements) |
| maps | same key set and equal values, **order ignored** |
| tables | same keys in the same order and equal entries |
| ranges | same start and end |
| pairs | component-wise |

Evaluating an equality costs one step per pair of values compared, scalar pairs included
(EVALUATION.md §12.1). A collection that hashes its elements (a set built by `unique`, `duplicates`,
`isUnique`, `intersect`, `union`, `diff`) first converts each element to the call's static
element type, so values equal by this table hash alike; for a `DepUnion` element type that is
the container's computed element type (§11.4 "Symbols after verification").

**Orderable** (`<`, `<=`, `>`, `>=`): both operands `Int`, both floats, of either width (a `Float32` against a `Float` after widening it exactly; a literal takes the other operand's width, §5.3), both `Duration`, both `String` (byte order), or both the same `ordered`
enum (declaration order). Anything else, including `Bool`, refs, lists, records and
non-`ordered` enums, is `E3310`. Optionals are not orderable (`E3403`). Comparisons do not chain
(GRAMMAR.md).

---

## 8. Enums and variants

### 8.1 Enums

- Members are written `Enum.m` or bare with an expected type (§4).
- Members have built-in members: `.name: String` (Canon name), `.index: Int` (position from
  0, retired members included), `.wire: String` (the wire value), `.retired: Bool`, and `.code: Int`
  with `@codes` only (`E3003` otherwise). `E.members` lists them all (STDLIB.md §3, DECISIONS 299).
- The wire values of an enum's members are pairwise distinct (WIRE.md §4.2), so `.wire` names one member.
- `E.typeName: String` is the enum's declared name, unqualified (`"FarmEventKind"`; STDLIB.md §3,
  DECISIONS 306).
- `ordered` makes the enum orderable (§7.5).
- A retired member (`retired FIRE = 1`) still exists for `match` exhaustiveness (§12.6) and
  for generated code. Using it in a value, in Canon source or loaded data, is `E3506`, except
  inside a retired table entry (LOCK.md: a retired entry may name anything) or a `past` slot
  (§8.4).
- An enum with `@codes(T)` requires every member to have an `= integer` value that fits `T`
  (`E3201`); codes are unique (`E3102`).

### 8.2 Variant values

- A case literal is `c { fields }` or `V.c { fields }`. A case whose fields all have defaults
  (or that has no fields) may be written bare: `nothing`, `item` ≡ `item {}` (TYP-19). A bare
  case with a required field is `E3302`.
- The static type of a case literal is the case type `V.c`, which is assignable to `V`.
- `self` inside a case body is the case value, typed `V.c`.

### 8.3 Working with variant values

- `v.kind` has the type `Kind(V)`: an enum whose members are the case names, in declaration
  order. It is not writable in Canon source (generated code calls it `<Variant>Kind`). Its
  members are resolved contextually: `v.kind == item`.
- `v is c` tests the case. `c` must be a case of `v`'s variant (`E3605`). `is` on a
  non-variant is `E3605`; on an enum, write `==`.
- Fields and methods of a case are reachable only on a value typed `V.c`: a case literal, a
  match binding (`item(r) => r.count`) or a path narrowed by `is` (§6.6):

```
if reward is item { total += reward.count }        // reward narrowed to Reward.item
```

- On a value typed `V`, `.f` for a case field is `E3003`, with the hint "narrow with `is` or
  `match`". Built-in members (`.kind`) are always available.

### 8.4 History: `past` (DECISIONS 304)

Retired means "no new use", not "unnameable". Data that describes the past (a ledger of old rows,
a migration map) declares it in its type.

- `past X` is a type when `X` names an enum or a variant, or is `ref T`, or applies a type
  function (or is a `match` type) whose every branch is one of those: the branch selected for a
  value is past (`[past Member(column.values)]`). On any other type it is `E3024`: a list
  (`past [E]`; write `[past E]`), a case type `V.c`, a record. `past` is a contextual keyword (GRAMMAR.md §4.2).
- Statically `past X` is `X`: same members, `match`, operators and assignability in both
  directions.
- At verification (EVALUATION.md §5) a value in a slot declared `past X` may hold the retired
  members or cases of `X` (no `E3506`), or a ref to a retired entry (no `E3502`). Only the
  slot's own enum, variant or ref is concerned: fields of a `past V` case keep their own rules.
  A loaded value follows its slot.
- Every target emits `past X` as `X` (generated enums already hold every member); the lock is
  unchanged (LOCK.md §2). Type text (messages, hover, API `TypeInfo.Expr`) shows `past X`.
- `past` comes only from a written type: an inferred type never carries it (`let a = row.kind`
  is a plain slot, even when `row.kind` is declared `past K`). History is declared.

```
record Role { kinds: [past GrantKind] }       // may list LEVEL_UP_GIFT, retired
let featured: [ref items] = [oldSword]        // E3502: oldSword is retired
let sold: [past ref items] = [oldSword]       // history: allowed
```

---

## 9. Collections

### 9.1 Lists and keyed lists

- `[T]` is an ordered list. `xs[i]` indexes from 0; a negative index counts from the end.
  `xs[r]` with a `Range` is a slice (GRM-13).
- `[T] keyed by f` requires `T` to be a record with a field `f` whose type is `String`, an
  integer type, an enum or a `ref`, possibly refined (`E3012`). A `ref` key is read at its chain's
  leaf key: its literals, wire and order are the leaf's (§4.1, DECISIONS 456). A `ref` key needs a target whose
  own key leads back to a base type: a list keyed by a ref to itself, or a cycle of lists keyed by
  refs to each other, is `E3012` (DECISIONS 316). Keys are unique (`E3102`, at evaluation). An
  entry put in a keyed list keeps its identity when its key is its key field, and is `E4004`
  otherwise (EVALUATION.md §4.2).
- On a keyed list, `xs[k]` and `xs.k` look up **by key** (like a table), and positional access
  is `xs.at(i)`. A `Range` index is still a positional slice. The list methods of STDLIB.md
  apply to its elements. This keeps expression indexing consistent with value paths (API-02),
  where `[n]` on a keyed list is a key.
- A keyed-list `let` may receive elements from `entry` declarations, like a table (§9.3).

### 9.2 Maps

- `{K: V}` keeps insertion order. `K` must be `String`, an integer type, an enum, a `ref`, a
  `Kind`, a `LitUnion` whose base is one of these, or a `DepUnion` (`E3011`). Refinements on
  `K` are allowed and checked per key.
- `m[k]` reads an entry (`E4002` if missing); `m.get(k)` returns `V?`.

### 9.3 Tables

- `table T` and `stable table T` require `T` to be a record type (`E3013`).
- `stable table T` is allowed only as the whole declared type of a top-level `let` (`E6003`,
  LOCK.md), because the lock names it by value.
- A stable table whose record has a `@stable` integer field is coded (LOCK.md §1). Canon source does not change with it: an entry is named by its key, `r.code` reads the code through a ref, and refs are written by key; only generated code and the binary data wire use the code.
- Every entry has `.id: String` (its key) and `.retired: Bool`. Reading `.id` or `.retired` of a record value that is not an entry (a plain `let`, a list element or field that holds no copy of an entry, a record check's `self` on such a value) is `E4003`, an evaluation error at the selection (EVALUATION §7.1).
- `t.k` and `t[k]` look up by key (`k` an identifier, `String` or `ref T`); `t.at(i)` by
  position.
- `entry t.k { … }` requires `t` to be a top-level `let` of the same package whose type is a
  table or a keyed list, and whose initializer is a table literal or a list literal (possibly
  empty: `{}`, `[]`); anything else is `E3103`. Entries are added to that literal, so a loaded or
  computed collection takes none. Its body is a record literal of `T`. For a table, `k` is the
  entry key; for a keyed list, `k` is the value of the key field, which the body must then omit
  (it is filled from `k` before any other field, default or check of the entry is evaluated, DECISIONS 768; giving it is `E3321`). Keys must be unique across the literal and every
  `entry` (`E3101` for tables, `E3102` for keyed lists, naming both locations; static when both
  keys are written in source). Of two duplicates in different files, the first is the earlier in
  (file path bytes, position) order (EVALUATION.md §2.1), never the order files were read in.
  `retired entry` is allowed only on tables (keyed lists have no retirement, LOCK.md §1): elsewhere
  it is `E3103`.
- The keys of a table literal are identifiers; any reserved word the grammar accepts as a name
  is allowed.

### 9.4 Collections of T

A **collection of `T`** is a table of `T` or a keyed list of `T`. Load.defines tables are
collections of `Define`. Only collections can be referenced (§10).

An optional field or let holding a table or keyed list (`[T] keyed by k?`) holds no collection of `T`: it is no level-1 candidate (§10.2), a let path through it is `E3504`, and its entries take no field identity (§6.3); API.md R11 makes them nodes where they are met.

---

## 10. References

### 10.1 Meaning

`ref T` holds the key of an entry of one collection of `T`. Statically it behaves like `T`
wherever `T` is expected (implicit dereference, §6.2), and `r.f` reads the entry's field. `r.id`
is the key for a table target. Wire form: WIRE.md.

### 10.2 Target resolution (RES-03)

`ref X` is resolved from `X`:

- If `X` names a top-level `let` (of this package, `local` included, or imported, or qualified
  `pkg.v`), or a path `v.f.g` through record fields of a top-level `let`, the let and each field before
  the last declared required and of a record type, plain or applied (`h.sub.subs` with `sub:
  Sub(k)`), an alias or a type function that is no `match` standing for its expansion (§11.4), as
  a key read names a let path (DECISIONS 481, 567), the target is that collection. It must be a collection (§9.4), else `E3504`. A path `v.f….g` targets the collection
  held by field `g` of the record instance found at `v.f…`, not a collection of its own:
  `let w: Z = z` names z's instance, and a collection-valued let still re-adopts its entries
  (DECISIONS 315). A path through a table entry or list element (`t.e.f`) is `E3504`: entries are
  many instances; inside the entry, a per-instance `ref T` reaches its own collection (below).
- If `X` names a record type `T`, the target is searched **level by level**. The first level
  with at least one candidate decides; it must have exactly one (`E2103`, listing the
  candidates and asking for `ref name`):
  1. **Enclosing instance.** Let `D` be the record or case whose field type contains this
     `ref`. Candidates: fields, declared in records of the same package, whose type is a
     collection of `T`, in a record type that contains `D` (through fields, lists, maps,
     optionals and variant cases). The ref is resolved **per instance**: against that field of
     the nearest enclosing instance (EVALUATION.md §3.4). A ref in a function signature or a
     `let` annotation skips this level.
  2. **Package.** Top-level lets of the package, `local` included, whose type is a collection of
     `T`.
  3. **Imports.** Public top-level lets of imported packages whose type is a collection of `T`.
- No candidate at any level is `E2103`. Anything else after `ref` is `E3504`.
- Finding a level-2 or level-3 candidate infers an unannotated `local let` (§15). A let whose own
  inference reads the target of a ref still being resolved (a member, an element, or any type
  judgement that needs that target, such as `+` on lists, or deciding a literal's form for a ref
  keyed by a ref, which reads the chain's leaf, DECISIONS 456) is `E3008`; a let that only depends on
  such a let is broken without a finding (§1), whatever the declaration order. A let that is `E3008`
  carries no other finding (warnings included) from its initializer; asking whether a pending
  ref's target is in error is a judgement that needs that target (the ref is resolved first). A ref that resolves to nothing reports no cycle
  (§1).
- A level-1 ref is bound per instance at evaluation; dereferencing or verifying one that no
  enclosing instance has bound is `E3505`, as EVALUATION.md §3.4 specifies.

Examples: `next: [ref Status]` in taxonomy.canon resolves at level 2 to `statuses`. `parent: ref
TalentNode?` in rules.canon resolves at level 1 to `GuildTalentTree.nodes`. `ref items` names
the collection directly.

A public type may refer to a `local` collection of its package (`Param` uses `ref monsters`,
RES-07). Other packages then validate against that collection.

### 10.3 Keys and existence

- A ref is written with a key: a contextual identifier, a string or integer literal of the key
  type (§4.1), a value of type `T` converted to `ref T` (§6.2), or another `ref` of the same
  target.
- Existence is checked at evaluation: a missing key is `E3501` at the ref's location. A ref
  to a retired entry, outside a retired entry and a `past ref` slot (§8.4), is `E3502`. A
  converted entry that does not belong to the target is `E3503`. EVALUATION.md §5 says when. A
  retired entry's record held outside its table (`let x: Item = items.oldSword`) is live data
  there: its contents follow `E3502` and `E3506` like any stored value (DECISIONS 304).
- An entry converts to `ref v.f….g`, and equals such a ref with the same key (`==`, `in`,
  `contains`, `indexOf`), exactly when it is an entry of that instance's `g`, whatever let reached
  it. A let-path ref carries no instance, however it was made: two are equal when their keys are.
  Level-1 refs and other instances' collections are unchanged (DECISIONS 315).
- Refs may form cycles (`next: [ref Status]`), since a ref is a key.

---

## 11. Parameterized records and dependent types

### 11.1 Declarations

- `record R(p: P, …) { … }` and `type F(p: P, …) = type` take **value** parameters. `P` is a
  record type, a `ref` type (DEP-05), an enum or `Bool` (the finite scrutinees of §11.2's
  type-level `match`); a parameter of another type (`K?`, `Int`, …) is `E3806` at its
  declaration.
- The parameters are in scope in field types, defaults and checks of `R`, and in the body of
  `F`.
- `R(args)` and `F(args)` need exactly the declared number of arguments, each checked against
  its parameter type (a `ref` argument dereferences, so `Param(eventType)` with `eventType: ref
  eventTypes` is fine). Wrong arity or type is `E3806`. A bare name `R` is zero arguments, so a
  field typed `R` or a typed literal `R { … }` of a parameterized `R` is `E3806` too.
- An argument of type `P?` given to a `P` parameter of a type function `F` is accepted: when it
  reads `none`, `F(…)` computes `Never` (§11.6, DECISIONS 307). Given to a record `R(args)`, it
  stays `E3806`: a record type cannot be `Never`. Narrow the argument first (`if x != none`), or
  type the field with a type function (DECISIONS 305).
- An applied record instance keeps the arguments it was built with (DECISIONS 220 `Bind`; an
  amended copy keeps them too): its dependent fields are judged against its own arguments. Stored
  where the computed type applies the same record to different arguments (`l: x.l` into a
  record whose `L(ev)` computes `L(b)` while `x.l` was built as `L(a)`), it is `E3802` at that
  field.
- The arguments of an applied record are read when the instance is built (DECISIONS 220), while a
  level-1 `ref` binds only when the enclosing record instance is complete (EVALUATION.md §3.4). An
  argument read through such a ref, as `h: AD(kind.shape)` is where `kind: ref kinds` is a ref into
  the enclosing record's own table, is therefore `E3505` at the enclosing record literal, its path ending at the field, whatever the emit. The way out
  is a type function over the argument (`h: Param(kind.shape)`, `type Param(s: Shape) = match s { … }`),
  which the checker accepts there.
- An argument must be a stable path rooted at a type parameter, an **earlier** field of the
  same record, or the binder of a dependent map (§11.5). A later field, the field itself, or any
  other expression is `E3805` (for fields) or `E3803` (otherwise). An optional segment inside the
  path (`ev.sub.k` with `sub: Sub?`) is `E3803` (DECISIONS 307). A path may read through a field typed by an applied record (`sub.kind` with `sub: Sub(goal)`, §11.3). An argument whose static type is a dependent value (`F(*)`) fits no parameter: `E3806`; pass the driver it is computed from (`Aim(goal)`). The arguments of the value forms
  `F(a…).members` and `F(a…).typeName` are ordinary expressions instead (§4.3).

### 11.2 Type functions

The body of a type function is a type, possibly a **type-level `match`**:

```
type Param(e: EventType) = match e.param {
  monster     => ref monsters
  none_, stat => Never
  …
}
```

- The scrutinee must be a stable path of enum or `Bool` type rooted at a parameter (`E3803`).
- Patterns are members of that enum (or `true`/`false`), or `_`. Exhaustiveness follows §12.6
  (`E3601`); duplicates are `E3602`.
- Result types may not have a refinement that depends on a parameter (`E3803`). They may be
  any other type, including `Never`, refs to `local` collections and other type applications.

### 11.3 Static view of parameterized records (TYP-18)

`R(x)` has the static identity `R(_)` (§6.1). Field reads on it give the field's declared type
with parameters erased: a field whose type mentions a parameter has the static type of §11.4.

### 11.4 Static view of dependent values (DEP-01)

A field or value whose declared type is an application `F(args)` of a `match`-bodied type
function (or contains one) has the static type `DepUnion(F)`, printed `F(*)`. An application of
any other type function is its expansion, like an alias (§13.1): `SK(k)` with `type SK(k: K) =
P(k) | "none"` is `P(*) | "none"`. A field whose declared type is such an application is required or
optional by its own declaration, whatever its expansion: `w: PO(o)` with `type PO(k: K) = Int?` is a
required field whose values include `none` (it must be written; DECISIONS 685), and `w: PO(o)?` is
`T??`, `E3401`, as is an optional position applying a `match` function one of whose arms is optional
(an arm counts as optional through the applications it makes): `none` would have two encodings (BINARY.md §8).
The way out is a required position over arms that are all optional, `v: M(o) = none`. An optional
position so refused recovers as an error, so its reads add no finding (§1); one over a type function
with a branch in error (broken by `E3021`, or an unknown type) is not judged.
A `DepUnion` supports only:

- `==` and `!=` with the same `DepUnion` or with `none`, and flow narrowing on `!= none`;
- interpolation and `String(x)`;
- being passed to `fail`/`warn`, stored in a field or list of the same declared type, or
  returned from a function whose return type is that `DepUnion`'s type application;
- when every branch is an enum, the enum value members `.name`, `.index`, `.wire`, `.retired`,
  and `.code` when every branch has `@codes` (`E3003` otherwise) (§8.1, DECISIONS 306).

Anything else (any other field access, arithmetic, passing it as a `ref items`) is `E3804`; so
is a literal typed against a dependent value's static view (`P(*)`, or a record applied to a
binder) outside a dependent field, its list, a declaration of the dependent type, or a kept dependent map (§11.5) (DECISIONS 338, 408). There
is no branch narrowing in this version, enum branches included: `match` on the discriminating
field (`e.param`), not on the dependent value.

**Literals.** When a literal gives a value to a dependent field, the value is checked against the
union of the branches: any scalar literal a branch takes is accepted, a bare identifier stays
**symbolic**, and string and integer literals are kept as written; a float, `Bool` or `Duration`
literal keeps its type and is judged at verification (DECISIONS 267). The value is converted to the
computed branch at evaluation (§11.6): only literals convert (§6.2; a loaded wire value counts as a
literal), so a computed `Int` given to a `Float` branch, or a computed `String` given to a `ref`
branch, is `E3802`. `none` given to a non-optional dependent field is accepted here when a branch is
optional and judged at verification against the computed type (`E3801` for `Never`, else `E3802`).

**Symbols after verification.** A symbolic identifier kept as written (in a check, a function,
a value of stage A) that meets a converted dependent value — as the other operand of `==`/`!=`,
in `in`, as a lookup key, as an element of a set built-in (§7.5) — is resolved against that
value's type (for a container, its computed element or key type); one naming nothing there is
unequal, with no finding.

### 11.5 Dependent maps

`{k in c: T(k)}` is a map keyed by `ref c`, where `c` names a collection (§10.2). The value type
`T(k)` may use the binder `k`. Statically the map is `{ref c: DepUnion}` if `T(k)` depends on
`k`, else `{ref c: T}`. Its literal keys are resolved against `ref c`, and they alone bind `k`: a map nested in a value,
whatever its key type, never rebinds it (DECISIONS 338). Each value is checked at
evaluation against `T` applied to its key (§11.6). A dependent map is **kept** when `T(k)` reads `k` and every type argument in it is `k` or the binder of a dependent map inside it. A read of a kept map (a name, a field, an element, a map value, a call's result) has the map's own type, not the static view, and a literal typed against it binds `k` to each of its keys: `m == { a: … }` and `m.union({ a: … })` check each value against `T` applied to its key. `union` on a kept map takes and returns its type; on another map whose type reads a key binder, it is `E3804` (§11.4; DECISIONS 338, 408). A map whose **key** type is a dependent
type (`{SpecificKey(e): …}`) has `DepUnion` keys.

### 11.6 Evaluation of dependent types (DEP-02)

- Type functions are evaluated at evaluation time, in verification (EVALUATION.md §5), once per
  value, with the actual argument values. The steps count toward the budget: a type written at a
  field, an application inside its container type included, is computed once per record, whatever
  its container holds; one a computed type nests, once per element (DECISIONS 265).
- A value that does not fit the computed type is `E3802`: "value does not match
  `Param(COMBAT_KILL_FFA)` = `Never`". Symbolic identifiers are resolved against the computed
  type there (member, case or key), and fail with `E3802` if the computed type has no such
  name. A key that names no entry of a computed `ref` target is `E3501`.
- `none` is always valid for an optional dependent field.
- A **non-optional** field whose computed type is `Never` makes the value unbuildable:
  `E3801` at the value (TYP-13).
- An optional argument (§11.1) that reads `none` makes `F(…)` compute `Never` without evaluating
  its body (DECISIONS 307): a required field is then `E3801`, a list element `E3802`, and an
  optional field accepts only `none`. In loaded data a required field that is absent is `E3302`
  first (WIRE.md §5.4); a present one decodes as a symbol for verification's `E3801`.
- Two dependent-map types that differ only in their binders' names are one type: a kept literal
  judged at one is judged at the other, once (DECISIONS 446).

### 11.7 What other documents do with them

CODEGEN.md emits the union of the branches with a branch enum named `<Alias>Branch` (DEP-03,
DEP-04, CODEGEN.md §5.6); VIEWMODEL.md encodes the type function (VM-02). Neither changes the rules
above.

---

## 12. Functions, lambdas and control flow

### 12.1 Declarations

- Parameter and return types are required. A parameter default is a constant expression
  (§15, `E3015`) checked against the parameter type.
- Top-level functions, methods and `export fn`s share the namespace rules of §3. There is no
  overloading of user functions.
- Every path through a function body that can complete normally must end in `return e`
  (`E3006`). `return` without a value in a function is `E3019`.
- Recursion, including mutual recursion, is allowed (the budget bounds it), except between translated functions (CONFORMANCE.md §2.5).
- Methods (`fn m(self, …)`) exist in record and case bodies. Inside them, fields are in scope
  (§3.3). `self` must be the first parameter and only there.
- A method written in a variant body outside any case applies to every case: `self` is the
  variant value, typed `V`; no field is in scope (a variant has none of its own); the body reads
  the case through `self.kind`, `match self` or `is`. Its body is checked like any method's.
  A `check` written there is read the same way. A case value has the variant's methods too (a
  bare call in the case body finds them after the case's own), so they share the case's names: a
  variant-level method named `kind` is `E2105`, one named like a field of a case is `E2104`, and a
  case method named like a variant-level method is `E2106` (no override, so no dispatch rule).

### 12.2 Calls

- `f(a, b, name: c)`: positional arguments first, then named ones. An unknown name, a
  parameter given twice, a missing parameter without default, or too many arguments is
  `E3004`. Calling something that is not a function is `E3005`, a type function applied in value
  position included, except as `F(a…).members` or `F(a…).typeName` (§4.3, DECISIONS 306).
- Built-in functions and methods are generic (STDLIB.md). Type parameters are bound from the
  arguments left to right, **non-lambda arguments first**, then lambdas are checked with the
  bound parameter types. A type parameter that appears only in a lambda's result is taken from
  the lambda body. If a type parameter is still unbound, the expected type of the call is used,
  else `E3008`. Refinements are dropped when binding (`[Int(1..)]` binds `T = Int`). Refs bind
  as refs: `reachable(from: initialStatus, next: .next)` binds `T = ref Status`. A `Num`, `NumD` or `Flt` type parameter is bound to the join (§6.4) of its arguments, typed as follows (STDLIB.md §1.1; DECISIONS 572). Literals, and `if`, `match` or `??` arguments whose every result is a literal, are left out of the join; when every argument is a literal, the binding is the join of the literals' types (an integer literal is `Int`, `Float` for `Flt`). Every other argument that is not an `if`, `match` or `??` is synthesized first. Then each `if`, `match` or `??` argument is checked, left to right, against the join so far, so its context-typed results (`none`, `[]`, enum members, ref-key strings, record literals) take that join; in it, each non-literal float result keeps its own width, and each numeric-literal result (a literal, negated or parenthesised, or arithmetic of literals only) takes the join of its non-literal float sibling results. Its type, the join of its results, joins the binding; with no join so far it is synthesized. Every argument is then checked against the binding. When an argument's type fails the parameter's constraint, the binding is the first argument's type, so the finding lands on the argument at fault.
- The only overloads are those listed in STDLIB.md (arity overloads such as `first()` /
  `first(pred)`, `next:` accepting `fn(T) -> [T]` or `fn(T) -> T?`, and `pow`'s exponent: `Int` or `Float`, chosen by its static type (STDLIB.md §2.2)).

### 12.3 Function types (GRM-15)

- `fn(T, U) -> R` is a type. It may be used only as the type of a function parameter or of a
  local `let` or `var`. Anywhere else (record field, top-level `let`, `const`, element of a
  list or map, return type) is `E3306`. Function values are never emitted.
- A top-level `fn` name used as a value has its function type. Methods and built-in functions
  cannot be used as values (`E3016`); write a lambda (`x => abs(x)`) or the shorthand
  (`.minutes()`).

### 12.4 Lambdas

- `x => e`, `(a, b) => e`, and the shorthand `.f` / `.m(args)` (meaning `x => x.f`).
- A lambda needs an expected function type; its parameters take the expected parameter types.
  Without one it is `E3008`. The body is checked against the expected result type if that type
  is known, else synthesized.
- A two-parameter lambda checked against `fn(Pair(A, B)) -> R` destructures the pair.
- A lambda captures by value (§6.6 for facts). It cannot assign: its body is an expression.

### 12.5 Pairs

`Pair(A, B)` is produced by `enumerate()`, `zip()`, `pairs()` and map iteration. It cannot be
written as a type. It is consumed by two-name binders: `for i, x in …`, comprehension `for k,
v in …`, and two-parameter lambdas. Binding a pair to one name is allowed; the name can then
only be passed on. Its text form is `(a, b)` (STDLIB.md).

### 12.6 `match` (TYP-20)

- Scrutinee types: an enum, a variant, `Bool`, `Kind(V)`, or an optional of these (`E3604`
  otherwise).
- Patterns: members (enum, `Kind`), cases with an optional binding `c(x)` (variants), `true` /
  `false`, `none` (optionals only), `_`. Qualified forms `E.m`, `V.c` are accepted. A pattern that
  is not of the scrutinee's type, or a binding on a non-variant pattern, is `E3603`. No other
  literal patterns in this version.
- A binding `c(x)` gives `x` the case type `V.c`.
- **Exhaustiveness**: every member or case, **retired ones included**, plus `none` for an
  optional, must be covered, or `_` must be present (`E3601`, listing what is missing). A
  pattern already covered by an earlier arm is `E3602`. A `_` when everything is covered is
  `W3601`.
- A `match` expression's arms are checked against the expected type, or joined (§6.4). A
  `match` statement's arms may be blocks.

### 12.7 Statements

| Statement | Rule |
|---|---|
| `let x = e`, `let x: T = e` | `x` is immutable; without `T`, `e` is synthesized |
| `var x = e`, `var x: T = e` | the declared or synthesized type is fixed for `x`'s scope |
| `x = e`, `x op= e` | `x` must be a `var` (`E3017` for lets, parameters, loop variables, fields; `E3017` too for a target that is no name, such as `1` or `f()`, DECISIONS 428) |
| `x[i]… = e` | the root must be a `var`; any depth of indexes (`m[k][0] = v`) |
| `x.f = e` | `E3307` (records are values: rebuild with spread) |
| `for x in e` | `e` is a list, keyed list, table (entries), `Range` (`Int`) or a list of pairs |
| `for a, b in e` | `e` is a map (key, value) or a sequence of pairs; anything else `E3018`. A map needs two names: `for k in m` is `E3018` (use `m.keys()`) |
| `while c`, `if c` | `c ⇐ Bool` |
| `break`, `continue` | inside a loop (`E1134`, GRAMMAR.md) |
| `return e` | only in a function (`E1135`, GRAMMAR.md); a function's `return` needs a value (`E3019`) |
| expression statement | must be a call to a user function, `fail` or `warn`; any other expression is `E3020` (it would have no effect) |
| `expect …` | only in test blocks (`E1130`, GRAMMAR.md; EVALUATION.md §10) |

---

## 13. Other types

### 13.1 Aliases

- `type A = T` names `T`; `A` is the same type as `T` everywhere (§6.1).
- A type function (§11) is an alias with parameters.
- An alias that refers to itself, directly or through other aliases, without passing through a
  record, is `E3021`.
- A record that contains itself through fields without an optional, list, map or ref on the
  way can never be built: `E3022`.
- An alias of a record can be used in a typed literal (`Cfg { … }`). An alias is never callable
  as a conversion function.

### 13.2 String-literal unions (TYP-09)

- `A | "lit" | …`: the alternatives other than the first are string literals, parentheses
  allowed (`("a")`); anything else there is a type, `E3028`: a type name, a refined literal
  (`"x" where …`), or a literal inside a type (`"x"?`, `["x"]`, `{"x": Int}`) (there are no unions of types: a variant is the tagged form). `A` must have a
  string wire form: `String` (possibly refined), an enum without `@json(codes)`, a `ref` whose
  key type has a string wire form, or a type application whose branches do (`E3002`
  otherwise: a `@json(codes)` enum, or a `ref` keyed by one, is written as a number).
  `Never | "default"` accepts only `"default"`.
- A value of the union is either an `A` or one of the literals. Such unions are valid map keys.
- A string literal equal to one of the literals is that literal, even if `A` would also accept
  it (TYP-09: "the literal wins"). Any other string literal is an `A`, checked statically against
  `A` (§5.3): its refinement, and for a `ref` its chain's leaf key.
- A union whose `A` its resolution refuses (`E3002`) is the error type (§1) for every value checked
  against it, whatever the order of checks, so the type's finding is the only one. It is judged
  only from a conclusive read: while a ref chain of `A` is still resolving it is not yet refused,
  and judging it never forces a resolution the value's own typing would not (DECISIONS 461).
- Operations: `==` / `!=` with a string literal of the union or with an `A`, interpolation,
  `String(x)`. The list is exhaustive: `==` between two values of the union is `E3007`.

### 13.3 `Range` (TYP-12)

- A `Range` value is an **integer** range: `start`, `end` (exclusive) and whether the end is
  open. `a..=b` stores `end = b + 1` (`E4101` if `b` is the largest `Int`). `a..` is open;
  iterating it past the largest `Int` is `E4101` (EVALUATION.md §6.1).
- `r.start: Int`; `r.end: Int` (`E4002` on an open range at evaluation).
- Ranges of `Float` or `Duration` exist only inside refinements; as values they are `E3025`
  (this narrows TYP-12, which allowed `Duration` range values).
- A range without a start (`..b`) is allowed only as a slice index; as a value it is `E3025`.

### 13.4 Assets (TYP-21, DECISIONS 19)

- `asset(root, ext: [a, b])` is `String` with an asset refinement. `root` is a string literal
  without interpolation in the `load` path syntax (`"@resource/Icon/Item"`), so the directories a
  package lists are known from its sources (DECISIONS 330), `ext` a list of symbols (bare
  extensions, without the dot). A root that is not a string literal, or an `ext` that is not a
  bracketed list, does not parse (GRAMMAR.md §5, `E1116`); bad arguments that parse, an
  interpolated root included, are `E3704` (DECISIONS 367). The root is listed by its real path,
  links resolved, and every symbolic link on the way to the file (in the root's own path, a folder
  or the file itself) follows `load.dir`'s bounds (WIRE.md §6.5): it is followed only when its
  target resolves inside a declared root or the project. A file reached only through a link outside
  them is `E3706`, naming the first such link; a dangling or looping link holds nothing (`E3701`)
  (DECISIONS 376).
- A value is a path relative to the root, with `/` separators and no empty segment, `.`, `..`,
  leading `/` or `\` (`E3703`).
- Its extension (after the last `.` of the last segment) must be one of `ext`, compared exactly
  (`E3702`).
- The file must exist under the root, matched **exactly and case-sensitively**, byte for byte,
  on every platform. A file that differs only in letter case is a missing file: `E3701`. Legacy
  case drift is fixed by a script, never tolerated by the language (DECISIONS 19).
- Under an optional root not present on this machine (SPEC §3.1) there is no listing to match
  against: each asset value is `E3705`, naming the root, instead of `E3701` (DECISIONS 332).
- Checked at evaluation, at storage points (EVALUATION.md §5). Directory listings may be cached
  per build.

### 13.5 `Never`

`Never` has no values. `Never?` accepts only `none`. A non-optional field of type `Never`
(directly or computed, §11.6) is `E3801`.

### 13.6 `_`

`_` is allowed only as (part of) a widget parameter type (`E3002` elsewhere). It matches any
type (VIEWMODEL.md).

---

## 14. Runtime inputs: typing (TYP-17)

EVALUATION.md §11 gives the declaration rules and their codes (`E19xx`). For typing:

- An input field (`apiKey: input String(1..)? from env "…"`) **does not exist in Canon
  values**. It is absent from literals, defaults, spreads, loaded data and the text form.
- Giving it in a record literal is `E3312`. A loaded object with a key equal to its wire name
  is `E3312` (WIRE.md).
- Reading it (`config.gen.apiKey`, or `apiKey` in the record body) is `E3313`, in any
  expression, check, function or view, and as (part of) a type-function argument (`p: P(k)` with
  `k` an input: a dependent type cannot be judged at build time, §11.6).
- A record whose only fields are inputs still has a value: `gen: Gen = {}` is valid.

---

## 15. Constants and top-level values

- `const NAME = e` is inferred by synthesis. `e` is a **constant expression**: literals, other
  constants (any package), operators, collection literals, record and case literals (below), a
  field read of any of these (`ZR.k`, `lib.TT.a`, `(T {}).a`), and built-in functions and methods
  (TYP-14). A call to a user function, `load`, a `let`, or anything else is `E3015`.
- Constant expressions are also required for refinement bounds, parameter defaults,
  `@codes` values and enum member values (`E3015`).
- Constants are evaluated when first needed, including during type checking. A cycle between
  constants is `E4301` (EVALUATION.md §3). "First needed" is per evaluator: a constant folded
  during checking and forced again in stage A is evaluated, and charged, twice, on the one counter
  of the invocation (EVALUATION.md §12.2).
- A fold that fails without a finding in its owner's bag is `E3015` at the expression, except
  one that reads a constant whose declaration already holds an error: its owner breaks with that
  error as the one finding (DECISIONS 150).
- A constant expression may build a record or a case once that body is complete (its fields resolved, its defaults checked, the `where` predicates of its field types checked, DECISIONS 454); a body still being completed when the fold reaches it (the bound's own record or case) is `E3015` `notConstant`, and one declared later is completed first: declaration order does not matter (§3.2).
- A public top-level `let` needs a type annotation (`E3001`). A `local let` without one is
  synthesized when first needed; a cycle among such inferences is `E3008`.
- A field default (TYP-15) may use constants, **earlier** fields of the same record, record parameters, built-in functions, and a field of a record literal built of these (`(T {}).a`); anything else (a package `let`, a user function, a later field) is `E3010`. `self.f`, parentheses aside, for an
  earlier field is that field; anything else on `self` is `E3010`, its variant naming the way out (a
  bare `self`, a later field or the field itself: name an earlier field; `self.kind` or `self is c`
  in a case: write the literal; `self.id` or `self.retired`: write the value in the entry); `is` on a
  non-variant stays `E3605` (DECISIONS 465).
- An optional field's default is `none`: a field `x: T?` without a default holds `none` when no
  value is given. Writing `x: T? = none` is `W3001` (one form per meaning), and `canon fmt` removes
  the `= none` (FORMATTER.md §10; DECISIONS 319).

---

## 16. `@deprecated` (TYP-22)

- A `@deprecated("why")` field, member or entry is still loaded, type-checked, verified,
  emitted and fingerprinted. It has no other effect.
- In **Canon source**, giving a deprecated field a value in a literal, using a deprecated enum
  member, referencing a deprecated entry, or reading a deprecated field in an expression (a type
  argument included, §11) is `W3301` at that use. Loaded data never triggers it (legacy files are full of such fields).
  Naming a deprecated field or member in a view item (a field line, group entry, column or
  filter: VIEWMODEL.md W1642 covers the group case) or in a translation key (I18N.md K9) is not a
  use; an expression inside a view (a template, `when`, `hidden`) is. A studio member named by
  `icon:`, `tone:`, `unit:` or `@menu` is a use.
- `W3301` replaces the `W1003` proposed in TYP-22, because FMT-03 also claims `W1003`.

---

## 17. Examples under strict optionals

Every place in `examples/` that DECISIONS 17 affected proves presence explicitly. The forms in use
(lines as of 2026-09-23):

| File:line | Written | Why it type-checks |
|---|---|---|
| teamboard/taxonomy.canon:325 | `columns.active().first()!.statuses[0]` | `!` (§6.5); `E4001` if the deck had no column |
| teamboard/taxonomy.canon:329 | `severities.active().first(.default)!` | `!`; the package check guarantees one default |
| teamboard/taxonomy.canon:346 | `check columns.active().first()!.statuses.len() == 1` | `!` |
| teamboard/taxonomy.canon:396–397 | `export fn columnOf(s: ref Status) -> ref Column?` returns `columns.active().first(…)` | a `Column?` is a `ref Column?` (rows `T ≤ ref T` and `S? ≤ T?` of §6.2) |
| balance/parity/sweep_plan.canon:143 | `etcJobs.first(j => j.id == job)!` | `!` |
| balance/parity/sweep_plan.canon:148–149 | `let base = etcJobs.first(…)?.jobBase`, then `if base != none and base != job` | chaining ends on the optional `jobBase` (`String?`, §6.5); `and` narrows `base` |
| balance/parity/sweep_plan.canon:169 | `if link != none { return kind in (LINK_FAMILIES.get(link) ?? [link]) }` | `if` narrowing of a parameter; `??` |
| balance/parity/sweep_plan.canon:260–261 | `w?.item.id ?? ""`, `w?.item.value ?? 0` | one `?.` on the optional `w`; `item` is not optional (§6.5) |
| resource/rules/rules.canon:86–88 | `let anyJob = jobs.values().first()`, then `if anyJob != none { … anyJob.compared() … }` | `if` narrowing of a local |
| resource/rules/rules.canon:171 | `if tier != none and not tier.totems` | `and` narrowing |
| resource/adventurequest/adventurequest.canon:183 | `[a.priority for a in amps if a.priority != none]` | comprehension `if` narrowing: `[Int]` |
| resource/events/event.canon:172 | `itemId: II_GEN_MAT_MOONSTONE` | a symbolic key (§4.1): no optional involved |

---

## Diagnostics

Severity `error` unless stated. "When" is static unless it says "evaluation".

Messages (templates and typed arguments) are defined only in [ERRORS.md](ERRORS.md), the single
source of diagnostics (DECISIONS 27); this table says when each code fires.

| Code | Severity | Trigger |
|---|---|---|
| E2001 | error | two packages in one directory, neither being the directory's (§3.1) |
| E2002 | error | cyclic imports |
| E2003 | error | import of a package that does not exist |
| E2004 | error | selective import of a missing or `local` name |
| E2005 | error | two imports, or an import and a declaration, bind one name |
| E2006 | error | package line of a descendant or unrelated package |
| E2007 | error | an import of a package of a later tier (§3.1) |
| E2101 | error | §4.2 |
| E2102 | error | name found by no step of §3.3 |
| E2103 | error | §10.2 |
| E2104 | error | §3.6 |
| E2105 | error | field or method `id`/`retired` on a table element, `kind` on a case, member `members`, `typeName` or `named` on an enum |
| E2106 | error | duplicate declaration, field, member, case, method or parameter |
| E2107 | error | redeclaration in one block |
| E2108 | error | `self` outside a record, case or variant body |
| E2109 | error | `it` outside a refinement predicate |
| E2110 | error | wrong kind of name for the position |
| E2111 | error | §3.7 |
| E3001 | error | SPEC §4.2 |
| E3002 | error | assignability failure (§6.2), and the misc cases listed in §5.2, §13 |
| E3003 | error | unknown member, case field on an un-narrowed variant, `.code` without `@codes`, `m.k` on a map |
| E3004 | error | §12.2 (a positional argument after a named one, or a name given twice, is `E1121`, GRAMMAR.md) |
| E3005 | error | calling something that is not a function |
| E3006 | error | §12.1 |
| E3007 | error | §7.1, function equality |
| E3008 | error | `none`, `[]`, lambda without expected type, unbound type parameter, both operands context-dependent (arithmetic: without an `Int`, `Float`, `Float32` or list expected type), inference cycle |
| E3010 | error | §15 |
| E3011 | error | §9.2 |
| E3012 | error | §9.1 |
| E3013 | error | §9.3 |
| E3015 | error | §15, §7.4 |
| E3016 | error | §4.3, §12.3 |
| E3017 | error | §12.7 |
| E3018 | error | §12.7 |
| E3019 | error | bare `return` in a function (§12.1) |
| E3020 | error | expression statement that is not a call |
| E3021 | error | §13.1 |
| E3022 | error | §13.1 |
| E3023 | error | §7.4, empty range |
| E3025 | error | §13.3 |
| E3101 | error | static or evaluation (§9.3) |
| E3102 | error | evaluation: keyed list keys, `@codes`, `@stable` (LOCK.md) |
| E3103 | error | §9.3 |
| E3201 | error | sized integer, `Duration` range (§7.2) or `@codes` range; static for literals, else evaluation |
| E3202 | error | NaN or infinity stored, or a `Float` rounded to `Float32` that overflows (evaluation); a `Float32` literal that overflows (static) |
| E3204 | error | range or length refinement (static for literals, else evaluation) |
| E3205 | error | regex refinement |
| E3206 | error | `where` predicate is false (evaluation) |
| E3301 | error | unknown field in a literal (and in loaded data, WIRE.md) |
| E3302 | error | missing required field |
| E3303 | error | §5.2 |
| E3304 | error | §5.2 |
| E3305 | error | §5.2 |
| E3306 | error | §12.3 |
| E3307 | error | §12.7 |
| E3308 | error | §6.4 |
| E3309 | error | §7.5 |
| E3310 | error | §7.5 |
| E3311 | error | §5.3 |
| E3312 | error | §14 |
| E3313 | error | §14 |
| E3314 | error | STDLIB.md `sum` |
| E3320 | error | §5.2 |
| E3321 | error | §5.2 |
| E3322 | error | map literal or comprehension (static or evaluation) |
| E3323 | error | §5.2 |
| E3401 | error | `T??` is not a type |
| E3402 | error | §6.5 |
| E3403 | error | §6.5 |
| E3501 | error | dangling ref (evaluation) |
| E3502 | error | evaluation |
| E3503 | error | `T → ref T` conversion (evaluation) |
| E3504 | error | §10.2 |
| E3505 | error | level-1 ref outside an instance (evaluation) |
| E3506 | error | retired member or case used in a value (evaluation) |
| E3601 | error | §12.6, §11.2 |
| E3602 | error | a `match` pattern already covered |
| E3603 | error | a pattern that is not a member or case of the scrutinee's type |
| E3604 | error | `match` on a type that cannot be matched |
| E3605 | error | §8.3 |
| E3701 | error | missing file, including a letter-case-only match (evaluation) |
| E3702 | error | evaluation |
| E3703 | error | evaluation |
| E3704 | error | static |
| E3705 | error | an asset under an optional root absent on this machine (evaluation, §13.4) |
| E3706 | error | an asset reached only through a symbolic link outside the roots and the project (evaluation, §13.4) |
| E3801 | error | evaluation |
| E3802 | error | evaluation |
| E3803 | error | §11.1, §11.2 |
| E3804 | error | §4.3, §11.4 |
| E3805 | error | §11.1 |
| E3806 | error | §4.3, §11.1 |
| W3001 | warning | §15 |
| W3002 | warning | §4.3 |
| E3026 | error | §5.1 (STDLIB.md §5) |
| E3027 | error | §4.1 |
| E3028 | error | §13.2 |
| W3301 | warning | §16 |
| W3401 | warning | §6.5 |
| W3601 | warning | §12.6 |

Codes referenced but owned elsewhere: `E1103`, `E1105`, `E1114`, `E1121`, `E1130`, `E1134`, `E1135`
(GRAMMAR.md); `E6003` (LOCK.md); `E3203` and `E3315`–`E3318` (WIRE.md §13: wire decoding and
encoding; `E3316` also covers an `@json` form that does not apply to the field's type, WIRE.md
§4.1), `E7002` (WIRE.md); `E4001`, `E4002`, `E4101`, `E4301` (EVALUATION.md); `E19xx`
(EVALUATION.md). The single catalogue of every code is [ERRORS.md](ERRORS.md).
