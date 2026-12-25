#!/usr/bin/env bash
# Release gate (`make realdata-compile`, DECISIONS 394, IMPLEMENTATION-PLAN.md §7.5; real data
# stays out of the repository, DECISIONS 29).
#
# Builds the real Sovereign Canon project with the compiler built from this tree, then compiles
# every generated unit separately at the consumer's flags, each under a memory cap:
#   - C++        every *.gen.cpp: clang++ -O3 -g -std=c++20 -Wall -Wextra -Werror -c
#   - Go         every generated package of the five services: go build, one compile per package
#   - TypeScript every generated *.ts, once per compiler of tools/tsc, with the repository's flags
#   - C          given C_PATCH (ADR-0030 §7.8, DECISIONS 732), every *.gen.c and every data emit's
#                canon_c_bin.c (ADR-0031 §5.5) with gcc and clang:
#                -O3 -g -std=c99 -Werror and CODEGEN.md §9's warnings, then the CT-09 section check
# A unit that does not compile, goes over MAX_RSS_KB of peak RSS or MAX_SECS seconds fails the
# gate. Prints a table sorted by unit (kind, unit, peak RSS, time) and a PASS/FAIL line, and
# before it `trigger foreign-reader <target> <lines> <fn>` rows (ADR-0028 §11.8), logged only.
#
# The project is copied (Resource without its heavy asset trees, Source without its build output,
# each service's go.mod and go.sum) into a scratch tree of the run, with the layout the project's
# relative roots expect, so `canon build` never writes into the real trees. Nothing from the copy
# is kept: the scratch tree is removed on exit. Read-only on $SOVEREIGN.
#
# Usage:  SOVEREIGN=../.. bash tools/realdata-compile.sh
#   SOVEREIGN  the Sovereign root (Resource/, Source/, services/), default ../.. of this repository.
#   RD_JOBS    parallel compiles, default min(nproc/2, 4).
#   RD_PATCH   optional path of a unified diff (a/ b/ prefixes, paths from the Resource root),
#              applied to the scratch copy of Resource after the copy and before `canon build`.
#   SH_PATCH   optional, the same kind of diff, applied after RD_PATCH by the same apply_patch
#              (ADR-0029 §5.5): it adds `emit bash` and `emit env` to the project. Given it, the
#              gate also runs the shell units: `env` (envread on each env file), `bash` (dash -n on
#              each bash file without arrays) and `shellrt` (internal/testkit/golden's
#              TestShellRoundTripProject over the built project: every bash file sourced by bash,
#              every env file read by the Go reader and util.parseEnv, each name compared with the
#              emit json twin through the reference of ADR-0029 §5.4). bash, dash and node must exist.
#   C_PATCH    optional, the same kind of diff, applied after SH_PATCH: it adds `emit c` to the project.
#              Given it, the gate compiles every *.gen.c and every data emit's canon_c_bin.c (units
#              `c/gcc` and `c/clang`, a `ct09` row for an object with .data, .bss or constructor sections), prints
#              each package's pool with its compile time and peak RSS per compiler and each value's bytes in the object, and
#              stops there when a C unit is over MAX_RSS_KB or MAX_SECS. Then the `cvalues` unit
#              (internal/testkit/golden's TestCValuesProject over the built project, CODEGEN.md §8a.11
#              CT-02): every baked package's C driver linked with the clang objects (the data emits' stand apart), its dump compared
#              with binwire.DumpValue line for line. gcc, clang, nm, readelf must exist.
# Exit: 0 PASS, or skipped (no Sovereign tree); 1 FAIL; 2 a needed tool is missing or RD_PATCH,
# SH_PATCH or C_PATCH does not apply.
set -euo pipefail
export LC_ALL=C

