#!/usr/bin/env bash
# Header weight of generated C++ units (ADR-0028 §11.14, ADR-0026 §5): preprocesses each given
# *.gen.cpp at -std=c++20 and attributes the preprocessed bytes by the file of each line marker.
# The measure is the share of generated headers (*.gen.h) in the summed preprocessed bytes of
# the units; over 50% opens the forward-declaring header item in the next ADR (a log, not a
# release failure). Committed from the research script pp1.sh of ADR-0028 §11.14.
#
# Usage:  bash tools/header-weight.sh [-I dir]... (the flag and its directory are two words)
#         bash tools/header-weight.sh <unit.gen.cpp | dir>...
#   A directory stands for every *.gen.cpp under it. Each unit is preprocessed with -I of its
#   own directory, then the -I directories given. Read-only: nothing is written.
# Output: one `unit <path> <total-bytes> <generated-header-bytes>` row per unit, then
#   `header-weight <category> <bytes> <percent>` rows (gen_h, runtime, nlohmann, std, own_cpp,
#   other), then `header-weight generated-headers <percent> of <bytes>` and the same without
#   nlohmann (the binary-data case).
# Exit: 0; 1 a unit does not preprocess; 2 usage or a missing tool.
set -euo pipefail
export LC_ALL=C

includes=()
while [ "${1:-}" = -I ]; do
  if [ "$#" -lt 2 ]; then
    echo "usage: header-weight.sh [-I dir]... <unit.gen.cpp | dir>... (-I and its directory are two words)" >&2
    exit 2
  fi
  includes+=("-I$2")
  shift 2
done
if [ "$#" -eq 0 ]; then
  echo "usage: header-weight.sh [-I dir]... <unit.gen.cpp | dir>..." >&2
  exit 2
fi
if ! command -v clang++ > /dev/null; then
  echo "header-weight: clang++ not found on PATH" >&2
  exit 2
fi

units=()
for arg in "$@"; do
  if [ -d "$arg" ]; then
    while IFS= read -r -d '' u; do units+=("$u"); done < <(find "$arg" -name '*.gen.cpp' -print0 | sort -z)
  else
    units+=("$arg")
  fi
done
if [ "${#units[@]}" -eq 0 ]; then
  echo "header-weight: no *.gen.cpp unit" >&2
  exit 2
fi

# attribute <unit>: reads the preprocessed text, prints "category bytes" per category.
attribute() {
  awk -v own="$1" '
    function category(p) {
      if (p == own) return "own_cpp"
      if (p ~ /\.gen\.h$/) return "gen_h"
      if (p ~ /canon_runtime/) return "runtime"
      if (p ~ /\/nlohmann\//) return "nlohmann"
      if (p ~ /^\/usr\// || p ~ /^</) return "std"
      return "other"
    }
    BEGIN { cur = "other" }
    /^# [0-9]+ "/ { q = index($0, "\""); r = substr($0, q + 1); cur = category(substr(r, 1, index(r, "\"") - 1)); next }
    { bytes[cur] += length($0) + 1 }
    END { for (c in bytes) print c, bytes[c] }'
}

cats=(gen_h runtime nlohmann std own_cpp other)
declare -A sum=()
for c in "${cats[@]}"; do sum[$c]=0; done
for u in "${units[@]}"; do
  pre=$(clang++ -std=c++20 -E "-I$(dirname "$u")" "${includes[@]}" "$u" 2> /dev/null) || {
    echo "header-weight: $u does not preprocess" >&2
    exit 1
  }
  total=0 gen=0
  while read -r c b; do
    sum[$c]=$((${sum[$c]} + b))
    total=$((total + b))
    if [ "$c" = gen_h ]; then gen=$b; fi
  done < <(printf '%s\n' "$pre" | attribute "$u")
  printf 'unit %s %d %d\n' "$u" "$total" "$gen"
done

all=0
for c in "${cats[@]}"; do all=$((all + ${sum[$c]})); done
for c in "${cats[@]}"; do
  awk -v c="$c" -v b="${sum[$c]}" -v t="$all" 'BEGIN { printf "header-weight %s %d %.1f%%\n", c, b, t ? 100 * b / t : 0 }'
done
awk -v g="${sum[gen_h]}" -v t="$all" 'BEGIN { printf "header-weight generated-headers %.1f%% of %d\n", t ? 100 * g / t : 0, t }'
awk -v g="${sum[gen_h]}" -v t="$((all - sum[nlohmann]))" 'BEGIN { printf "header-weight generated-headers-without-nlohmann %.1f%% of %d\n", t ? 100 * g / t : 0, t }'
