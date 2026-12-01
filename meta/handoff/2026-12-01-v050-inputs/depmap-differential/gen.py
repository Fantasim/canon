import sys
d = int(sys.argv[1])
s = "/// P.\npackage p\n\n/// It.\nrecord It {\n  /// N.\n  n: Int\n}\n\n/// Items.\nlet items: table It = {\n  i1 { n: 1 }\n  i2 { n: 2 }\n}\n\n"
s += "/// P.\ntype P(e: ref items) = Int\n\n"
def T(i):
    if i == 0:
        return "P(e0)"
    return "{e%d in items: %s}" % (i, T(i - 1)) if False else None
# m0 : {e0 in items: P(e0)} ; m_i : {e_i in items: <type of m_{i-1}>}
types = ["{e0 in items: P(e0)}"]
for i in range(1, d + 1):
    types.append("{e%d in items: %s}" % (i, types[i - 1]))
s += "local let m0: %s = { i1: 1, i2: 2 }\n" % types[0]
for i in range(1, d + 1):
    s += "local let m%d: %s = { i1: m%d, i2: m%d }\n" % (i, types[i], i - 1, i - 1)
s += "\n/// Full.\nlet full: %s = m%d\n" % (types[d], d)
open("p/p.canon", "w").write(s)
