# ADR-0028 §16 step 5, the guard beside dryclass.py: every declaration a consumer can name, in the pinned canon's
# outputs and the candidate's. Prints, per kind, the declarations removed or changed (in the old tree, not in the new)
# and the count added. Usage: dryapi.py <old tree> <new tree>. Read-only. A changed signature is never a "moved line".
import os, re, sys, collections
GO = re.compile(r'^(func (\([^)]*\) )?[A-Z]\w*\(.*\{|type [A-Z]\w* .*|\t[A-Z]\w* [^=]*$)')
TS = re.compile(r'^export (declare )?(function|const|type|interface|class|enum) .*')
CPP = re.compile(r'^\s*(?!return|if|for|while|else|//|///|#)[\w:<>,&\*\s~\[\]]+\b(\w+)\([^;{]*\)\s*(const)?\s*(noexcept)?\s*(\{.*|;)$')
def decls(root):
    out = collections.defaultdict(collections.Counter)
    for d, _, fs in os.walk(root):
        if '/.git' in d or '/.canon' in d: continue
        for f in fs:
            k = 'go' if f.endswith('.go') else 'ts' if f.endswith('.ts') else 'cpp' if f.endswith('.h') else None
            if not k or f in ('rt.go', 'canon_runtime.h', 'canon_runtime_json.h', 'canon_runtime_bin.h'): continue
            rel = os.path.relpath(os.path.join(d, f), root)
            for l in open(os.path.join(d, f), encoding='utf-8', errors='replace'):
                l = l.rstrip('\n')
                if k == 'go' and GO.match(l): out[k][rel + ': ' + re.sub(r'\s*\{.*$', '', l.strip())] += 1
                elif k == 'ts' and TS.match(l): out[k][rel + ': ' + re.sub(r'\s*[={].*$', '', l.strip())] += 1
                elif k == 'cpp' and CPP.match(l) and not l.startswith('        '): out[k][rel + ': ' + re.sub(r'\s*\{.*$', '', re.sub(r'\s+', ' ', l.strip()))] += 1
    return out
a, b = decls(sys.argv[1]), decls(sys.argv[2])
for k in ('go', 'ts', 'cpp'):
    gone, new = a[k] - b[k], b[k] - a[k]
    print('== %s: %d declarations before, %d after; %d removed or changed, %d added' % (k, sum(a[k].values()), sum(b[k].values()), sum(gone.values()), sum(new.values())))
    for s in sorted(gone)[:int(sys.argv[3]) if len(sys.argv) > 3 else 400]: print('  - ' + s[:230])
