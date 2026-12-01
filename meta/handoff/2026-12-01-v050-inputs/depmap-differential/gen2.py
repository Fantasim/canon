# Generate a variant of the nested dependent-map probe from a seed.
# usage: python3 -I gen2.py <seed> <outdir> [budget]
import random, sys, os

seed, out = int(sys.argv[1]), sys.argv[2]
budget = sys.argv[3] if len(sys.argv) > 3 else ''
rnd = random.Random(seed)

nitems = rnd.choice([1, 2, 3])
keys = ['i%d' % (i + 1) for i in range(nitems)]
kinds = ['one', 'two', 'three']
item_kind = {k: rnd.choice(kinds) for k in keys}
depth = rnd.randint(1, 7)
leaf = rnd.choice(['P', 'Q', 'W', 'N', 'QL', 'R'])

head = '''/// P.
package p

/// Kd.
enum Kd { one, two, three }

/// It.
record It {
  /// K.
  k: Kd
}

/// Items.
let items: table It = { %s }

/// P.
type P(e: It) = Int

/// Q.
type Q(e: It) = match e.k { one => Int, two => String, three => [Int] }

/// W.
type W(e: It) = Int(0..50)

/// N.
type N(e: It) = {g in items: Q(g)}

/// R.
type R(e: It, f: It) = match f.k { one => Int, two => Q(e), three => Int }

''' % ', '.join('%s { k: %s }' % (k, item_kind[k]) for k in keys)

def good(fn, kind, bad):
    # a leaf value for fn applied to an item of kind kind; bad: a value that does not fit
    if fn in ('P',):
        return '"x"' if bad else str(rnd.randint(1, 9))
    if fn == 'W':
        return str(rnd.choice([60, 99])) if bad else str(rnd.randint(0, 50))
    if fn in ('Q', 'QL'):
        v = {'one': str(rnd.randint(1, 9)), 'two': '"s%d"' % rnd.randint(0, 9), 'three': '[%d, %d]' % (rnd.randint(0, 9), rnd.randint(0, 9))}[kind]
        if bad:
            v = {'one': '"bad"', 'two': '7', 'three': '"bad"'}[kind]
        return v
    return '1'

def leaf_type(b):
    if leaf == 'N':
        return 'N(%s)' % b
    if leaf == 'QL':
        return '[Q(%s)]' % b
    if leaf == 'R':
        return '{f in items: R(%s, f)}' % b
    return '%s(%s)' % (leaf, b)

def leaf_value(bad_key):
    parts = []
    for k in keys:
        bad = (k == bad_key)
        if leaf == 'N':
            inner = ', '.join('%s: %s' % (g, good('Q', item_kind[g], bad and g == keys[-1])) for g in keys)
            parts.append('%s: { %s }' % (k, inner))
        elif leaf == 'QL':
            parts.append('%s: [%s, %s]' % (k, good('Q', item_kind[k], False), good('Q', item_kind[k], bad)))
        elif leaf == 'R':
            inner = []
            for f in keys:
                fk = item_kind[f]
                if fk == 'two':
                    # R(e, f) = Q(e): the value fits e's kind; a shared value fits only some e
                    inner.append('%s: %s' % (f, good('Q', rnd.choice(kinds), False)))
                else:
                    inner.append('%s: %s' % (f, '"no"' if bad else '3'))
            parts.append('%s: { %s }' % (k, ', '.join(inner)))
        else:
            parts.append('%s: %s' % (k, good(leaf, item_kind[k], bad)))
    return '{ %s }' % ', '.join(parts)

types = ['{e0 in items: %s}' % leaf_type('e0')]
for i in range(1, depth + 1):
    types.append('{e%d in items: %s}' % (i, types[i - 1]))

body = []
# m0 and an alternative m0b, which may hold an invalid entry
bad_key = rnd.choice(keys + [None, None])
body.append('local let m0: %s = %s' % (types[0], leaf_value(None)))
body.append('local let m0b: %s = %s' % (types[0], leaf_value(bad_key)))
for i in range(1, depth + 1):
    vals = []
    for k in keys:
        r = rnd.random()
        if r < 0.7:
            vals.append('%s: m%d' % (k, i - 1))
        elif r < 0.85:
            vals.append('%s: m%db' % (k, i - 1))
        elif r < 0.95 and i >= 2:
            vals.append('%s: { %s }' % (k, ', '.join('%s: m%d' % (k2, i - 2) for k2 in keys)))
        else:
            vals.append('%s: m%d' % (k, i - 1))
    body.append('local let m%d: %s = { %s }' % (i, types[i], ', '.join(vals)))
    body.append('local let m%db: %s = { %s }' % (i, types[i], ', '.join('%s: m%d' % (k, i - 1) for k in keys)))

tail = ['', '/// Full.', 'let full: %s = m%d' % (types[depth], depth)]
if rnd.random() < 0.5:
    # a record holding the chain twice, and a list of two chains
    tail += ['', '/// Holder.', 'record Holder {', '  /// A.', '  a: %s' % types[depth], '  /// B.', '  b: %s' % types[depth], '  /// L.', '  l: [%s] = []' % types[depth], '}',
             '', '/// Held.', 'let held: Holder = { a: m%d, b: m%db, l: [m%d, m%d] }' % (depth, depth, depth, depth)]
if rnd.random() < 0.3:
    tail += ['', '/// Pairs.', 'let pairs: [%s] = [m%d, m%db, m%d]' % (types[depth], depth, depth, depth)]

os.makedirs(os.path.join(out, 'p'), exist_ok=True)
with open(os.path.join(out, 'p', 'p.canon'), 'w') as f:
    f.write(head + '\n'.join(body) + '\n' + '\n'.join(tail) + '\n')
with open(os.path.join(out, 'project.canon'), 'w') as f:
    if budget:
        f.write('project t {\n  canon: "0.2"\n  budget: %s\n}\n' % budget)
    else:
        f.write('project t {\n  canon: "0.2"\n}\n')
