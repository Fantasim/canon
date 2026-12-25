#!/usr/bin/env bash
# Release gate (`make realdata-binary`, ADR-0028 §10.5, D-REALBIN, IMPLEMENTATION-PLAN.md §7.6; real
# data stays out of the repository, DECISIONS 29).
#
# Copies the Sovereign tree into a scratch directory twice (Resource without its heavy asset trees,
# Source without its build output, each service's go.mod and go.sum, as `tools/realdata-compile.sh`
# does), applies RD_PATCH to both copies and BIN_PATCH then C_PATCH to the second, then:
#   2. builds both with the compiler of this tree: the second has no finding (by code, file and message,
#      never line) the first does not have;
#   3. every `@text` output, in every root the project writes them to (each package's canon.outputs lists
#      them with their SHA-256), is byte-identical to the plain copy's; the scratch roots rdbin_data and
#      rdbin_types are the only exclusion;
#   4. `canon decode` of every binary file (<bin root>/bin/**/<value>.cbin) equals its `emit json`
#      twin (<bin root>/json/**/<value>.json) byte for byte;
#   5. a size table, binary file against its JSON file; items' binary file is at most 0.10 of the
#      `@text` JSON text of the value (B1);
#   6. `TestBenchBinary -datagen.real` measures B1-B6 (a) on each value of BIN_VALUES through the
#      generated Go, C++ (g++, clang++ at -O2) and TypeScript readers, and prints each ratio;
#   6a. `TestRealBinaryVerdicts` (internal/testkit/golden, CANON_REALDATA_BIN): the drivers' dumps equal
#      binwire's on every file, and each reader's verdict on 100 mutants per file equals binwire.Verdict's.
#      The C drivers (gcc and clang -O2, gcc under the sanitizers) are among them (ADR-0031 §5.5); 6 measures
#      C's rows too (`-datagen.requirec`), and CANON_REQUIRE_CC=1 makes a missing C toolchain a failure.
#   7. `tools/realdata-compile.sh` with RD_PATCH, BIN_PATCH and C_PATCH as one diff and C_PATCH.baked as its
#      C_PATCH: PASS, the data emits c compiled at the consumer's flags among the C units.
# A report ends the run: per value, whether C's Open takes a scratch and ScratchSize's figure, the context's
# size and Open's stack figure as the header states it (CBR-07).
#
# BIN_PATCH is written against the day's Resource at release time and never committed: a unified
# diff (a/ b/ prefixes, paths from the Resource root, as RD_PATCH) that moves the values to `let`s
# their `@text` fns return, writes them with `emit bin` and `emit json`, and reads them with
# `mode: data` emits with `values:`. Convention the script relies on: the data root of the patch is a
# root named `rdbin_data` whose directory is Resource/Config/rdbin (and `rdbin_types`, Resource/Config/
# rdbin-types, holds the baselines' types copies); `emit bin` writes under <root>/bin/<package>/ and
# `emit json` under <root>/json/<package>/; the project directory is Resource/Config.
#
# C_PATCH is written the same way (never committed) and applied after BIN_PATCH: it adds `emit c { mode: data,
# values: [...] }` to the packages BIN_PATCH moves, with prefixes of their own, and the emits c their imports
# need. "$C_PATCH.baked", beside it, adds the baked emits c of the project on top of both, for step 7.
#
# Usage:  SOVEREIGN=../.. BIN_PATCH=<diff> C_PATCH=<diff> [RD_PATCH=<diff>] bash tools/realdata-binary.sh
#   SOVEREIGN   the Sovereign root (Resource/, Source/, services/), default ../.. of this repository.
#   BIN_PATCH   the diff above; required. It is Sovereign source, so it lives in the main checkout's
#               git-ignored testdata-real/realdata-binary/ (BIN_PATCH, BIN_PATCH.values, gen.py), never in git.
#   C_PATCH     the C diff above; required, with "$C_PATCH.baked" beside it (testdata-real/realdata-binary/).
#   RD_PATCH    optional, as for realdata-compile.
#   BIN_VALUES  the values step 6 measures, space-separated words
#               `<package>/<value>=<JSON file>@<package>/<record>` (internal/testkit/cmd/datagen
#               doc.go; the JSON file relative to Resource/Config); default the content of the file
#               "$BIN_PATCH.values". Every decoded .cbin needs a word, except the values of DATAGEN_SKIP.
#   RB_KEEP     when set, the scratch tree is kept and its path printed.
#   RB_SKIP_COMPILE  when set, step 7 is skipped and the run is a FAIL: for working on steps 2-6 only.
# Exit: 0 PASS, or skipped (no Sovereign tree); 1 FAIL; 2 a needed tool or input is missing or a
# patch does not apply.
set -euo pipefail
export LC_ALL=C

