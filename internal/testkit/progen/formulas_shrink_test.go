package progen_test

import (
	"bytes"
	"cmp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// fcase is a failing program being reduced: its packages, the fns written (nil: all) and the
// units kept, judged on one target.
type fcase struct {
	pkgs  []*fpkg
	only  map[int]bool
	keep  []bool
	tg    []ftarget
	plant func(string, []byte) []byte
	tries int // ddmin's budget; 0 is formulaShrinkTries
}

func (c fcase) files() *progen.Project { return formulaFiles(c.pkgs, c.only, c.keep) }

// fails tells whether the case still fails as key says: its kind, target and shape.
func (c fcase) fails(key string) bool {
	heartbeat()
	return judgeFormulas(c.files(), c.tg, c.plant).has(key)
}

// shrinkFormula reduces a failing batch (DECISIONS 546 (D-FUZZFORMULAS)): to the first package
// that fails alone, then to the first fn that fails with its callees, then by ddmin over that
// fn's units (progen.Shrink, formulaShrinkTries). A failure only the whole batch shows stays whole.
func shrinkFormula(c fcase, key string) fcase {
	if len(c.pkgs) > 1 {
		for _, p := range c.pkgs {
			if one := (fcase{pkgs: []*fpkg{p}, tg: c.tg, plant: c.plant, tries: c.tries}); one.fails(key) {
				return shrinkFormula(one, key)
			}
		}
		return c
	}
	p := c.pkgs[0]
	c.keep = p.all()
	findings := strings.HasPrefix(key, kindFormulaFindings+" ")
	for i := range p.fns {
		if findings {
			break // a finding may come from a call no fn's closure holds (E9008, a test that stops)
		}
		if one := (fcase{pkgs: c.pkgs, only: closure(p, i), keep: c.keep, tg: c.tg, plant: c.plant}); one.fails(key) {
			c.only = one.only
			break
		}
	}
	ids := p.unitsOf(c.only, !findings)
	kept := progen.Shrink(len(ids), make([]bool, len(ids)), func(keep []bool) bool {
		trial := c
		trial.keep = p.mask(ids, keep)
		return trial.fails(key)
	}, cmp.Or(c.tries, formulaShrinkTries))
	c.keep = p.mask(ids, kept)
	return c
}

// closure is fn i and every fn it calls, transitively.
func closure(p *fpkg, i int) map[int]bool {
	only := map[int]bool{}
	todo := []int{i}
	for len(todo) > 0 {
		k := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if !only[k] {
			only[k] = true
			todo = append(todo, p.fns[k].callees...)
		}
	}
	return only
}

// unitsOf are the units of the fns only names (all when nil), and with calls those of their test
// calls and the fns themselves.
func (p *fpkg) unitsOf(only map[int]bool, calls bool) []int {
	var ids []int
	for k, f := range p.fns {
		if only != nil && !only[k] {
			continue
		}
		eachStmt(stmtsOf(f), func(s fstmt) {
			if s.unit >= 0 {
				ids = append(ids, s.unit)
			}
			for _, n := range s.nodes() {
				ids = n.units(ids)
			}
		})
	}
	for _, c := range p.calls {
		if calls && (only == nil || only[c.fn]) {
			ids = append(ids, c.unit)
		}
	}
	for k := range p.fns {
		if calls && (only == nil || only[k]) {
			ids = append(ids, p.fnUnits[k])
		}
	}
	return append(ids, p.declUnits...)
}

// units appends the units of n's tree, n's first.
func (n *fnode) units(ids []int) []int {
	if n == nil {
		return ids
	}
	if n.unit >= 0 {
		ids = append(ids, n.unit)
	}
	for _, k := range n.kids {
		ids = k.units(ids)
	}
	return ids
}

// mask is the keep mask of every unit of p, the units ids name kept as keep says.
func (p *fpkg) mask(ids []int, keep []bool) []bool {
	all := p.all()
	for i, id := range ids {
		all[id] = keep[i]
	}
	return all
}

// formulaSig is a failure's signature: its key, then the operations its shrunk program holds
// (DECISIONS 546 (D-FUZZFORMULAS): target, operation shapes).
func formulaSig(key string, files *progen.Project) string {
	ops := map[string]bool{}
	for _, name := range files.Names() {
		if !strings.HasSuffix(name, canonExt) || name == projectFile {
			continue
		}
		src, _ := files.Get(name)
		f := parse(name, src)
		if f == nil {
			continue
		}
		for i, tok := range f.Tokens {
			text := string(src[tok.Start:tok.End])
			if strings.HasPrefix(text, `"`) && strings.HasSuffix(text, "{") {
				text = tagTemplate
			}
			called := i+1 < len(f.Tokens) && bytes.HasPrefix(src[min(int(f.Tokens[i+1].Start), len(src)):], []byte("("))
			if slices.Contains(opWords, text) || called && slices.Contains(callWords, text) {
				ops[text] = true
			}
		}
	}
	list := make([]string, 0, len(ops))
	for op := range ops { //canon:unordered sorted below
		list = append(list, op)
	}
	slices.Sort(list)
	return key + " " + sigOps + " " + strings.Join(list, " ")
}

// formulaArchive is a shrunk case as a counterexample; one package's case is that package's.
func formulaArchive(c fcase, v fverdict) *progen.Counterexample {
	arch := &progen.Counterexample{Suite: suiteFormulas, Name: propFormulas, Case: c.pkgs[0].num, Seed: c.pkgs[0].seed, Sig: v.Sig, Want: propFormulas, Note: v.Text, Files: c.files()}
	for _, p := range c.pkgs {
		arch.Packages = append(arch.Packages, p.name)
	}
	return arch
}

// finalVerdict judges a shrunk case again and signs its failure with key and its operations;
// Kind "" when key no longer fails.
func finalVerdict(c fcase, key string) fverdict {
	files := c.files()
	v := judgeFormulas(files, c.tg, c.plant)
	if !v.has(key) {
		return fverdict{}
	}
	v.Sig = formulaSig(key, files)
	return v
}

// replayFormulas re-runs a kept archive on the target its signature names (TestReplayChild),
// signed with the archived failure's key when it still fails so.
func replayFormulas(c *progen.Counterexample, targets []ftarget) verdict {
	v := judgeFormulas(c.Files, targetNamed(targets, c.Sig), nil)
	if v.Kind == "" {
		return v.verdict
	}
	v.Sig = formulaSig(v.keys[0], c.Files)
	for _, k := range v.keys {
		if sig := formulaSig(k, c.Files); sigKey(sig) == sigKey(c.Sig) {
			v.Sig = sig
		}
	}
	return v.verdict
}
