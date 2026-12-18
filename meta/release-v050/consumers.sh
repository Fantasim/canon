#!/usr/bin/env bash
# ADR-0028 §16 step 8, the consumer compile (a one-off, not a gate): admin, monitoring, trello, website and wiki at
# their day's HEAD in git-archive copies under /var/tmp, built -only-root with the pinned 0.4.0 and with the candidate,
# then go vet ./... per module and tsc --noEmit where web/tsconfig.json is. Read-only on the services (their
# node_modules are linked, never written). Usage: consumers.sh. Logs /var/tmp/canon-050-dry/consumers/logs.
set -u
D=/var/tmp/canon-050-dry; C=$D/consumers; SV=/home/louis/Desktop/Sovereign; S=$SV/services
SVCS="admin monitoring trello website wiki"
declare -A BIN=([v040]=$D/canon-0.4.0-pinned [v050]=$D/canon)
rm -rf "$C"; mkdir -p "$C/logs"
for s in $SVCS; do echo "$s $(git -C "$S/$s" rev-parse HEAD) dirty=$(git -C "$S/$s" status --porcelain | wc -l)"; done > "$C/heads.txt"
for v in v040 v050; do
  mkdir -p "$C/$v/src"
  git clone -q "$SV/Resource" "$C/$v/res" && git -C "$C/$v/res" -c advice.detachedHead=false checkout -q --detach "$(cat "$D/RESOURCE_SHA")" || exit 2
  cp -a "$D/farms/P1/src/." "$C/$v/src/"
  for s in $SVCS; do mkdir -p "$C/$v/$s" "$C/$v/empty-$s"; git -C "$S/$s" archive HEAD | tar -x -C "$C/$v/$s"; done
  for s in $SVCS; do
    R=(-root "resource=$C/$v/res" -root "source=$C/$v/src")
    for r in $SVCS; do if [ "$r" = "$s" ]; then R+=(-root "$r=$C/$v/$r"); else R+=(-root "$r=$C/$v/empty-$r"); fi; done
    nice -n 10 "${BIN[$v]}" build -only-root "$s" -color never -project "$C/$v/res/Config" "${R[@]}" > "$C/logs/$v.build.$s.out" 2>&1
    echo "$v build $s rc=$?"
    (cd "$C/$v/$s" && git init -q . 2>/dev/null; true)
  done
  export GOTOOLCHAIN=local GOPROXY=off
  for s in $SVCS; do
    d=$C/$v/$s; : > "$C/logs/$v.vet.$s.out"
    for m in $(cd "$d" && find . -name go.mod -not -path '*/node_modules/*' -not -path './vendor/*' -exec dirname {} \; | sort); do
      if [ -d "$d/$m/vendor" ]; then f=-mod=vendor; else f=-mod=mod; fi
      (cd "$d/$m" && GOFLAGS=$f nice -n 10 go vet ./...) >> "$C/logs/$v.vet.$s.out" 2>&1; echo "$v vet $s $m rc=$?"
    done
    if [ -f "$d/web/tsconfig.json" ] && [ -d "$S/$s/web/node_modules" ]; then
      ln -sfn "$S/$s/web/node_modules" "$d/web/node_modules"
      (cd "$d/web" && { [ ! -x node_modules/.bin/svelte-kit ] || nice -n 10 node_modules/.bin/svelte-kit sync; } && nice -n 10 node_modules/.bin/tsc --noEmit) > "$C/logs/$v.tsc.$s.out" 2>&1; echo "$v tsc $s rc=$?"
    fi
  done
done 2>&1 | tee "$C/run.log"
for s in $SVCS; do for k in vet tsc; do
  [ -f "$C/logs/v040.$k.$s.out" ] || continue
  if diff -q <(sed "s|$C/v040|X|g" "$C/logs/v040.$k.$s.out") <(sed "s|$C/v050|X|g" "$C/logs/v050.$k.$s.out") > /dev/null; then echo "$s $k: identical under both ($(wc -l < "$C/logs/v050.$k.$s.out") lines)"; else echo "$s $k: DIFFERS"; fi
done; done | tee -a "$C/run.log"