# The gate (DECISIONS 394): a unit above either limit fails.
readonly MAX_RSS_KB=1572864 # 1.5 GB
readonly MAX_SECS=60
# The shellrt and cvalues units (one test run each over the whole built project: it loads and checks
# the project as `canon build` does, then sources every bash file twice and reads every env file, or
# runs every C driver) are bounded apart:
# meta/decisions/log-2026-12-19.md (REALDATA-SH review) rules 3 GB, 600 s and a 900 s kill, provisional
# until the release's first real run measures it (ADR-0029 §9); the PASS line prints them.
readonly SHELLRT_MAX_RSS_KB=3145728 # 3 GB, under MEM_CAP
readonly SHELLRT_MAX_SECS=600
readonly SHELLRT_KILL_SECS=900
readonly CVALUES_GOMEMLIMIT=2200MiB # keeps the checked project's heap under SHELLRT_MAX_RSS_KB
# Runaway guard (the unit is a FAIL anyway) and the per-unit memory cap (cgroup, swap off).
readonly KILL_SECS=300
readonly MEM_CAP=4G
readonly MAX_JOBS=4
readonly SERVICES=(monitoring admin website trello wiki balance)
readonly TS_COMPILERS=(typescript5 typescript-latest)
readonly TS_FLAGS=(--noEmit --strict --noUnusedLocals --target ES2020 --module ES2020 --moduleResolution Bundler --types node)
readonly FAIL_LINES=30 # lines of a failing unit's output shown
readonly C_COMPILERS=(gcc clang)
# The consumer flags of DECISIONS 732 with the warning promise of CODEGEN.md §9.
readonly C_FLAGS=(-O3 -g -std=c99 -Wall -Wextra -Wpedantic -Wconversion -Wsign-conversion -Wshadow
  -Wstrict-prototypes -Wmissing-prototypes -Wcast-qual -Wundef -Wdouble-promotion -Wvla -Werror)

self=$(readlink -f "$0")
repo=$(dirname "$(dirname "$self")")
ts_modules="$repo/tools/tsc/node_modules"
# shellcheck source=tools/realdata-common.sh
source "$repo/tools/realdata-common.sh"

# measure <kind> <unit> <command...>: runs the command under the memory cap and the runaway
# timeout, appends "kind unit peak-RSS-KB seconds exit log" to $RD_RESULTS, returns its exit code.
kill_secs=$KILL_SECS # the runaway guard of measure; shell_units sets shellrt's own, never the environment

measure() {
  local kind=$1 unit=$2
  shift 2
  local log rss secs rc
  log=$(mktemp "$RD_LOGS/unit.XXXXXX")
  systemd-run --user --scope -q -p MemoryMax="$MEM_CAP" -p MemorySwapMax=0 \
    timeout "$kill_secs" /usr/bin/time -f 'RDTIME %M %e %x' "$@" > "$log" 2>&1 || true
  read -r _ rss secs rc < <(grep -a '^RDTIME' "$log" | tail -1 || true) || true
  if [ -z "${rc:-}" ] || grep -aq '^Command terminated by signal' "$log"; then
    rss=${rss:-0} secs=${secs:-0} rc=137 # killed: the cap or a signal
  fi
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$kind" "$unit" "$rss" "$secs" "$rc" "$log" >> "$RD_RESULTS"
  return "$rc"
}

# apply_patch <diff> <resource-dir> [name]: applies the unified diff to the scratch Resource copy
# (ADR-0023 §12 RD-PATCH, ADR-0029 §5.5 SH_PATCH; name is the input's name, default RD_PATCH); a
# diff that does not apply ends the run with exit 2.
apply_patch() {
  rd_apply_patch "$1" "$2" "realdata-compile: ${3:-RD_PATCH} does not apply"
}