readonly BUILD_CAP=8G
readonly BENCH_CAP=8G # the whole project is analysed in process (ADR-0028 §10.5 step 6), beyond the 3G of the synthetic bench
readonly BIN_ROOT_DIR=Resource/Config/rdbin # the data scratch root of the patch, a directory of the project (the harnesses copy by project-relative paths)
readonly SERVICES=(monitoring admin website trello wiki balance)
readonly MAX_ITEMS_RATIO=0.10 # B1 of items (ADR-0028 §10.5 step 5)
readonly ITEMS_PACKAGE=items
readonly SHOW_LINES=40
readonly TEST_TIMEOUT=3h
# The values `-datagen.real` cannot measure (owed 157: an enum-keyed list has no B3 key, a coded table may need an
# integer key), as `<package>/<value>`, each reviewed. None today: every value of the real project is measured.
readonly DATAGEN_SKIP=()

self=$(readlink -f "$0")
repo=$(dirname "$(dirname "$self")")
# shellcheck source=tools/realdata-common.sh
source "$repo/tools/realdata-common.sh"

sovereign=${SOVEREIGN:-$repo/../..}
if ! sovereign=$(cd "$sovereign" 2> /dev/null && pwd); then
  echo "realdata-binary: SKIPPED, no Sovereign tree at ${SOVEREIGN:-$repo/../..} (set SOVEREIGN=<root>)"
  exit 0
fi
missing=()
for need in Resource/Config/project.canon Source; do
  if [ ! -e "$sovereign/$need" ]; then missing+=("$need"); fi
done
for svc in "${SERVICES[@]}"; do
  if [ ! -f "$sovereign/services/$svc/go.mod" ]; then missing+=("services/$svc/go.mod"); fi
done
if [ "${#missing[@]}" -gt 0 ]; then
  echo "realdata-binary: SKIPPED, $sovereign lacks: ${missing[*]}"
  exit 0
fi

for tool in go g++ clang++ gcc clang nm size readelf node systemd-run rsync patch /usr/bin/time cmp diff; do
  if ! command -v "$tool" > /dev/null; then
    echo "realdata-binary: $tool not found on PATH" >&2
    exit 2
  fi
done
for c in typescript5 typescript-latest; do # step 7 needs both, half an hour from now
  if [ ! -f "$repo/tools/tsc/node_modules/$c/bin/tsc" ]; then
    echo "realdata-binary: $c not installed (npm ci --prefix tools/tsc)" >&2
    exit 2
  fi
done
if [ -z "${BIN_PATCH:-}" ] || [ ! -f "$BIN_PATCH" ]; then
  echo "realdata-binary: BIN_PATCH=<diff> is required (ADR-0028 §10.5 step 1)" >&2
  exit 2
fi
bin_patch=$(readlink -f "$BIN_PATCH")
c_patch=""
if [ -n "${C_PATCH:-}" ] && [ -s "$C_PATCH" ]; then c_patch=$(readlink -f "$C_PATCH"); fi
if [ -z "$c_patch" ] || [ ! -s "$c_patch.baked" ]; then # an empty diff applies, and each part hides the other's absence
  echo "realdata-binary: C_PATCH=<diff>, with <diff>.baked beside it, neither empty, is required (ADR-0031 §5.5)" >&2
  exit 2
