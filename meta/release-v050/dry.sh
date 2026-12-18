#!/usr/bin/env bash
# ADR-0028 §16 step 5: the Resource dry run. Read-only on Resource and Source (a clone and copies under /var/tmp).
# Usage: dry.sh gate | roots | rounds | diff. Logs /var/tmp/canon-050-dry/{logs,times,diff}; each part ends "<part> exit=N"
# in dry.log. The steps are those of Resource's Tools/hooks/pre-push (ADR-0021 §8 step 4), on a fresh farm per binary:
# P = the pinned 0.4.0, C = the candidate, V = the candidate with the three speed units reverted, O = 0.3.0.
set -uo pipefail
D=/var/tmp/canon-050-dry; SV=/home/louis/Desktop/Sovereign; RES=$SV/Resource; SRC=$SV/Source
declare -A BIN=([P]=$D/canon-0.4.0-pinned [C]=$D/canon [V]=$D/canon-reverted [O]=$D/canon-0.3.0 [J]=$D/canon-jc)
CONS="monitoring admin website trello wiki"
mkdir -p "$D"/{farms,logs,times,diff}

mkfarm() {  # mkfarm LABEL: res = a clone of Resource at RESOURCE_SHA, src = the @source inputs, empty consumer roots
  local F=$D/farms/$1 p; rm -rf "$F"; mkdir -p "$F/src"
  git clone -q "$RES" "$F/res" && git -C "$F/res" -c advice.detachedHead=false checkout -q --detach "$(cat "$D/RESOURCE_SHA")" || return 1
  while IFS= read -r p; do
    case "$p" in ''|*/) continue ;; esac
    [ -f "$SRC/$p" ] || continue
    mkdir -p "$F/src/$(dirname "$p")"; cp -p "$SRC/$p" "$F/src/$p"
  done < <(grep -rhoE --include='*.canon' '"@source/[^"]*"' "$F/res/Config" | tr -d '"' | sed 's|^@source/||' | LC_ALL=C sort -u)
  for r in $CONS; do mkdir -p "$F/root-$r"; done
}
step() {  # step LABEL NAME ARGS...: one canon command on the farm, heavy lock, 12G scope, nice 15, timed
  local label=$1 name=$2 F=$D/farms/$1 b=${BIN[${1:0:1}]} rc lfd r; shift 2
  local roots=(-root "resource=$F/res" -root "source=$F/src"); for r in $CONS; do roots+=(-root "$r=$F/root-$r"); done
  exec {lfd}>>"${XDG_RUNTIME_DIR:-/tmp}/sov-canon-heavy.lock"; flock -x -w 3600 "$lfd"
  local l0; l0=$(cut -d' ' -f1 /proc/loadavg)
  /usr/bin/time -f "$label\t$name\t%e\t%U\t%M\t%x\t$l0" -a -o "$D/times/summary.tsv" \
    systemd-run --user --scope --quiet -p MemoryMax=12G -p MemorySwapMax=0 nice -n 15 \
    "$b" "$@" -color never -project "$F/res/Config" "${roots[@]}" > "$D/logs/$label.$name.out" 2>&1
  rc=$?; exec {lfd}>&-
  echo "$label $name rc=$rc"; return $rc
}
srcmatch() {  # every file of the farm's Source copy against the Source tree
  local F=$D/farms/$1 f
  (cd "$F/src" && find . -type f | sed 's|^\./||' | LC_ALL=C sort) | while IFS= read -r f; do
    if [ ! -f "$SRC/$f" ]; then echo "missing $f"; elif ! cmp -s "$F/src/$f" "$SRC/$f"; then echo "stale $f"; fi
  done > "$D/logs/$1.srcmatch"
}
gate() {  # gate LABEL: the hook's steps; the candidate's changed outputs are counted, not refused
  local L=$1 F=$D/farms/$1 bad=0 r
  mkfarm "$L" || return 2
  step "$L" fmt fmt -check || bad=1
  step "$L" build build -max-warnings 0 -format json || bad=1
  (cd "$F/res" && bash Tools/canon_gate_checks.sh owned "$D/logs/$L.build.out") > "$D/logs/$L.owned" 2>&1; echo "$L owned rc=$?"
  git -C "$F/res" status --porcelain > "$D/logs/$L.status.build"; echo "$L changed committed files: $(wc -l < "$D/logs/$L.status.build")"
  srcmatch "$L"; echo "$L srcmatch lines: $(wc -l < "$D/logs/$L.srcmatch")"
  rm -rf "$F/src.1"; cp -a "$F/src" "$F/src.1"; cp -a "$F/res" "$F/res.1"
  (cd "$F/res" && bash Tools/canon_gate_checks.sh blind "$D/logs/$L.build.out" "$F/src") > "$D/logs/$L.blindrm" 2>&1 || { echo "$L blind removal failed"; bad=1; }
  for r in $CONS; do rm -rf "${F:?}/root-$r"; mkdir -p "$F/root-$r"; done
  step "$L" blind build -max-warnings 0 -format json || bad=1
  diff -rq -x .git -x .canon "$F/res.1" "$F/res" > "$D/logs/$L.blind.resdiff" 2>&1 || { echo "$L blind rebuild: other bytes in the clone"; bad=1; }
  diff -rq "$F/src.1" "$F/src" > "$D/logs/$L.blind.srcdiff" 2>&1 || { echo "$L blind rebuild: other Source bytes"; bad=1; }
  rm -rf "$F/res.1"
  step "$L" lock lock check || bad=1
  step "$L" check check -max-warnings 0 || bad=1
  step "$L" test test || bad=1
  step "$L" buildcheck build -check -max-warnings 0 || bad=1
  return $bad
}
case "${1:-}" in
gate) rc=0; gate P1 || rc=1; gate C1 || rc=1
  [ -s "$D/logs/P1.status.build" ] && { echo "the pinned canon changes committed outputs: Resource's own state"; rc=1; }
  [ -s "$D/logs/P1.srcmatch" ] && { echo "the pinned canon's Source outputs differ from the Source tree"; rc=1; } ;;
