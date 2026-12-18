# ADR-0028 §16 step 5: classifies every changed line of the pinned canon's outputs against the candidate's, by rule.
# Usage: dryclass.py <diff -r file> [-v]. Runtime files are one class (one text per version, checked by the caller).
# Per file, a removed line and an added line equal but for spacing cancel (MOVED: a member reordered or realigned);
# what is left must match a rule. Prints the classes with counts and every unclassified line's shape. Exit 1 on any.
import re, sys, collections
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from dryshape import hunks, kind, shape
ID = r'[A-Za-z_]\w*'
GO = [
 ('GO-PRESENCE', r'^(' + ID + r'(\.' + ID + r')*\.\w+\[\d+\] \|= \d+ << \d+|\w+ +\[\d+\](uint8|byte)|\w+: +\[\d+\](uint8|byte)\{[^}]*\},?|if \w+ \{|\}|\w+ +bool)$'),
 ('GO-GETTER', r'^(func \(\w+ \*?' + ID + r'\) ' + ID + r'\(\) \(.*, bool\) \{( return .*\})?|return .*, .*(&\(\d+<<\d+\) != 0|\.\w+)|return ' + ID + r'(\.' + ID + r')*)$'),
 ('GO-DECODE', r'^(out\.\w+(, out\.\w+)? = .*|' + ID + r' := ' + ID + r'\{|return ' + ID + r'(\{)?|\w+(\.\w+)*, \w+(\.\w+)* = .*, true)$'),
 ('GO-LITERAL', r'^(' + ID + r'|"[^"]*"): +.*,$'),
 ('GO-TABLE', r'^(-?\d+, )*-?\d+,$'),
 ('GO-CHUNK', r'^build\w+_\d+\(d\)$'),
 ('GO-CODED', r'^var \w+ = \[\.\.\.\]\w+\{[\d, ]*\}$'),
 # §5 coded ids and typed ids: code tables read by index, the id type and its methods.
 ('GO-CODED', r'^((' + ID + r', )*' + ID + r',|("[^"]*", )*"[^"]*",||var \w+ = \[\.\.\.\]\w+\{|var \(|\)|const \w+ = \d+|const flags = "[01]*"|type \w+ (string|struct\{ \w+ \w+ \})|\w+ += \w+\{\d+\}|//.*|"iter"|"errors"|"slices"|"strconv"|"strings"|\*self = v|key := self\.String\(\)|func (\(\w+ \*?\w+\) )?\w+\(.*\) .*\{( return .* \})?|(if |for |return|i(, ok)? :=|v(, ok)? :=|yield\().*)$'),
]
TS = [
 ('TS-ENUM-INDEX', r'^(export const \w+: \(\w+: \w+\) => \w+ \| null = /\*#__PURE__\*/ \w+\(\w+\);|\}|\};||/\*\* A .*|function \w+<K extends string, C extends .*|let \w+: Map<C, K> \| null = null;|return \(\w+\) => \{|if \(\w+ === null\) \{|\w+ = new Map\(\);|for \(const k of .*|return \w+\.get\(\w+\) \?\? null;)$'),
 ('TS-ENUM-SET', r'^(/\*\* .* as a Set, .*|const \w+ = /\*#__PURE__\*/ new WeakMap<.*|const m = \w+\.find\(\(x\) => x === s\);|if \(m === (null|undefined)\) \w+\(\w+, "[^"]*" \+ s\);|return m;|let set = \w+\.get\(\w+\);|if \(set === (null|undefined)\) \{|set = new Set<string>\(\w+\);|\w+\.set\(\w+, set\);|if \(!set\.has\(s\)\) \w+\(\w+, "[^"]*" \+ s\);|return s as T;)$'),
]
RULES = {'go': GO, 'ts': TS}
# The files of the three tables that became coded (§5 "Sovereign impact"): what the other rules leave there is theirs.
CODED_FILES = ('progression.gen.go', 'commonmigrate.gen.go', 'namefx.gen.go')
def main():
    per = collections.defaultdict(lambda: ([], []))
    for f, s, l in hunks(sys.argv[1]):
        if f == 'ONLY': print('UNCLASSIFIED', s[:200]); continue
        per[f][0 if s == '-' else 1].append(l)
    cls = collections.Counter(); unk = collections.Counter(); unkfiles = collections.defaultdict(set)
    for f, (old, new) in per.items():
        k = kind(f)
        if k in ('go-rt', 'cpp-rt'): cls[k.upper() + ' (the runtime text)'] += len(old) + len(new); continue
        norm = lambda l: re.sub(r'\s+', ' ', l.strip())
        co, cn = collections.Counter(map(norm, old)), collections.Counter(map(norm, new))
        both = co & cn; cls['MOVED'] += 2 * sum(both.values())
        for l, n in list((co - both).items()) + list((cn - both).items()):
            if k == 'go' and f.rsplit('/', 1)[-1] in CODED_FILES: cls['GO-CODED-TABLE (cardTitles, streams, styles: §5)'] += n; continue
            for name, pat in RULES.get(k, []):
                if re.match(pat, l): cls[name] += n; break
            else: unk[k + ' ' + shape(l)] += n; unkfiles[k + ' ' + shape(l)].add(f.rsplit('/', 1)[-1])
    for name, n in cls.most_common(): print('%8d %s' % (n, name))
    print('%8d UNCLASSIFIED in %d shapes' % (sum(unk.values()), len(unk)))
    for sh, n in unk.most_common(70 if '-v' in sys.argv else 25): print('  %6d %s   [%s]' % (n, sh, ','.join(sorted(unkfiles[sh]))[:60]))
    sys.exit(1 if unk else 0)
main()
