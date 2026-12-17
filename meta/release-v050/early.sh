#!/usr/bin/env bash
# Discovery only (log 2026-12-17): phase B's targets after fuzz-formulas, each with its own log; every one runs, whatever the others give.
# Usage: early.sh <absolute worktree>. Logs: /var/tmp/canon-v050/early/<target>.log.
set -u
cd "$1" || exit 2
E=/var/tmp/canon-v050/early; mkdir -p "$E/tmp"
export TMPDIR=$E/tmp GOTMPDIR=$E/tmp GOTOOLCHAIN=local
cap3="systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env"
step() { n=$1; shift; "$@" > "$E/$n.log" 2>&1; echo "$n exit=$?"; }
step fuzz-reader make fuzz-reader
step fuzz-binary make fuzz-binary
step length-cpp $cap3 CANON_REQUIRE_CXX=1 go test -count=1 -timeout 30m ./internal/gen/cpp/runtime -run '^TestBinReadFileLength$' -v -binrt.nightly
step length-go $cap3 go test -count=1 -timeout 30m ./internal/gen/go -run '^TestBinReadFileLength$' -v -gobinrt.nightly
for s in 1 1000001 2000001; do
  step "readers-$s" $cap3 CANON_REQUIRE_CXX=1 CANON_REQUIRE_TS=1 go test -count=1 -timeout 120m ./internal/testkit/progen -run '^TestBinReaders$' -progen.n 200 -progen.seed $s
done
step fma-scan make fma-scan
