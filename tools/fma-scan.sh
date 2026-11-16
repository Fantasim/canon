#!/usr/bin/env bash
# Release gate (DECISIONS 517, 518; CONFORMANCE.md section 5): no fused multiply-add in Canon's own
# code. Three scans, any one fails the gate:
#   arm64 (linux, darwin): cmd/canon is cross-built and `go tool objdump` lists every Canon symbol;
#     objdump decodes arm64, so the FMADD/FMSUB/FNMADD/FNMSUB mnemonics are matched in its output.
#   amd64 GOAMD64=v3, scan a: the compiler's own listing (-gcflags=...=-S) of every Canon package,
#     forced by a fresh build cache. The V* names are matched here, never in objdump's amd64 output.
#   amd64 GOAMD64=v3, scan b: the byte stream of the linked binary. Go's x86 disassembler does not
#     decode VEX, so its instruction lengths are wrong and a fused instruction can be folded into the
#     previous line; each symbol's encoding columns are joined and searched for a 3-byte VEX FMA3.
# Then it runs internal/eval/std's TestFloatArithNeverFuses with CANON_FMA_SCAN=1.
# A scan that sees no symbol (or no STEXT) fails.
#
# Usage: make fma-scan   (or: bash tools/fma-scan.sh)
# Cost: several minutes; opt-in, never part of `check`. Exit 1 on a finding.
set -euo pipefail
export LC_ALL=C
export GOTOOLCHAIN=local

cd "$(dirname "$0")/.."

# One target per line: <label> <GOOS> <GOARCH> <GOAMD64 or ->
targets=(
  'linux/arm64 linux arm64 -'
  'darwin/arm64 darwin arm64 -'
  'linux/amd64-v3 linux amd64 v3'
)
modpath='github.com/fantasim/canonlang'
symbols="^$modpath"
# arm64 mnemonics, as objdump prints them.
arm_fused='(^|[[:space:]])(FMADD[DS]|FMSUB[DS]|FNMADD[DS]|FNMSUB[DS])([[:space:]]|$)'
# amd64 mnemonics, as the compiler listing (-S) prints them.
listing_fused='[[:space:]](VFMADD|VFMSUB|VFNMADD|VFNMSUB)[0-9A-Z]*[[:space:]]'
# A 3-byte VEX (c4), map 0F38 under any R/X/B, pp=66, FMA3 opcode 96-9f, a6-af or b6-bf.
vex_fma='^c4[02468ace]2[0-9a-f][159d](9[6-9a-f]|a[6-9a-f]|b[6-9a-f])$'

# On disk, not /tmp: a RAM-backed /tmp would count the build cache against the memory cap.
work=$(mktemp -d -p /var/tmp fma-scan.XXXXXX)
trap 'rm -rf "$work"' EXIT
: >"$work/raw"

# scan_arm <label> <binary>: objdump mnemonics; records the symbol count.
scan_arm() {
  go tool objdump -s "$symbols" "$2" |
    awk -v label="$1" -v re="$arm_fused" -v counts="$work/counts" '
      /^TEXT / { sym = $2; n++; next }
      $0 ~ re { printf "%s: %s: %s: %s %s\n", label, $1, sym, $3, $4 }
      END { printf "%s objdump %d\n", label, n >> counts }' >>"$work/raw"
}

# scan_stream <label> <binary>: scan b, the joined byte stream per symbol.
scan_stream() {
  go tool objdump -s "$symbols" "$2" |
    awk -v label="$1" -v re="$vex_fma" -v counts="$work/counts" '
      function flush(   i, k, at) {
        for (i = 1; i + 7 <= length(hex); i += 2) {
          if (substr(hex, i, 8) !~ re) continue
          at = 0
          for (k = 1; k <= nl; k++) if (start[k] <= i) at = k
          printf "%s: %s: %s: stream %s\n", label, where[at], sym, substr(hex, i, 8)
        }
        hex = ""; nl = 0
      }
      /^TEXT / { flush(); sym = $2; n++; next }
      $3 ~ /^[0-9a-f]+$/ { nl++; start[nl] = length(hex) + 1; where[nl] = $1; hex = hex $3 }
      END { flush(); printf "%s stream %d\n", label, n >> counts }' >>"$work/raw"
}

# scan_listing: scan a, the compiler listing of every Canon package, on a fresh build cache.
scan_listing() {
  local label=$1
  GOOS=linux GOARCH=amd64 GOAMD64=v3 CGO_ENABLED=0 GOCACHE="$work/gocache" \
    go build -o /dev/null -gcflags="$modpath/...=-S" ./cmd/canon 2>"$work/listing" || {
    tail -n 40 "$work/listing"
    exit 1
  }
  # -S lines: "\t0x0010 00016 (/abs/path/file.go:12)\tMNEMONIC\toperands"; "# pkg" lines name the package.
  awk -v label="$label" -v re="$listing_fused" -v counts="$work/counts" '
    /^# / { pkg = $2; next }
    /STEXT/ { n++ }
    $0 ~ re {
      match($0, /\([^)]*:[0-9]+\)/)
      loc = substr($0, RSTART + 1, RLENGTH - 2)
      sub(/^.*\//, "", loc)
      mn = $0; sub(/^[^)]*\)[[:space:]]*/, "", mn); gsub(/[[:space:]]+/, " ", mn)
      printf "%s: %s: %s: listing %s\n", label, loc, pkg, mn
    }
    END { printf "%s listing %d\n", label, n >> counts }' "$work/listing" >>"$work/raw"
}

: >"$work/counts"
for target in "${targets[@]}"; do
  read -r label goos goarch goamd64 <<<"$target"
  bin="$work/canon-${goos}-${goarch}-${goamd64}"
  envs=(GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0)
  if [[ $goamd64 != - ]]; then
    envs+=(GOAMD64="$goamd64")
  fi
  echo "fma-scan: $label: building cmd/canon"
  env "${envs[@]}" go build -o "$bin" ./cmd/canon
  if [[ $goarch == amd64 ]]; then
    export GOOS="$goos" GOARCH="$goarch" GOAMD64="$goamd64"
    scan_stream "$label" "$bin"
    echo "fma-scan: $label: compiler listing"
    scan_listing "$label"
  else
    export GOOS="$goos" GOARCH="$goarch"
    scan_arm "$label" "$bin"
  fi
  unset GOOS GOARCH GOAMD64
done

summary=$(awk '{ printf "%s %s=%d; ", $1, $2, $3 }' "$work/counts")
if awk '$3 == 0 { bad = 1 } END { exit !bad }' "$work/counts"; then
  echo "fma-scan: FAIL: a scan saw no symbol ($summary)"
  exit 1
fi
if [[ -s "$work/raw" ]]; then
  echo "fma-scan: FAIL: fused multiply-add in Canon code (target: file:line: symbol: scan, instruction)"
  sort -u "$work/raw"
  exit 1
fi
echo "fma-scan: no fused instruction in Canon code; symbols scanned: ${summary%; }"

echo "fma-scan: running TestFloatArithNeverFuses"
CANON_FMA_SCAN=1 go test -count=1 -run '^TestFloatArithNeverFuses$' ./internal/eval/std/
echo "fma-scan: PASS"
