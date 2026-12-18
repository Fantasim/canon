# ADR-0028 §16 step 5, discovery: the changed lines of a "diff -r" file grouped by shape, per kind of file.
# Usage: dryshape.py <diff> [kind] [top]. Read-only.
import re, sys, collections
def kind(f):
    b = f.rsplit('/', 1)[-1]
    if b in ('canon_runtime.h', 'canon_runtime_json.h', 'canon_runtime_bin.h'): return 'cpp-rt'
    if b == 'rt.go': return 'go-rt'
    for ext, k in (('.gen.go', 'go'), ('.go', 'go'), ('.ts', 'ts'), ('.json', 'json'), ('.h', 'h'), ('.cpp', 'cpp')):
        if b.endswith(ext): return k
    return 'other'
def hunks(path):
    f = None
    for ln in open(path, encoding='utf-8', errors='replace'):
        ln = ln.rstrip('\n')
        if ln.startswith('diff -r'): f = ln.split(' ')[-1]; continue
        if ln.startswith('Only in') or ln.startswith('Binary files'): yield ('ONLY', ln, ''); continue
        if ln.startswith('< ') or ln == '<': yield (f, '-', ln[2:])
        elif ln.startswith('> ') or ln == '>': yield (f, '+', ln[2:])
def shape(l):
    l = re.sub(r'"[^"]*"', '"S"', l); l = re.sub(r'\b[0-9a-f]{12,}\b', 'H', l); l = re.sub(r'\d+', 'N', l)
    return re.sub(r'[A-Za-z_]\w*', lambda m: m.group(0) if len(m.group(0)) < 4 or m.group(0) in KEEP else 'I', l.strip())[:150]
KEEP = set('return const static inline struct class func type string uint8 uint16 uint32 uint64 int64 int32 float64 float32 bool case switch default export function import package namespace optional std array nullptr presence opt_t Code FromCode Count Members CanonEvalCode schema include define public private unsigned char error errors range append'.split())
if __name__ == '__main__':
    want = sys.argv[2] if len(sys.argv) > 2 else None; top = int(sys.argv[3]) if len(sys.argv) > 3 else 40
    c = collections.defaultdict(collections.Counter); files = collections.defaultdict(set); n = collections.Counter()
    for f, s, l in hunks(sys.argv[1]):
        if f == 'ONLY': print(s[:200]); continue
        k = kind(f); n[k] += 1; files[k].add(f)
        c[k][s + ' ' + shape(l)] += 1
    for k in sorted(c):
        print('==', k, 'lines', n[k], 'files', len(files[k]), 'shapes', len(c[k]))
        if want and k != want: continue
        for sh, v in c[k].most_common(top): print('  %6d %s' % (v, sh))
