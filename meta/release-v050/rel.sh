#!/usr/bin/env bash
# ADR-0028 §16 steps 2-3: release phases A, B, C and X chained, each with its own exit line.
# Usage: rel.sh [A|B|C|X]. Logs: /var/tmp/canon-v050/rel/phase-<X>.log, rel.log.
set -u
REPO=${REPO:-/home/louis/Desktop/Sovereign/services/configlang}; export REPO
R=/var/tmp/canon-v050/rel; mkdir -p "$R/tmp"
here=$(dirname "$(readlink -f "$0")")
export TMPDIR=$R/tmp GOTMPDIR=$R/tmp GOTOOLCHAIN=local
if ! cd "$REPO"; then echo "exit=2" >> "$R/rel.log"; exit 0; fi
cap3="systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env"
start=${1:-A}
run() { [ "$(expr index ABCX "$1")" -ge "$(expr index ABCX "$start")" ] || return 0  # phases before $start skipped
        n=$1; shift
        { "$@"; rc=$?; echo "exit=$rc"; } > "$R/phase-$n.log" 2>&1
        echo "phase $n exit=$rc" >> "$R/rel.log"
        [ "$rc" -eq 0 ] || { echo "exit=$rc" >> "$R/rel.log"; exit 0; }; }
fuzzall() {  # every Fuzz target of the module but FuzzMinimalWriteAll (make fuzz-edit), 3 minutes each
  for pkg in $(go list ./...); do
    for f in $(go test -list '^Fuzz' "$pkg" | grep '^Fuzz'); do
      [ "$f" = FuzzMinimalWriteAll ] && continue
      echo "== $pkg $f"; $cap3 go test -run '^$' -fuzz "^$f\$" -fuzztime 3m -parallel 4 "$pkg" || return 1
    done
  done
  make fuzz-open-binary FUZZ_TIME=3m || return 1  # EX-BINARY's target (§9.7, §10.2)
  [ -z "$(git status --porcelain -- . ':(exclude)meta')" ] || { git status --porcelain; return 1; }; }
phaseA() { make stress && make fuzz-edit && [ -z "$(git status --porcelain -- . ':(exclude)meta')" ] && fuzzall; }
owedlong() {  # owed 54: files past 2^30 bytes in Go and C++; owed 163: generated binary programs at N=200, three seeds
  $cap3 CANON_REQUIRE_CXX=1 go test -count=1 -timeout 30m ./internal/gen/cpp/runtime -run '^TestBinReadFileLength$' -v -binrt.nightly || return 1
  $cap3 go test -count=1 -timeout 30m ./internal/gen/go -run '^TestBinReadFileLength$' -v -gobinrt.nightly || return 1
  for s in 1 1000001 2000001; do
    $cap3 CANON_REQUIRE_CXX=1 CANON_REQUIRE_TS=1 go test -count=1 -timeout 120m ./internal/testkit/progen -run '^TestBinReaders$' -progen.n 200 -progen.seed $s || return 1
  done; }
phaseB() { make progen-nightly && make fuzz-formulas && make fuzz-reader && make fuzz-binary && owedlong && make fma-scan; }
phaseC() { "$here/bench-ab.sh" && make bench-scale && make bench-conform && make bench-binary; }
phaseX() { GOOS=windows go vet ./... && GOOS=darwin go vet ./... && for p in 2 4 0; do
             for pkg in ./api ./internal/workspace ./internal/edit ./internal/build ./internal/load ./internal/lsp \
               ./internal/writelock ./internal/value ./internal/cli ./internal/binwire ./internal/gen/bin \
               ./internal/testkit/bindiff; do
               if [ "$p" = 0 ]; then g=""; else g="GOMAXPROCS=$p"; fi
               /var/tmp/canon-v050/heavy.sh REL $cap3 $g go test -race -count=1 -timeout 60m "$pkg" || return 1
             done; done; }
run A phaseA
run B phaseB
run C phaseC
run X phaseX
echo "exit=0" >> "$R/rel.log"
