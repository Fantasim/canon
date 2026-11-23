package ir

import (
	"slices"
	"strings"
)

// KeyHelperName is the private helper every target writes for one distinct key read, its value, path and form: keyAt, keyGet or keyHas, then the value and each field of the path, `_`-joined (`keyGet_rates_scale_factor`), spelled alike in Go, C++ and TypeScript (CODEGEN.md §5.10; DECISIONS 531 (D-KEYREAD)).
func KeyHelperName(n *KeyRead) string {
	parts := []string{keyHelperPrefixes[n.Form], n.Value.Name}
	for _, f := range n.Path {
		parts = append(parts, f.Name)
	}
	return strings.Join(parts, underscore)
}

// KeyHelpers are the distinct key reads of p's translated fns, one per value, path and form, in the order first met: package fns, then each class's methods, in declaration order; two of them may share a KeyHelperName, which the plans report (E8005).
func KeyHelpers(p *Package) []*KeyRead {
	var out []*KeyRead
	for _, fn := range translatedFns(p) {
		Inspect(fn.Body, func(n PExpr) bool {
			if k, isKey := n.(*KeyRead); isKey && !slices.ContainsFunc(out, k.sameHelper) {
				out = append(out, k)
			}
			return true
		})
	}
	return out
}

// sameHelper reports a key read of the same value, path and form as n, which shares its helper.
func (n *KeyRead) sameHelper(o *KeyRead) bool {
	return n.Value == o.Value && n.Form == o.Form && slices.Equal(n.Path, o.Path)
}

// keyOrigin is how an E8005 names the helper of k: its value, then its path, qualified by the package (`a.rates.x.y`), so two reads naming one helper are told apart.
func keyOrigin(pkg string, k *KeyRead) string {
	parts := []string{pkg, k.Value.Name}
	for _, f := range k.Path {
		parts = append(parts, f.Name)
	}
	return strings.Join(parts, qnameSep)
}

// keyHelperReads are the key reads whose helpers a go emit writes: a baked one's; data and types modes hold none (E8013, E8014).
func (pl *GoNamePlan) keyHelperReads() []*KeyRead {
	if pl.e.Mode != ModeBaked {
		return nil
	}
	return KeyHelpers(pl.p)
}

// declareKeyHelpers reserves, at package level, the helper of each key read a baked go emit writes, a name built on Canon names (E8005 `derived`); a local or parameter spelled like one is escaped (packageNames).
func (pl *GoNamePlan) declareKeyHelpers(top *nameScope) {
	for _, k := range pl.keyHelperReads() {
		pl.declareOwn(top, KeyHelperName(k), keyOrigin(pl.p.Name, k), k.Value)
	}
}

// declareKeyHelpers reserves, in detail, the helper of each key read a baked cpp emit writes, which no other package of the namespace may declare there.
func (pl *CppNamePlan) declareKeyHelpers(sc *nameScope) {
	for _, k := range KeyHelpers(pl.p) {
		name := KeyHelperName(k)
		pl.noteDeclared(sc, name, foreignNote{derived: true}, func() { pl.shareInner(sc, name, keyOrigin(pl.p.Name, k), k.Value) })
	}
}

// declareKeyHelpers reserves, in the module, the helper of each key read a baked or embedded ts emit writes, a name built on Canon names.
func (pl *tsNamePlan) declareKeyHelpers(mod *nameScope) {
	if pl.e.Mode != ModeBaked && pl.e.Mode != ModeEmbedded {
		return
	}
	for _, k := range KeyHelpers(pl.p) {
		name := KeyHelperName(k)
		pl.noteDeclared(mod, name, foreignNote{derived: true}, func() { pl.declare(mod, name, keyOrigin(pl.p.Name, k), k.Value) })
	}
}

// keyedInputs is keyInputs over a translated fn of a baked or embedded ts emit, its inputs spelled as gen/ts declares them.
func (pl *tsNamePlan) keyedInputs(origin string, fn *ExportFn) {
	if fn.Kind == FnTranslated && (pl.e.Mode == ModeBaked || pl.e.Mode == ModeEmbedded) {
		pl.keyInputs(origin, fn, tsEscape)
	}
}

// keyInputs is E8005 `derived` at a translated fn's read or parameter spelled, as spell writes it, like the helper of a key read of its body: cpp and ts keep an input's Canon name, which would hide the helper the body calls (DECISIONS 442, 531 (D-KEYREAD)); go escapes it instead (packageNames).
func (n *namer) keyInputs(origin string, fn *ExportFn, spell func(string) string) {
	sc := &nameScope{what: origin + goParamsSuffix, names: map[string]string{}}
	Inspect(fn.Body, func(x PExpr) bool {
		if k, isKey := x.(*KeyRead); isKey {
			name := KeyHelperName(k)
			n.noteDeclared(sc, name, foreignNote{derived: true}, func() { n.declareOnce(sc, name, keyOrigin(n.self, k), k.Value) })
		}
		return true
	})
	for _, r := range fn.Reads {
		n.keyInput(sc, spell(r.Name), origin+qnameSep+r.Name, fn)
	}
	for _, p := range fn.Params {
		n.keyInput(sc, spell(p.Name), origin+qnameSep+p.Name, p)
	}
}

// declareOnce declares name in sc unless sc holds it already for origin.
func (n *namer) declareOnce(sc *nameScope, name, origin string, item any) {
	if sc.names[name] != origin {
		n.declare(sc, name, origin, item)
	}
}

// keyInput declares an input of keyInputs' scope when it is spelled like a helper there, the collision being the finding.
func (n *namer) keyInput(sc *nameScope, name, origin string, item any) {
	if _, helper := sc.names[name]; helper {
		n.noteDeclared(sc, name, foreignNote{derived: true}, func() { n.declare(sc, name, origin, item) })
	}
}
