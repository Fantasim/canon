#!/usr/bin/env bash
# ADR-0028 §16 phase C after the bench A/B: bench-scale, bench-conform, bench-binary, each with its exit line.
# Log: /var/tmp/canon-v050/rel/phase-C-rest.log (last line exit=N).
set -u
REPO=${REPO:-/home/louis/Desktop/Sovereign/services/configlang}; R=/var/tmp/canon-v050/rel
export TMPDIR=$R/tmp GOTMPDIR=$R/tmp GOTOOLCHAIN=local
cd "$REPO" || exit 2
{ rc=0
  for t in bench-scale bench-conform bench-binary; do
    echo "== $t $(date -u +%FT%TZ) load $(cut -d' ' -f1-3 /proc/loadavg)"; make "$t"; r=$?; echo "$t exit=$r"; [ "$r" -eq 0 ] || rc=$r
  done
  echo "exit=$rc"; } > "$R/phase-C-rest.log" 2>&1
