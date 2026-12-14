import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""| DIAG-CONLY | `internal/diag/catalog`; grants: `internal/binwire/refusals_test.go:407`, `planted_test.go:15`, `internal/gen/cpp/runtime/bin_texts_test.go:69-75`, `internal/testkit/bindiff/hostile_test.go:17` (one line each) | sonnet, opus review: a parser and four exclusion lines | S1 (W1); LG-S2CONLY | S | the catalogue parses §1.6's C-only sentence as `reBinTSOnly` parses the TypeScript one; `wantedSet` gives the Go and C++ helpers no C-only variant and the C helper `scratch`; the four lists exclude `scratch`; with S2's row `make check` is green (review ruling F4) |""",
"""| DIAG-CONLY | `internal/diag/catalog` (with its own tests, `binruntime_test.go:47`'s `expectedSet` included); grants, one line each (§6.1's list): `internal/binwire/refusals_test.go:407`, `internal/binwire/planted_test.go:15`, `internal/gen/cpp/runtime/bin_texts_test.go:69-75`, `internal/gen/go/binrt_run_test.go:115-127`, `internal/testkit/bindiff/hostile_test.go:17`, `internal/testkit/bindiff/compare_test.go:117-122` | sonnet, opus review: a parser and six exclusion lines | S1 (W1); LG-S2CONLY | S | the catalogue parses §1.6's C-only sentence as `reBinTSOnly` parses the TypeScript one; `wantedSet` gives the Go and C++ helpers no C-only variant, the TypeScript helper's `wantedSet(ts=true)` none either, and the C helper `scratch`; the six lists exclude `scratch`; with S2's row `make check` is green, every consumer of §6.1's list run (review rulings F4, L2) |""")
r("""  `make check` red (`internal/diag/catalog/binruntime.go:193-230`'s `wantedSet` would want `scratch` in the Go and C++
  runtimes; `internal/gen/cpp/runtime/bin_texts_test.go:69-75`, `internal/binwire/refusals_test.go:407`,
  `planted_test.go:15` and `internal/testkit/bindiff/hostile_test.go:17` would find a variant no runtime, hostile file or
  planted check gives), so it lands in one group with DIAG-CONLY (LG-S2CONLY, review ruling F4).""",
"""  `make check` red (`internal/diag/catalog/binruntime.go:193-230`'s `wantedSet` would want `scratch` in the Go, C++ and
  TypeScript runtimes; the six test lines of §6.1's list would find a variant no runtime, hostile file or planted check
  gives), so it lands in one group with DIAG-CONLY (LG-S2CONLY, review rulings F4, L2).""")
r("""  its tests gain one line each in two exclusion lists (`refusals_test.go:407`'s `skip`, `planted_test.go:15`'s
  `plantExcluded`), granted to DIAG-CONLY (§9.2), because S2's C-only `scratch` variant would otherwise turn them red.""",
"""  its tests gain one line each in two exclusion lists (`refusals_test.go:407`'s `skip`, `planted_test.go:15`'s
  `plantExcluded`), granted to DIAG-CONLY with four more test lines elsewhere (§6.1, §9.2), because S2's C-only
  `scratch` variant would otherwise turn them red.""")
r("""## 7. Other spec documents""",
"""### 6.1 Every consumer of `E8154`'s variant list (review ruling L2)

A new site-less variant reaches every place that enumerates `E8154`'s variants. Found by `grep -rn --include=*.go` for
`E8154.Def()`, `BinTSOnly`, `tsOnly` and the TypeScript-only variant names over `internal`, `api`, `cmd` and `tools` at
`17c66806` (testdata excluded), each read:

| Place | What it does with the list | With `scratch` added |
|---|---|---|
| `internal/diag/catalog/binruntime.go:193-230` (`wantedSet`, `checkSet`), `:33` (`parseBinTSOnly`), `constants.go:160` | the variants a runtime helper must hold | **changes**: DIAG-CONLY's own code (C-only list, Go, C++ and TypeScript helpers exclude it) |
| `internal/diag/catalog/binruntime_test.go:47` (`expectedSet`), `:13` | the same, written out for the tests | **changes**: DIAG-CONLY's own test |
| `internal/binwire/refusals_test.go:407-408` | every variant but a skip list must have a hostile file | **fails** without the grant: `scratch` added to `skip` |
| `internal/binwire/planted_test.go:15, 47` | every variant but `plantExcluded` must be exposed by a planted check | **fails** without the grant: added to `plantExcluded` |
| `internal/gen/cpp/runtime/bin_texts_test.go:69-75` | the C++ `text::k<Variant>` block's expected set | **fails** without the grant: excluded |
| `internal/gen/cpp/runtime/bin_texts_test.go:125` | renders every variant's raw template through C++'s `Fail` | passes: `scratch`'s template renders like any other |
| `internal/gen/go/binrt_run_test.go:115-127` (`runtimeVariants`) | the Go runtime's expected set (`TestBinRuntimeVerdicts`: "no case reaches …") | **fails** without the grant: excluded |
| `internal/gen/go/binrt_run_test.go:88`, `binrt_fuzz_test.go:56`, `binread_gen_test.go:212` | site-holding variants only | unchanged: `scratch` has no site |
| `internal/gen/go/binrt_test.go:200` (`TestBinTemplateArgOrder`) | every template's placeholders follow its `Args` | passes: `{file}`, `{offset}`, `{got}`, `{need}` in `Args` order (§7.5) |
| `internal/testkit/bindiff/hostile_test.go:17` (`exempt`) with `coverage.go:23` (`Missing`) | every variant but `exempt` must be a first failure of the corpus | **fails** without the grant: added to `exempt` |
| `internal/testkit/bindiff/compare_test.go:117-122` (`TestUnexposed`) | every variant but three must be exposable | **fails** without the grant: excluded |
| `internal/testkit/bindiff/compare_test.go:71` (`TestCoverageMissing`) | generic over the list | passes |
| `internal/gen/ts/bin_spec_test.go:104` | the set of all templates, a superset check | passes |
| `internal/diag/variant_test.go:56`, `render_test.go:45`, `builder_test.go:66`, `roundtrip_test.go:67`, `catalog/generate.go:127`, `api/rules_more_test.go:31`, `internal/testkit/progen/signature_test.go:34` | generic over every code's variants (diaggen writes `TextScratch` and `AtVariant` cases) | pass |
| `internal/gen/go/bintexts.go:95`, `internal/gen/cpp/bintext.go:30`, `internal/gen/ts/bin_texts.go:34`, `internal/diag/variant.go:67`, `internal/gen/go/bindiff_test.go:240`, `internal/ir/gorun_bin_test.go:231`, `internal/gen/cpp/runtime/bin_head_test.go:183` | look one variant up by name | unchanged: no generated Go, C++ or TypeScript output moves |
| `internal/testkit/bindiff/hostile.go:149`, `tables.go:58-59`, `constants.go:261`; `internal/binwire/constants.go:145-147`; `verdict_test.go`, `verdict_ts_test.go`, `internal/gen/ts/bin_drivers_test.go` | the TypeScript-only names or single variants | unchanged |

So the count is six test lines outside `diag/catalog` (DIAG-CONLY's grants) and `diag/catalog`'s own code and tests. A
`gen/c` or `gen/c/runtime` test of the C helper's set (CRT-BIN's `TestCBinTexts`) is written after this list and reads
the C-only list from the catalogue.

## 7. Other spec documents""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
