#!/bin/sh
# ADR-0023 §11.1, ADR-0026 §17.1, ADR-0027 §22.1: at most 3 heavy test runs (2 while a gate holds the slots) (eval, -race, fuzz, C++/Go/TS golden compiles) at once.
# Usage: /var/tmp/canon-v040/heavy.sh <command...>  — waits for one of two slots, runs, releases.
# Exit status is the command's.
TMPDIR=/var/tmp/canon-v040/test-tmp; GOTMPDIR=/var/tmp/canon-v040/test-tmp; export TMPDIR GOTMPDIR
while :; do
  for s in 1 2 3; do
    flock -n -E 75 "/var/tmp/canon-v040/heavy-$s.lock" "$@"
    rc=$?
    [ "$rc" -ne 75 ] && exit "$rc"
  done
  sleep 10
done