# project_test <kind> <unit> <test> <env assignment or test flag>...: one test of internal/testkit/golden
# over the built project, measured under shellrt's bounds. A renamed or skipped test must not read as
# ok: the log, left in $project_log, must hold the test's own PASS line.
project_test() {
  local kind=$1 unit=$2 name=$3 envs=()
  shift 3
  while [[ "${1:-}" == *=* && "$1" != -* ]]; do
    envs+=("$1")
    shift
  done
  if [ ! -x "$work/golden.test" ]; then
    (cd "$repo" && GOTOOLCHAIN=local go test -c -o "$work/golden.test" ./internal/testkit/golden) || die "building the golden tests"
  fi
  kill_secs=$SHELLRT_KILL_SECS
  measure "$kind" "$unit" env "${envs[@]}" "$work/golden.test" -test.run "^$name\$" -test.v "$@" || true
  kill_secs=$KILL_SECS
  project_log=$(tail -n 1 "$RD_RESULTS" | cut -f 6)
  if ! grep -aq "^--- PASS: $name " "$project_log"; then
    printf '%s\t%s did not pass\t0\t0\t1\t%s\n' "$kind" "$name" "$project_log" >> "$RD_RESULTS"
  fi
}

# shell_units: the per-file cheap units, then the round trip of every file against its emit json
# twin. Not part of the worker modes: it runs in the main flow, after the build.
shell_units() {
  local f nshell=0 bash_bin
  bash_bin=$(command -v bash)
  (cd "$repo" && GOTOOLCHAIN=local go build -o "$work/envread" ./internal/testkit/cmd/envread) || die "building envread"
  while IFS= read -r -d '' f; do
    if ! head -n 1 "$f" | grep -aqE '^# GENERATED by canon\b.* DO NOT EDIT\.$'; then continue; fi
    nshell=$((nshell + 1))
    case "$f" in
      *.env | */.env*) measure env "${f#"$proj"/}" bash -c '"$1" "$2" > /dev/null' _ "$work/envread" "$f" || true ;;
      *)
        # §5.5: sourced as shell.Source does, twice inside a function, under set -eu and env -i.
        measure bash "${f#"$proj"/}" env -i "$bash_bin" -c 'set -eu; f() { . "$1"; . "$1"; }; f "$1"' _ "$f" || true
        if ! grep -aq '^declare -g' "$f"; then measure bash "dash -n ${f#"$proj"/}" dash -n "$f" || true; fi
        ;;
    esac
  done < <(find "$proj" -type f \( -name '*.sh' -o -name '*.env' -o -name '.env*' \) -print0 | sort -z)
  if [ "$nshell" -eq 0 ]; then die "SH_PATCH wrote no bash or env file"; fi
  project_test shellrt "$nshell shell files" TestShellRoundTripProject CANON_REQUIRE_SHELL=1 -shellrt.project "$proj/Resource/Config"
}

# c_sections <object>: the sections of CT-09 the object holds bytes in, one name a line.
c_sections() {
  readelf -SW "$1" | sed -n 's/^ *\[ *[0-9]*\] *//p' |
    awk '($1 ~ /^\.(data|tdata|bss|tbss|init_array|fini_array)(\.|$)/) && $5 !~ /^0+$/ { print $1 }'
}

# c_obj <object dir> <compiler> <unit>: the unit's object. A data emit's directory holds its own runtime
# (canon_c_bin.c), so its objects stand apart: TestCValuesProject links every object of <object dir>/clang
# into each baked driver, and two copies of the runtime do not link.
c_obj() {
  local kind=$2
  if [ -f "$(dirname "$3")/canon_c_bin.c" ]; then kind=data-$2; fi
  mkdir -p "$1/$kind"
  printf '%s\n' "$1/$kind/${3//\//_}.o"
}

