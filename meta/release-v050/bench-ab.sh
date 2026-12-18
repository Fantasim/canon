#!/usr/bin/env bash
# ADR-0028 §16 phase C: make bench-edit and make bench-lsp, tree A (git archive v0.4.0) against tree B (main), run
# A, B, A, B. Every measure printed by both trees is compared as B/A over the two runs' means. Fails (exit 1) when a
# B/A exceeds 1.10, or B's "Edit" p95 exceeds 0.450 s; the table goes to bench-ab.txt. The examples block is the same
# workload in both trees: only examples whose sources are byte-identical in v0.4.0 and main are kept, in both trees
# (§12.1 row 123, §13.8).
set -u
repo=${REPO:-/home/louis/Desktop/Sovereign/services/configlang}; R=/var/tmp/canon-v050/rel; W=/var/tmp/canon-050-ab
rm -rf "$W"; mkdir -p "$W/a" "$W/b" "$R/tmp" || exit 2
git -C "$repo" archive v0.4.0 | tar -x -C "$W/a" || exit 2
git -C "$repo" archive main | tar -x -C "$W/b" || exit 2
for d in "$W"/a/examples/*/ "$W"/a/examples/*/*/; do
  rel=${d#"$W"/a/}
  [ -f "$d/project.canon" ] || [ -n "$(find "$d" -maxdepth 1 -name '*.canon' -print -quit)" ] || continue
  if ! diff -r -q -x expected "$W/a/$rel" "$W/b/$rel" > /dev/null 2>&1; then rm -rf "$W/a/$rel" "$W/b/$rel"; fi
done
for d in "$W"/b/examples/*/ "$W"/b/examples/*/*/; do  # examples only main has (ids, binary, guide/binarydata, ...)
  rel=${d#"$W"/b/}
  [ -d "$W/a/$rel" ] || rm -rf "$W/b/$rel"
done
for t in a b; do  # a tier name whose packages were all removed above is E1018: drop it from the tiers lists
  python3 -I - "$W/$t/examples" <<'PY' || exit 2
import os, re, sys
root = sys.argv[1]; path = os.path.join(root, 'project.canon'); src = open(path).read()
def placed(name):
    d = os.path.join(root, *name.split('.'))
    return os.path.isdir(d) and any(f.endswith('.canon') for _, _, fs in os.walk(d) for f in fs)
m = re.search(r'\n  tiers \{\n.*?\n  \}\n', src, re.S)
if not m: sys.exit('no tiers block in ' + path)
def prune(l):
    names = [n.strip() for n in l.group(2).split(',')]
    return l.group(1) + ', '.join(n for n in names if placed(n)) + ']'
block = re.sub(r'(\n    \w+: \[)([^\]]*)\]', prune, m.group(0))
open(path, 'w').write(src[:m.start()] + block + src[m.end():])
PY
done
diff -r -q -x expected -x project.canon "$W/a/examples" "$W/b/examples" > "$W/examples.diff" 2>&1
[ -s "$W/examples.diff" ] && { echo "the two example trees differ:"; cat "$W/examples.diff"; exit 2; }
for run in 1 2; do
  for t in a b; do
    for target in bench-edit bench-lsp; do
      (cd "$W/$t" && TMPDIR=$R/tmp make "$target") > "$W/$t.$target.$run.log" 2>&1 && continue
      # tree A missing its own bound is not the candidate's failure: its measures are still compared, and the miss is
      # printed. Any other failure of A (no examples block, a FAIL that is not a bound), and every failure of B, stops.
      if [ "$t" = a ] && grep -q 'EXCEEDED' "$W/$t.$target.$run.log" && ! grep -q 'is not measured' "$W/$t.$target.$run.log"; then
        echo "tree A missed its own bound ($target, run $run):"; grep 'EXCEEDED' "$W/$t.$target.$run.log"; continue
      fi
      echo "$t $target failed"; exit 1
    done
  done
done
python3 -I - "$W" > "$W/bench-ab.txt" <<'PY'
import re, sys, statistics
W = sys.argv[1]
def edit(path):
    out = {}; block = ''  # the two blocks (the benchmark, the examples) print measures of the same name
    for l in open(path):
        m = re.match(r'=== RUN +TestBenchEdit/(\w+)', l)
        if m: block = m.group(1)
        m = re.search(r'editbench_test\.go:\d+: (.+?)\s{2,}([0-9.]+) s\b', l)
        if m: out[block + ': ' + re.sub(r', p95 of \d+ .*', ', p95', m.group(1))] = float(m.group(2))
    return out
def dur(s):
    m = re.match(r'([0-9.]+)(ms|s|µs)', s); v = float(m.group(1))
    return v / 1000 if m.group(2) == 'ms' else (v / 1e6 if m.group(2) == 'µs' else v)
def lsp(path):
    out = {}
    for l in open(path):
        m = re.search(r'p95 ([0-9.]+(?:ms|s|µs))', l)
        if m: out['lsp p95'] = dur(m.group(1))
        m = re.search(r'first pass after open[^:]*: ([0-9.]+(?:ms|s|µs))', l)
        if m: out['lsp cold first pass'] = dur(m.group(1))
    return out
bad = 0
for target, parse in (('bench-edit', edit), ('bench-lsp', lsp)):
    runs = {t: [parse(f'{W}/{t}.{target}.{r}.log') for r in (1, 2)] for t in 'ab'}
    for name in sorted(set(runs['a'][0]) & set(runs['b'][0])):
        a = statistics.mean(x[name] for x in runs['a'] if name in x)
        b = statistics.mean(x[name] for x in runs['b'] if name in x)
        ratio = b / a if a else 0
        miss = ratio > 1.10 or (': Edit' in name and b > 0.450)
        bad += miss
        print(f'{target:10} {name:62} A {a:8.3f} s  B {b:8.3f} s  B/A {ratio:5.2f}  {"MISS" if miss else "ok"}')
print('exit=%d' % (1 if bad else 0))
sys.exit(1 if bad else 0)
PY
rc=$?
cat "$W/bench-ab.txt"
exit "$rc"
