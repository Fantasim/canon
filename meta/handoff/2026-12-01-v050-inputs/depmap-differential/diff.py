# Differential harness: run two canon builds on each case and compare outputs and step counts.
# usage: python3 -I diff.py <base-bin> <new-bin> <workdir> <case>...   (case: a project dir, or a .txtar)
import os, re, shutil, subprocess, sys, json

BASE, NEW, WORK = sys.argv[1], sys.argv[2], sys.argv[3]
CASES = sys.argv[4:]
TIMING = re.compile(r'("ms":)\d+|\(\d+(\.\d+)? ?m?s\)|\b\d+(\.\d+)? ?ms\b')
DEFAULT_PROJECT = 'project t {\n  canon: "0.2"\n}\n'

def txtar_files(path):
    data = open(path, encoding='utf-8', errors='replace').read()
    files, name, buf = {}, None, []
    for line in data.split('\n'):
        m = re.match(r'^-- (.+) --$', line)
        if m:
            if name is not None:
                files[name] = '\n'.join(buf)
            name, buf = m.group(1).strip(), []
        elif name is not None:
            buf.append(line)
    if name is not None:
        files[name] = '\n'.join(buf)
    return files

def materialize(case, dst):
    if os.path.isdir(case):
        shutil.copytree(case, dst, symlinks=False, ignore=shutil.ignore_patterns('.canon', 'testdata-real', 'project.local.canon'))
        flags = []
        if os.path.isdir(os.path.join(dst, '_fixtures')):
            flags = ['--root', 'resource=_fixtures/resource', '--root', 'client=_fixtures/client']
            for r in ('source', 'services', 'sovcommon', 'web', 'parity', 'generated'):
                os.makedirs(os.path.join(dst, '_tmp', r), exist_ok=True)
                flags += ['--root', r + '=_tmp/' + r]
        return flags
    files = txtar_files(case)
    if not any(n.endswith('.canon') for n in files):
        return None
    layers = []
    for n, body in files.items():
        if n == 'layers':
            for l in body.split('\n'):
                if l.strip():
                    layers += ['-layer', l.strip()]
            continue
        if n.startswith('/') or '..' in n.split('/'):
            continue
        p = os.path.join(dst, n)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, 'w') as f:
            f.write(body if body.endswith('\n') or body == '' else body + '\n')
    if not os.path.exists(os.path.join(dst, 'project.canon')):
        with open(os.path.join(dst, 'project.canon'), 'w') as f:
            f.write(DEFAULT_PROJECT)
    return layers

def run(binary, d, args, tag):
    steps = os.path.join(WORK, 'steps-' + tag)
    if os.path.exists(steps):
        os.remove(steps)
    reuse = os.path.join(WORK, 'reuse-' + tag)
    if os.path.exists(reuse):
        os.remove(reuse)
    env = dict(os.environ, CANON_P12_STEPS=steps, CANON_P12_REUSE=reuse, NO_COLOR='1')
    try:
        p = subprocess.run([binary] + args, cwd=d, env=env, capture_output=True, timeout=120)
        out, code = p.stdout + b'\n--stderr--\n' + p.stderr, p.returncode
    except subprocess.TimeoutExpired:
        out, code = b'TIMEOUT', -1
    st = open(steps).read().strip() if os.path.exists(steps) else 'nosteps'
    global LASTREUSE
    LASTREUSE = open(reuse).read().strip() if os.path.exists(reuse) else 'noreuse'
    return TIMING.sub(lambda m: (m.group(1) or '') + 'T', out.decode('utf-8', 'replace')), code, st

def main():
    n = diffs = skipped = reusing = 0
    rows = []
    for i, case in enumerate(CASES):
        db, dn = os.path.join(WORK, 'b'), os.path.join(WORK, 'n')
        for d in (db, dn):
            shutil.rmtree(d, ignore_errors=True)
        if not os.path.isdir(case) or not os.path.exists(os.path.join(case, 'project.canon')):
            os.makedirs(db)
        layers = materialize(case, db)
        if layers is None:
            skipped += 1
            continue
        shutil.copytree(db, dn)
        lflags = layers
        cmds = [['check', '-format', 'json'] + lflags, ['test', '-format', 'json'] + lflags]
        if os.environ.get('P12_ONLYCHECK'):
            cmds = cmds[:1]
        for args in cmds:
            n += 1
            ob, cb, sb = run(BASE, db, args, 'b')
            on, cn, sn = run(NEW, dn, args, 'n')
            same = ob == on and cb == cn and sb == sn
            if not same:
                diffs += 1
                print('DIFF', case, args[0], 'exit', cb, cn, 'steps', sb, sn)
                print('  base:', ob[:600].replace('\n', ' | '))
                print('  new :', on[:600].replace('\n', ' | '))
            rows.append((case, args[0], cb, sb, LASTREUSE))
            if 'reused=0' not in LASTREUSE:
                reusing += 1
    with open(os.path.join(WORK, 'rows.tsv'), 'w') as f:
        for r in rows:
            f.write('\t'.join(map(str, r)) + '\n')
    print('runs', n, 'diffs', diffs, 'skipped', skipped, 'runs-with-reuse', reusing)

main()