# c_sizes <object dir> <unit>...: the size table of the clang objects (DECISIONS 732): each
# package pool with its compile time and peak RSS per compiler, then each value's bytes.
c_sizes() {
  local objs=$1 unit obj
  shift
  printf '%-6s %-60s %12s %12s %10s %8s %10s %8s\n' size unit pool rodata "gcc RSS" "gcc s" "clang RSS" "clang s"
  for unit; do
    obj=$(c_obj "$objs" clang "$unit")
    [ -f "$obj" ] || continue
    printf '%-6s %-60s %10s B %10s B %s\n' pool "$unit" \
      "$(nm -S --radix=d "$obj" | awk '$3 ~ /^[Rr]$/ && $4 ~ /_pool$/ { s += $2 } END { print s + 0 }')" \
      "$(size -A "$obj" | awk '$1 ~ /^\.rodata/ { s += $2 } END { print s + 0 }')" \
      "$(awk -F '\t' -v u="$unit" '$2 == u && $1 ~ /^c\// { r[$1] = $3; t[$1] = $4 }
         END { printf "%7.0f MB %6.2f s %7.0f MB %6.2f s", r["c/gcc"] / 1024, t["c/gcc"], r["c/clang"] / 1024, t["c/clang"] }' "$RD_RESULTS")"
  done
  printf '%-6s %-60s %-48s %12s\n' size unit value bytes
  for unit; do
    obj=$(c_obj "$objs" clang "$unit")
    [ -f "$obj" ] || continue
    # A value's arrays are <prefix>_d_<Name>_<n>_L<stamp> (ADR-0030 CN-03); <Name> alone is its stamp object.
    nm -S --radix=d "$obj" | awk -v u="$unit" '$3 ~ /^[Rr]$/ && match($4, /_d_.*_L[0-9a-f]+$/) {
        n = substr($4, RSTART + 3, RLENGTH - 3); sub(/_L[0-9a-f]+$/, "", n); sub(/_[0-9]+$/, "", n); s[n] += $2 }
      END { for (n in s) printf "%-6s %-60s %-48s %10d B\n", "value", u, n, s[n] }' | sort
  done
}

# c_units: every generated C unit with both compilers, the size table, then the stop of ADR-0030
# §7.8: a unit over DECISIONS 394's limits is a spec gap, not a row among the others.
c_units() {
  local c cunits=() over
  export RD_OBJ="$work/cobj"
  mapfile -d '' cunits < <(find . \( -name '*.gen.c' -o -name canon_c_bin.c \) -print0 | sort -z)
  if [ "${#cunits[@]}" -eq 0 ]; then die "C_PATCH wrote no .gen.c"; fi
  cunits=("${cunits[@]#./}")
  for c in "${C_COMPILERS[@]}"; do
    mkdir -p "$RD_OBJ/$c"
    printf '%s\0' "${cunits[@]}" | xargs -0 -r -P "$jobs" -I '{}' "$self" _c "$c" '{}'
  done
  c_sizes "$RD_OBJ" "${cunits[@]}"
  over=$(awk -F '\t' -v maxrss="$MAX_RSS_KB" -v maxsecs="$MAX_SECS" \
    '$1 ~ /^c\// && ($3 > maxrss || $4 > maxsecs || $5 == 137) { printf "%s %s %d KB %s s; ", $1, $2, $3, $4 }' "$RD_RESULTS")
  if [ -n "$over" ]; then die "a C unit is past DECISIONS 394's limits, a spec gap (ADR-0030 §7.8): ${over%; }"; fi
}

# c_values: every baked package's C driver against the reference dump (CODEGEN.md §8a.11 CT-02), and
# one `crun <package> <values> <bytes>` row each.
c_values() {
  project_test cvalues "the C drivers" TestCValuesProject CANON_REQUIRE_CC=1 GOMEMLIMIT="$CVALUES_GOMEMLIMIT" \
    -crun.project "$proj/Resource/Config" -crun.objects "$RD_OBJ/clang"
  sed -n 's/^ *[A-Za-z_]*\.go:[0-9]*: \(crun .*\)$/\1/p' "$project_log"
}

