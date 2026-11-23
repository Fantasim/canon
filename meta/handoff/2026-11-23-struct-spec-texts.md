# STRUCT gate: spec texts owed (sources for SPEC-STRUCT)

## CODEGEN §2.7 (CPP-STRUCT builder's proposal; replaces steps (4) and (5) of the "C++ declares before use" bullet)

"(4) `namespace detail {`: `struct <P>Access;`, `struct <P>Make;`, the decoder declarations (one per class of the
package decoded from JSON, declaration order), then the pure translated functions (T3): the translated methods' in
declaration order, then those of the package-level fns with a structured parameter (§5.10), each defined here, but one
whose result is a record or an optional record, which is only declared (`inline R f(…);`), `}  // namespace detail`;
(5) the classes: records, variants and rows of other packages' records (topologically sorted, above; a translated
method whose signature names a record, a variant or a ref is only declared in its class, `R f(…) const;`), then
`namespace detail {` with the definition of `<P>Make` (§5.14) `}  // namespace detail`, containers, value accessors,
the free `Load<V>` of values of other packages' records (§5.9), the inline definitions of the hooks that fill resolved
refs (declared in `<P>Make`, defined here since they read the value accessors), then, in `namespace detail {` … `}  //
namespace detail`, the definitions of the pure functions (4) declares, in its order, then the definitions of the
translated methods declared in their class (`inline R C::f(…) const { … }`, declaration order), package-level export
fns (one with a structured parameter as its public function, its pure one being (4)'s), snapshot and store, inputs;"

## CONFORMANCE §7.2 addition (CPP-STRUCT builder's wording)

"…a list input as the offset and length of its elements in a per-input `constexpr` array `k<Fn><Input>Pool`, its
elements written as a vector's members are (a `String` as its `const char*` and length), one placeholder when every
list is empty; the loop builds from it a `std::vector` of the getter element type (a `String` element copied into a
`std::string`)."

## Other texts owed (rulings in meta/decisions/log-2026-11-23.md)

- CONFORMANCE §3: the `xs[i]` row (Go `rt.Index(xs, i)`, the element then `int64(…)` for a sized integer,
  `rt.DurationToMs(…)` for a Duration; C++ `canon::At`, the element widened; TS `canonAt`), and `xs.len()` (Go
  `int64(xs.Len())`, C++ `static_cast<int64_t>(xs.size())`, TS `.length`) if absent.
- CODEGEN §6.3: `rt.Index` and `rt.MakeList` are public API (public Go signatures take `rt.List[T]`).
- CONFORMANCE §2.2/§2.3: a presence read is `false` where a case step does not hold (and where an optional step is none).
- IMPLEMENTATION-PLAN §4.5, Coalesce: "Y of T's type (the place's wrap is outside)" (IR-STRUCTFIX).
- CODEGEN §5.10: TypeScript writes a `Let` in expression position as an arrow function called with the value, and an
  optional store check of a non-identifier value through a `$0v` arrow; an optional `match` tests presence first in
  every target (`if (x === null)` in TypeScript, the subject then written `x as T` unless TypeScript already types it T).
- CONFORMANCE §7.2: lists print `[e1, e2]`, each element as the target prints that scalar elsewhere; the record-result
  code-mismatch message and the absent optional sub-record message are each target's (spec gap: state them as built,
  owed alignment in CLEANUP).