fi
rd_patch=""
if [ -n "${RD_PATCH:-}" ]; then
  if [ ! -f "$RD_PATCH" ]; then
    echo "realdata-binary: RD_PATCH $RD_PATCH is not a file" >&2
    exit 2
  fi
  rd_patch=$(readlink -f "$RD_PATCH")
fi
values=${BIN_VALUES:-}
if [ -z "$values" ] && [ -f "$bin_patch.values" ]; then values=$(tr '\n' ' ' < "$bin_patch.values"); fi
if [ -z "$values" ]; then
  echo "realdata-binary: BIN_VALUES (or the file $bin_patch.values) names no value" >&2
  exit 2
fi

work=$(mktemp -d "${TMPDIR:-/var/tmp}/canon-realbin.XXXXXX")
logs=${RB_LOGS:-${TMPDIR:-/var/tmp}/canon-realbin-logs}
# keep_logs copies the test logs out of the scratch tree, so a disagreement stays readable after the tree is removed.
keep_logs() {
  mkdir -p "$logs"
  for f in plain.log bin.log verdicts.log bench.log compile.log; do
    rm -f "${logs:?}/$f"
    if [ -f "$work/$f" ]; then cp -f "$work/$f" "$logs/$f"; fi
  done
  echo "realdata-binary: logs in $logs"
}
if [ -n "${RB_KEEP:-}" ]; then
  echo "realdata-binary: scratch tree kept in $work"
  trap keep_logs EXIT
else
  trap 'keep_logs; rm -rf "$work"' EXIT
fi
start=$(date +%s)

phase() {
  echo "realdata-binary: $1 (+$(($(date +%s) - start)) s)"
}

failures=()
fail() {
  failures+=("$1")
  echo "realdata-binary: FAIL $1"
}

# apply <diff> <resource-dir>: a diff that does not apply ends the run with exit 2.
apply() {
  rd_apply_patch "$1" "$2" "realdata-binary: $(basename "$1") does not apply to $2"
}

# build <project dir> <log>: `canon build` under the memory cap; prints wall, CPU and peak memory.
build() {
  local rc=0
  (cd "$1/Resource/Config" && systemd-run --user --scope -q -p MemoryMax="$BUILD_CAP" -p MemorySwapMax=0 \
    /usr/bin/time -f 'BUILD %e s wall, %U s user, %S s sys, %M KB peak' \
    "$work/canon" build --max-warnings 100000 > "$2" 2>&1) || rc=$?
  grep -a '^BUILD ' "$2" | tail -n 1 || true
  return "$rc"
}

# findings <log>: the findings of a build log, one `<code> <file> <message>` line each, sorted: the line and column of a
# finding are left out, so a shift inside a patched file is no new finding.
findings() {
  awk '
    /^(error|warning)\[[EW][0-9]+\]/ {
      code = $0; sub(/^[a-z]+\[/, "", code); sub(/\].*/, "", code)
      loc = $2; sub(/:[0-9]+(:[0-9]+)?$/, "", loc)
      getline msg; sub(/^ +/, "", msg)
      print code " " loc " " msg
    }' "$1" | sort
}

echo "realdata-binary: Sovereign $sovereign, scratch tree in $work"
(cd "$repo" && GOTOOLCHAIN=local go build -o "$work/canon" ./cmd/canon) || {
  echo "realdata-binary: FAIL (building canon)"
  exit 1
}

