#!/usr/bin/env bash
# The v0.5.0 release's phase B after JOIN-COMPAT, shortened on Louis's word of 2026-12-18 ("can you speed it up"): the
# seeds of one target side by side instead of one after another (they are correctness runs, no timing is read from
# them). Usage: parB.sh <checkout> formulas|nightly. Logs /var/tmp/canon-v050/rel/parB/<target>.<seed>.log; the last
# line of <target>.log is exit=N. fuzz-reader, fuzz-binary, the long files and fma-scan are not redone (log 12-18).
set -u
tree=$1; what=$2; P=/var/tmp/canon-v050/rel/parB; mkdir -p "$P" /var/tmp/canon-v050/rel/tmp
export TMPDIR=/var/tmp/canon-v050/rel/tmp GOTMPDIR=/var/tmp/canon-v050/rel/tmp GOTOOLCHAIN=local
cd "$tree" || exit 2
case $what in
  formulas) target=fuzz-formulas; var=FORMULAS_SEEDS; seeds="1 1000003 2000029" ;;
  nightly) target=progen-nightly; var=PROGEN_SEEDS; seeds="1 1000001 2000001" ;;
  *) exit 2 ;;
esac
echo "start $(date -u +%FT%TZ) head $(git rev-parse HEAD) load $(cut -d' ' -f1-3 /proc/loadavg)" > "$P/$what.log"
pids=""
for s in $seeds; do
  ( make "$target" "$var=$s" > "$P/$what.$s.log" 2>&1; echo "exit=$?" >> "$P/$what.$s.log" ) &
  pids="$pids $!"
done
wait $pids
rc=0; for s in $seeds; do l=$(tail -n1 "$P/$what.$s.log"); echo "$what seed $s $l" >> "$P/$what.log"; [ "$l" = "exit=0" ] || rc=1; done
[ -z "$(git status --porcelain -- . ':(exclude)meta')" ] || { git status --porcelain >> "$P/$what.log"; rc=1; }
echo "end $(date -u +%FT%TZ)" >> "$P/$what.log"; echo "exit=$rc" >> "$P/$what.log"