roots) rc=0  # the five consumer roots, on the gate's farms
  for L in P1 C1; do for r in $CONS; do rm -rf "$D/farms/$L/root-$r"; mkdir -p "$D/farms/$L/root-$r"
    step "$L" "only-$r" build -only-root "$r" -format json || rc=1; done; done ;;
rounds) rc=0  # costs: 3 interleaved rounds of check, build, build -check and test, and check's JSON, per binary
  for L in C2 V2 P2 O2; do mkfarm "$L" || rc=2; done
  for n in 1 2 3; do for L in C2 V2 P2 O2; do
    for c in check build buildcheck test; do
      case $c in buildcheck) a="build -check" ;; *) a=$c ;; esac
      step "$L" "$c.$n" $a -max-warnings 100000 || { [ "$L" = O2 ] || rc=1; }
    done
    step "$L" "checkjson.$n" check -max-warnings 100000 -format json || { [ "$L" = O2 ] || rc=1; }
    sed 's/,"ms":[0-9]*//' "$D/logs/$L.checkjson.$n.out" > "$D/logs/$L.checkjson.$n.json"
  done; done
  cmp "$D/logs/C2.checkjson.1.json" "$D/logs/V2.checkjson.1.json" || { echo "check differs from the reverted candidate"; rc=1; }
  for n in 1 2 3; do cmp -s "$D/logs/C2.check.$n.out" "$D/logs/V2.check.$n.out" || echo "check text $n differs (timing lines?)"; done
  diff -rq -x .git -x .canon "$D/farms/C2/res" "$D/farms/V2/res" > "$D/diff/cand-vs-reverted.res" 2>&1 || { echo "outputs differ from the reverted candidate (res)"; rc=1; }
  diff -rq "$D/farms/C2/src" "$D/farms/V2/src" > "$D/diff/cand-vs-reverted.src" 2>&1 || { echo "outputs differ from the reverted candidate (src)"; rc=1; }
  for r in $CONS; do diff -rq "$D/farms/C2/root-$r" "$D/farms/V2/root-$r" >> "$D/diff/cand-vs-reverted.roots" 2>&1 || { echo "outputs differ from the reverted candidate ($r)"; rc=1; }; done ;;
diff) rc=0  # the pinned canon's outputs against the candidate's, for the classifier
  diff -r -x .git -x .canon "$D/farms/P1/res" "$D/farms/C1/res" > "$D/diff/res.diff"
  diff -r "$D/farms/P1/src" "$D/farms/C1/src" > "$D/diff/src.diff"
  : > "$D/diff/roots.diff"; for r in $CONS; do diff -r "$D/farms/P1/root-$r" "$D/farms/C1/root-$r" >> "$D/diff/roots.diff"; done
  wc -l "$D"/diff/*.diff ;;
clean) rc=0  # one clean timing of check and build, the candidate against the pinned canon, 3 interleaved rounds
  for n in 1 2 3; do for L in C1 P1; do for c in check build; do step "$L" "clean-$c.$n" $c -max-warnings 100000 || rc=1; done; done; done ;;
probe) rc=0; L=${2:-J1}  # one binary, the build and the five roots, for a fix checked before its gate
  mkfarm "$L" || rc=2; step "$L" build build -max-warnings 0 -format json || rc=1
  for r in $CONS; do step "$L" "only-$r" build -only-root "$r" -format json || rc=1; done ;;
*) echo "usage: dry.sh gate|roots|rounds|diff|probe"; exit 2 ;;
esac
echo "$1 exit=$rc" | tee -a "$D/dry.log"