phase "copying the project"
rd_copy_project "$sovereign" "$work/plain"
if [ -n "$rd_patch" ]; then apply "$rd_patch" "$work/plain/Resource"; fi
cp -a "$work/plain" "$work/bin"
apply "$bin_patch" "$work/bin/Resource"
apply "$c_patch" "$work/bin/Resource"
# The patch's scratch roots (rdbin_data, rdbin_types) are the directories rdbin and rdbin-types of Resource/Config; a root that is not a directory
# is skipped by the build (optional_roots), as it is in `realdata-compile`'s own copy.
mkdir -p "$work/bin/$BIN_ROOT_DIR" "$work/bin/$BIN_ROOT_DIR-types"

phase "build, plain copy"
build "$work/plain" "$work/plain.log" || {
  tail -n "$SHOW_LINES" "$work/plain.log"
  echo "realdata-binary: FAIL (the plain copy does not build)"
  exit 1
}
phase "build, patched copy"
if ! build "$work/bin" "$work/bin.log"; then
  tail -n "$SHOW_LINES" "$work/bin.log"
  fail "step 2: the patched copy does not build"
fi

phase "step 2: findings"
findings "$work/plain.log" > "$work/plain.findings"
findings "$work/bin.log" > "$work/bin.findings"
grep -a 'errors,' "$work/plain.log" | tail -n 1 | sed 's/^/  plain: /' || true
grep -a 'errors,' "$work/bin.log" | tail -n 1 | sed 's/^/  bin:   /' || true
new=$(comm -13 "$work/plain.findings" "$work/bin.findings")
if [ -n "$new" ]; then
  printf '%s\n' "$new" | head -n "$SHOW_LINES"
  fail "step 2: findings the plain copy does not have"
else
  echo "  no finding beyond the plain copy's"
fi

phase "step 3: @text outputs"
# canon.outputs of each package lists its @text outputs, `<sha256>  <display path>`: `@<root>/<path>`, or project-relative
# when out names no root (CODEGEN §2.9); every line is kept but the scratch rdbin roots'.
text_outputs() {
  (cd "$1/Resource/Config" && find . -name canon.outputs -not -path './rdbin/*' -not -path './rdbin-types/*' -print0 |
    xargs -0 -r cat | { grep -a '^[0-9a-f]\{64\}  ' || true; } | { grep -av '  @rdbin_data/\|  @rdbin_types/' || true; } | sort)
}
text_outputs "$work/plain" > "$work/plain.outputs"
text_outputs "$work/bin" > "$work/bin.outputs"
ntext=$(wc -l < "$work/plain.outputs")
changed=$(comm -23 "$work/plain.outputs" "$work/bin.outputs" || true)
added=$(comm -13 "$work/plain.outputs" "$work/bin.outputs" || true)
if [ -n "$added" ]; then printf '%s\n' "$added" | sed 's/^[0-9a-f]*  /  new output: /'; fi
diff -rq "$work/plain/Resource/Studio/views" "$work/bin/Resource/Studio/views" 2> /dev/null | sed "s|$work/||g;s|^|  view model differs (new values): |" || true
if [ "$ntext" -eq 0 ]; then
  fail "step 3: no @text output listed in canon.outputs"
elif [ -n "$changed" ]; then
  printf '%s\n' "$changed" | head -n "$SHOW_LINES"
  fail "step 3: an @text output differs from, or is missing against, the plain dry run"
else
  echo "  $ntext @text outputs, every one byte-identical to the plain dry run's"
fi