# Worker modes, re-entered through xargs and go -toolexec.
case "${1:-}" in
  _cxx)
    measure cxx "$2" clang++ -O3 -g -std=c++20 -Wall -Wextra -Werror -c "-I$(dirname "$2")" "$2" -o /dev/null || true
    exit 0
    ;;
  _c)
    obj=$(c_obj "$RD_OBJ" "$2" "$3")
    if measure "c/$2" "$3" "$2" "${C_FLAGS[@]}" -c "-I$(dirname "$3")" "$3" -o "$obj"; then
      dirty=$(c_sections "$obj")
      if [ -n "$dirty" ]; then
        log=$(mktemp "$RD_LOGS/unit.XXXXXX")
        printf '%s has mutable or relocated data: %s\n' "$2" "${dirty//$'\n'/ }" > "$log"
        printf 'ct09\t%s\t0\t0\t1\t%s\n' "$3" "$log" >> "$RD_RESULTS"
      fi
    fi
    exit 0
    ;;
  _ts)
    measure "ts/$2" "$3" node "$ts_modules/$2/bin/tsc" "${TS_FLAGS[@]}" --typeRoots "$ts_modules/@types" "$3" || true
    exit 0
    ;;
  _gotool)
    tool=$2
    shift 2
    if [ "$(basename "$tool")" != compile ]; then exec "$tool" "$@"; fi
    pkg=""
    prev=""
    for a in "$@"; do
      if [ "$prev" = -p ]; then pkg=$a; fi
      prev=$a
    done
    case "$pkg" in
      "$RD_MODPFX" | "$RD_MODPFX"/*) ;;
      *) exec "$tool" "$@" ;;
    esac
    rc=0
    measure go "$pkg" "$tool" "$@" || rc=$?
    exit "$rc"
    ;;
  _patch)
    apply_patch "$2" "$3" "${4:-RD_PATCH}"
    exit 0
    ;;
  "") ;;
  *)
    echo "realdata-compile: unknown mode $1" >&2
    exit 2
    ;;
esac

sovereign=${SOVEREIGN:-$repo/../..}
if ! sovereign=$(cd "$sovereign" 2> /dev/null && pwd); then
  echo "realdata-compile: SKIPPED, no Sovereign tree at ${SOVEREIGN:-$repo/../..} (set SOVEREIGN=<root>)"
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
  echo "realdata-compile: SKIPPED, $sovereign lacks: ${missing[*]}"
  exit 0
fi

for tool in clang++ go node systemd-run rsync /usr/bin/time; do
  if ! command -v "$tool" > /dev/null; then
    echo "realdata-compile: $tool not found on PATH" >&2
    exit 2
  fi
done
if [ -n "${C_PATCH:-}" ]; then # a missing compiler fails the gate, it never skips
  for tool in "${C_COMPILERS[@]}" nm size readelf; do
    if ! command -v "$tool" > /dev/null; then
      echo "realdata-compile: $tool not found on PATH (the C units need gcc, clang, nm, size and readelf)" >&2
      exit 2
    fi
  done
fi
if [ -n "${RD_PATCH:-}${SH_PATCH:-}${C_PATCH:-}" ] && ! command -v patch > /dev/null; then
  echo "realdata-compile: patch not found on PATH" >&2
  exit 2
fi
if [ -n "${SH_PATCH:-}" ]; then # a missing shell fails the gate, it never skips (CANON_REQUIRE_SHELL, owed 3)
  for tool in bash dash node; do
    if ! command -v "$tool" > /dev/null; then
      echo "realdata-compile: $tool not found on PATH (the shell units need bash, dash and node)" >&2
      exit 2
    fi
  done
fi
for c in "${TS_COMPILERS[@]}"; do
  if [ ! -f "$ts_modules/$c/bin/tsc" ]; then
    echo "realdata-compile: $c not installed (npm ci --prefix tools/tsc)" >&2
    exit 2
  fi
done

jobs=${RD_JOBS:-$(($(nproc) / 2))}
if [ "$jobs" -gt "$MAX_JOBS" ]; then jobs=$MAX_JOBS; fi
if [ "$jobs" -lt 1 ]; then jobs=1; fi

work=$(mktemp -d "${TMPDIR:-/var/tmp}/canon-realdata.XXXXXX")
trap 'rm -rf "$work"' EXIT
proj="$work/proj"
export RD_RESULTS="$work/results.tsv" RD_LOGS="$work/logs"
mkdir -p "$proj/services" "$RD_LOGS"
: > "$RD_RESULTS"

phase() {
  echo "realdata-compile: $1 (+$(($(date +%s) - start)) s)"
}

die() {
  echo "realdata-compile: FAIL ($1)"
  exit 1
}

start=$(date +%s)
echo "realdata-compile: Sovereign $sovereign, $jobs jobs, scratch tree in $work"
(cd "$repo" && GOTOOLCHAIN=local go build -o "$work/canon" ./cmd/canon) || die "building canon"

phase "copying the project"
rd_copy_project "$sovereign" "$proj" || die "copying the project"

if [ -n "${RD_PATCH:-}" ]; then
  phase "applying RD_PATCH"
  apply_patch "$RD_PATCH" "$proj/Resource"
fi
if [ -n "${SH_PATCH:-}" ]; then
  phase "applying SH_PATCH"
  apply_patch "$SH_PATCH" "$proj/Resource" SH_PATCH
fi
if [ -n "${C_PATCH:-}" ]; then
  phase "applying C_PATCH"
  apply_patch "$C_PATCH" "$proj/Resource" C_PATCH
fi

# The data root of realdata-binary's patches (BIN_PATCH, rdbin_data and rdbin_types) is skipped by the build while its
# directory is absent: with C_PATCH it is made, so the data emits c are written and compiled (ADR-0031 §5.5).
if [ -n "${C_PATCH:-}" ] && grep -aq '^ *rdbin_data:' "$proj/Resource/Config/project.canon"; then
  mkdir -p "$proj/Resource/Config/rdbin" "$proj/Resource/Config/rdbin-types"
fi

phase "canon build"
cd "$proj/Resource/Config"
"$work/canon" build --max-warnings 100000 > "$work/build.log" 2>&1 || {
  tail -n "$FAIL_LINES" "$work/build.log"
  die "canon build"
}
grep -a 'errors,' "$work/build.log" | tail -n 1 || true
for svc in "${SERVICES[@]}"; do
  "$work/canon" build --max-warnings 100000 --only-root "$svc" > "$work/build-$svc.log" 2>&1 || {
    tail -n "$FAIL_LINES" "$work/build-$svc.log"
    die "canon build --only-root $svc"
  }
done
cd "$proj"

# Foreign-reader trigger (ADR-0028 §11.8): the largest foreign reader per target, logged only; a
# row over 750 lines opens the item in the next ADR and never changes PASS or FAIL.
phase "foreign-reader trigger"
trigger_out=$(cd "$repo" && CANON_FNSIZE_TREE="$proj" GOTOOLCHAIN=local go test -count=1 -v -run '^TestForeignReaderTrigger$' ./internal/testkit/fnsize 2>&1) || true
trigger_rows=$(printf '%s\n' "$trigger_out" | sed -n 's/^ *[A-Za-z_]*\.go:[0-9]*: \(trigger foreign-reader .*\)$/\1/p') || true
if [ -n "$trigger_rows" ]; then
  printf '%s\n' "$trigger_rows"
else
  trigger_why=$(printf '%s\n' "$trigger_out" | grep -a -m 1 -E '_test\.go:[0-9]+: |^--- FAIL|^FAIL|^#|^ok ' || true)
  echo "trigger foreign-reader: no row (${trigger_why:-no output})"
fi

# Shell units (ADR-0029 §5.5), given SH_PATCH: the generated bash and env files are the ones whose
# first line is the marker of SHELL.md SH-05.
if [ -n "${SH_PATCH:-}" ]; then
  phase "shell units"
  shell_units
fi

if [ -n "${C_PATCH:-}" ]; then
  phase "C"
  c_units
  phase "C values"
  c_values
fi

phase "C++"
find Source -name '*.gen.cpp' -print0 | sort -z | xargs -0 -r -P "$jobs" -n 1 "$self" _cxx

phase "TypeScript"
for c in "${TS_COMPILERS[@]}"; do
  find services -name '*.ts' -not -path '*/node_modules/*' -print0 | sort -z |
    xargs -0 -r -P "$jobs" -I '{}' "$self" _ts "$c" '{}'
done

# Go: one compile per generated package, timed by -toolexec; the standard library and the
# dependencies compile unmeasured. Offline: the module cache must hold the dependencies.
export GOTOOLCHAIN=local GOFLAGS=-mod=mod GOPROXY=off GOWORK=off GOCACHE="$work/gocache"
for svc in "${SERVICES[@]}"; do
  phase "Go $svc"
  RD_MODPFX=$(awk '$1 == "module" { print $2; exit }' "services/$svc/go.mod")
  export RD_MODPFX
  if ! (cd "services/$svc" && go build -p "$jobs" -toolexec "$self _gotool" ./... > "$work/go-$svc.log" 2>&1); then
    if ! grep -aq . "$work/go-$svc.log"; then echo "go build failed" > "$work/go-$svc.log"; fi
    printf 'go\tgo build services/%s\t0\t0\t1\t%s\n' "$svc" "$work/go-$svc.log" >> "$RD_RESULTS"
  fi
done

# The table, sorted by kind and unit; a row fails on a non-zero exit, on peak RSS or on time.
failed="$work/failed.tsv"
: > "$failed"
sort -t $'\t' -k1,1 -k2,2 "$RD_RESULTS" | awk -F '\t' -v maxrss="$MAX_RSS_KB" -v maxsecs="$MAX_SECS" -v srss="$SHELLRT_MAX_RSS_KB" -v ssecs="$SHELLRT_MAX_SECS" -v failed="$failed" '
  { why = ""
    lrss = maxrss; lsecs = maxsecs
    if ($1 == "shellrt" || $1 == "cvalues") { lrss = srss; lsecs = ssecs }
    if ($5 != 0) why = "exit " $5
    else if ($3 > lrss) why = sprintf("over %d MB", lrss / 1024)
    else if ($4 > lsecs) why = "over " lsecs " s"
    kind[NR] = $1; unit[NR] = $2; rss[NR] = $3; secs[NR] = $4; res[NR] = why == "" ? "ok" : "FAIL " why
    if (why != "") print $2 "\t" $6 > failed
    w = length($2); if (w > uw) uw = w }
  END { printf "%-8s %-*s %10s %8s  %s\n", "kind", uw, "unit", "peak RSS", "time", "result"
        for (i = 1; i <= NR; i++)
          printf "%-8s %-*s %7.0f MB %6.2f s  %s\n", kind[i], uw, unit[i], rss[i] / 1024, secs[i], res[i] }'

units=$(wc -l < "$RD_RESULTS")
nfail=$(wc -l < "$failed")
elapsed=$(($(date +%s) - start))
while IFS=$'\t' read -r unit log; do
  echo "--- $unit"
  { grep -avE '^(RDTIME|=== )|^ *--- (PASS|SKIP)|\.go:[0-9]+: crun ' "$log" | head -n "$FAIL_LINES" | sed "s|$work/||g"; } || true
done < "$failed"
if [ "$units" -eq 0 ]; then die "no generated unit found"; fi
if [ "$nfail" -gt 0 ]; then
  echo "realdata-compile: FAIL ($nfail of $units units, ${elapsed}s)"
  exit 1
fi
shellrt_note=""
if [ -n "${SH_PATCH:-}${C_PATCH:-}" ]; then shellrt_note="; shellrt and cvalues limits ${SHELLRT_MAX_RSS_KB} KB and ${SHELLRT_MAX_SECS} s, kill ${SHELLRT_KILL_SECS} s"; fi
echo "realdata-compile: PASS ($units units, limits ${MAX_RSS_KB} KB and ${MAX_SECS} s${shellrt_note}, ${elapsed}s)"
