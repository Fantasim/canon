# Build the generated corpus: seeds at the default budget, and budget sweeps around reuse points.
# usage: python3 -I sweep.py <new-bin> <outdir> <seeds> <sweepseeds>
import os, subprocess, sys, shutil
NEW, OUT = sys.argv[1], sys.argv[2]
SEEDS, SWEEP = int(sys.argv[3]), int(sys.argv[4])
GEN = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'gen2.py')
os.makedirs(OUT, exist_ok=True)
cases = []

def gen(seed, d, budget=''):
    shutil.rmtree(d, ignore_errors=True)
    subprocess.run([sys.executable, '-I', GEN, str(seed), d] + ([str(budget)] if budget else []), check=True)

for seed in range(1, SEEDS + 1):
    d = os.path.join(OUT, 's%d' % seed)
    gen(seed, d)
    cases.append(d)

swept = 0
for seed in range(1, SEEDS + 1):
    if swept >= SWEEP:
        break
    d = os.path.join(OUT, 's%d' % seed)
    pts, st = os.path.join(d, '.pts'), os.path.join(d, '.st')
    env = dict(os.environ, CANON_P12_POINTS=pts, CANON_P12_STEPS=st)
    subprocess.run([NEW, 'check'], cwd=d, env=env, capture_output=True, timeout=120)
    points = [tuple(map(int, l.split())) for l in open(pts) if l.strip()] if os.path.exists(pts) else []
    total = int(open(st).read().split()[0].split('=')[1])
    os.remove(pts) if os.path.exists(pts) else None
    os.remove(st)
    if not points or total > 3000000:
        continue
    swept += 1
    budgets = {total - 1, total, total + 1}
    for s, n in points[:12]:
        budgets |= {s + 1, s + n - 1, s + n, s + n + 1, s + n + 2}
    if total <= 250:
        budgets |= set(range(1, total + 3))
    for b in sorted(x for x in budgets if x >= 1):
        bd = os.path.join(OUT, 's%d-b%d' % (seed, b))
        gen(seed, bd, b)
        cases.append(bd)
with open(os.path.join(OUT, 'cases.list'), 'w') as f:
    f.write('\n'.join(cases) + '\n')
print('cases', len(cases), 'swept seeds', swept)