phase "step 4: canon decode against emit json"
binroot="$work/bin/$BIN_ROOT_DIR"
ndecoded=0
size_rows="$work/sizes.tsv"
: > "$size_rows"
while IFS= read -r cbin; do
  rel=${cbin#"$binroot"/}
  json="$binroot/json/${rel#bin/}"
  json=${json%.cbin}.json
  ndecoded=$((ndecoded + 1))
  if [ ! -f "$json" ]; then
    fail "step 4: $rel has no emit json twin $json"
    continue
  fi
  pkg=$(dirname "${rel#bin/}" | tr / .)
  if (cd "$work/bin/Resource/Config" && "$work/canon" decode "$cbin" "$pkg" 2> "$work/decode.err") | cmp -s - "$json"; then
    printf '%s\t%s\t%s\n' "$rel" "$(stat -c %s "$cbin")" "$(stat -c %s "$json")" >> "$size_rows"
  else
    head -n 3 "$work/decode.err" || true
    fail "step 4: canon decode of $rel differs from $json"
  fi
done < <(find "$binroot/bin" -name '*.cbin' 2> /dev/null | sort)
if [ "$ndecoded" -eq 0 ]; then fail "step 4: BIN_PATCH wrote no .cbin under $BIN_ROOT_DIR/bin"; fi
echo "  $ndecoded binary files decoded"
# Every decoded file is measured by step 6 or is on the reviewed skip list.
while IFS=$'\t' read -r rel _; do
  v=$(dirname "${rel#bin/}" | tr / .)/$(basename "$rel" .cbin)
  if [[ " ${values} " == *" $v="* ]] || [[ " ${DATAGEN_SKIP[*]:-} " == *" $v "* ]]; then continue; fi
  fail "step 4: $v has no BIN_VALUES word and is not on DATAGEN_SKIP"
done < "$size_rows"

phase "step 5: sizes"
printf '%-60s %12s %12s %8s\n' "binary file" "bytes" "emit json" "ratio"
awk -F '\t' '{ printf "%-60s %12d %12d %8.4f\n", $1, $2, $3, $2 / $3 }' "$size_rows"
# B1 of items against the value's own @text JSON text (the words of BIN_VALUES whose package is items).
nitems=0
for word in $values; do
  v=${word%%=*}
  if [ "${v%%/*}" != "$ITEMS_PACKAGE" ]; then continue; fi
  text=${word#*=}
  text=${text%%@*}
  nitems=$((nitems + 1))
  cbin=$(find "$binroot/bin" -name "${v#*/}.cbin" -path "*/${v%%/*}/*" | sort | sed -n 1p)
  if [ -z "$cbin" ] || [ ! -f "$work/bin/Resource/Config/$text" ]; then
    fail "step 5: no binary file or no JSON text for $v"
    continue
  fi
  ratio=$(awk -v a="$(stat -c %s "$cbin")" -v b="$(stat -c %s "$work/bin/Resource/Config/$text")" 'BEGIN { printf "%.4f", a / b }')
  if awk -v r="$ratio" -v m="$MAX_ITEMS_RATIO" 'BEGIN { exit !(r <= m) }'; then
    echo "  $v: binary file $ratio of its @text JSON (B1 at most $MAX_ITEMS_RATIO)"
  else
    fail "step 5: $v is $ratio of its @text JSON (B1 at most $MAX_ITEMS_RATIO)"
  fi
done
if [ "$nitems" -eq 0 ]; then fail "step 5: BIN_VALUES has no $ITEMS_PACKAGE word, so B1 of items is unchecked"; fi

phase "step 6a: the readers against binwire, every row and 100 mutants per file"
# TestRealBinaryVerdicts (internal/testkit/golden): the Go, C++ (g++, clang++ at -O2), C (gcc and clang at -O2, gcc
# under the sanitizers) and TypeScript drivers read each
# binary file of the moved packages and 100 seeded mutants of it; each verdict, dump included, equals binwire.Verdict's.
verdict_rc=0
(cd "$repo" && systemd-run --user --scope -q -p MemoryMax="$BENCH_CAP" -p MemorySwapMax=0 \
  env GOTOOLCHAIN=local CANON_REQUIRE_CXX=1 CANON_REQUIRE_CC=1 CANON_REQUIRE_TS=1 CANON_REALDATA_BIN="$work/bin/Resource/Config" \
  go test -count=1 -timeout "$TEST_TIMEOUT" -v -run '^TestRealBinaryVerdicts$' ./internal/testkit/golden) > "$work/verdicts.log" 2>&1 || verdict_rc=$?
grep -aE '^( |--- |ok |FAIL|PASS)' "$work/verdicts.log" | sed "s|$work/||g" || true
if ! grep -aq -- '--- PASS: TestRealBinaryVerdicts ' "$work/verdicts.log"; then fail "step 6a: TestRealBinaryVerdicts did not pass (skipped, failed or absent)"; fi
if [ "$verdict_rc" -ne 0 ]; then fail "step 6a: TestRealBinaryVerdicts exited $verdict_rc"; fi

phase "step 6: readers, B1-B6 (a) through -datagen.real"
# -datagen.b1 1: B1 gates items alone (step 5, ADR-0028 §10.5); the other values print their ratio without a miss.
bench_rc=0
(cd "$repo" && systemd-run --user --scope -q -p MemoryMax="$BENCH_CAP" -p MemorySwapMax=0 \
  env GOTOOLCHAIN=local CANON_REQUIRE_CXX=1 CANON_REQUIRE_CC=1 CANON_REQUIRE_TS=1 \
  go test -count=1 -timeout "$TEST_TIMEOUT" -run '^TestBenchBinary$' -v ./internal/testkit/cmd/datagen \
  -datagen.real "$work/bin/Resource/Config" -datagen.values "$values" -datagen.b1 1 -datagen.requirec) > "$work/bench.log" 2>&1 || bench_rc=$?
grep -aE '^( |--- |ok |FAIL|PASS)' "$work/bench.log" | sed "s|$work/||g" || true
if ! grep -aq -- '--- PASS: TestBenchBinary ' "$work/bench.log"; then fail "step 6: TestBenchBinary did not pass (a miss, a skip or absent)"; fi
if [ "$bench_rc" -ne 0 ]; then fail "step 6: TestBenchBinary -datagen.real exited $bench_rc"; fi

if [ -n "${RB_SKIP_COMPILE:-}" ]; then
  echo "realdata-binary: step 7 SKIPPED (RB_SKIP_COMPILE set: a run for step 6 only is no release gate)"
  failures+=("step 7 skipped")
else
  phase "step 7: realdata-compile with the patches"
  both="$work/both.diff"
  cat ${rd_patch:+"$rd_patch"} "$bin_patch" "$c_patch" > "$both"
  compile_rc=0
  SOVEREIGN="$sovereign" RD_PATCH="$both" C_PATCH="$c_patch.baked" bash "$repo/tools/realdata-compile.sh" > "$work/compile.log" 2>&1 || compile_rc=$?
  tail -n 3 "$work/compile.log"
  if [ "$compile_rc" -ne 0 ]; then fail "step 7: realdata-compile exited $compile_rc"; fi
  # A data emit's directory alone holds canon_c_bin.c; the types and baked emits of the imports lie under rdbin/c too.
  ndata=$({ find "$work/bin/$BIN_ROOT_DIR/c" -name canon_c_bin.c 2> /dev/null || true; } | wc -l)
  for c in gcc clang; do
    nok=$(grep -acE "^c/$c +Resource/Config/rdbin/c/.*/canon_c_bin\.c .* ok$" "$work/compile.log" || true)
    if [ "$ndata" -eq 0 ] || [ "$nok" -ne "$ndata" ]; then fail "step 7: $c compiled $nok data emits c of $ndata"; fi
  done
fi

phase "report: C's scratch, context and stack per value"
grep -a ': the reader grows the heap ' "$work/bench.log" | sed 's/^ *[A-Za-z_]*\.go:[0-9]*: /  /' || fail "report: step 6 logged no C figure"

elapsed=$(($(date +%s) - start))
if [ "${#failures[@]}" -gt 0 ]; then
  echo "realdata-binary: FAIL (${#failures[@]} checks, ${elapsed}s)"
  exit 1
fi
echo "realdata-binary: PASS ($ndecoded binary files, ${elapsed}s)"
