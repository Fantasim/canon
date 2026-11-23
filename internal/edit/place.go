package edit

import (
	"context"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/format"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/jsonsrc"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// newEntryFile adds rec, with key, to a collection whose entries live in files (API.md N1): a
// new file placed by the let's @files template (N2, N3) or by N4, holding what N5 says.
func (x *opCtx) newEntryFile(rec *value.Record, key value.Value) error {
	let, ok := x.res.root.obj.Decl().(*syntax.LetDecl)
	if !ok || len(x.res.Steps) > 0 {
		return &NotEditableError{Reason: ReasonOrder}
	}
	load, isLoad := syntax.Unparen(let.Value).(*syntax.LoadExpr)
	display, err := x.entryPath(let, load, rec, key)
	if err != nil {
		return err
	}
	if isLoad {
		if err := readBack(x.res.root, load, display, key); err != nil {
			return err // its Remove, the Undo, would find no such element (DECISIONS 583)
		}
	}
	if err := x.a.free(display); err != nil {
		return err
	}
	var content []byte
	if isLoad {
		content, err = x.jsonEntryFile(load, rec)
	} else {
		content, err = x.canonEntryFile(let, rec, key)
	}
	if err != nil {
		return err
	}
	x.w.creates = append(x.w.creates, newFile{display: display, content: content})
	x.w.own(display, x.res.root.pkg.Path)
	return nil
}

// entryPath is the display path of a new entry's file: the @files template expanded in the
// package directory (N2, N3), else <package dir>/<value name>/<key>.canon or the load.dir
// glob's directory (N4).
func (x *opCtx) entryPath(let *syntax.LetDecl, load *syntax.LoadExpr, rec *value.Record, key value.Value) (string, error) {
	dir := packageDir(x.res.root.pkg)
	if tpl, ok := filesTemplate(let); ok {
		rel, err := x.expand(tpl, rec, key)
		if err != nil {
			return "", err
		}
		return path.Join(dir, rel), nil
	}
	keyText, err := templateText(key)
	if err != nil {
		return "", err
	}
	if load == nil {
		return path.Join(dir, x.res.root.obj.Name(), keyText+project.SourceExt), nil
	}
	return globPlace(x.res.root.obj.File(), load, keyText, keyedList(present(x.res.root.obj.Type())))
}

// Placer says where the `@files` template of a let places an entry that is already declared (API.md N2, N3, §5.7 L7).
type Placer struct{ a *applier }

// NewPlacer is a Placer that computes a field a template reads and an entry leaves out through host.
func (s *Snapshot) NewPlacer(ctx context.Context, host wire.Host) *Placer {
	return &Placer{a: &applier{ctx: ctx, snap: s, host: host}}
}

// Path is the display path the template of let, a let of pkg, gives rec, one of its entries: the template
// expanded with rec's key and fields in pkg's directory. It fails when let has no template this reads, and with
// ErrBadValue when rec cannot fill it (N2).
func (p *Placer) Path(pkg *check.Package, let *syntax.LetDecl, rec *value.Record) (string, error) {
	tpl, ok := filesTemplate(let)
	if !ok || rec.Ident == nil || rec.Ident.Coll == nil {
		return "", errTemplate
	}
	rel, err := (&opCtx{a: p.a}).expand(tpl, rec, entryKeyValue(rec))
	if err != nil {
		return "", err
	}
	return path.Join(packageDir(pkg), rel), nil
}

// entryKeyValue is the key of an entry as a template reads it: a keyed list's key field, else the entry's key.
func entryKeyValue(rec *value.Record) value.Value {
	if by := rec.Ident.Coll.KeyedBy; by != nil && by.Index < len(rec.Fields) && rec.Fields[by.Index] != nil {
		return rec.Fields[by.Index]
	}
	return keyValue(rec.Ident.Key)
}

// keyValue is an entry's key as a template reads it: an Int or a String.
func keyValue(k value.Key) value.Value {
	if k.IsInt {
		return &value.Int{V: k.I}
	}
	return &value.Str{V: k.S}
}

// packageDir is the display path of a package's directory: its name, '/'-separated.
func packageDir(pkg *check.Package) string {
	return strings.ReplaceAll(pkg.Path, string(fieldMark), pathSep)
}

// filesTemplate is the let's @files template.
func filesTemplate(d *syntax.LetDecl) (string, bool) {
	for _, a := range d.Annotations {
		if a.Name == nil || a.Name.Name != syntax.AnnFiles || len(a.Args) == 0 {
			continue
		}
		if s, ok := a.Args[0].Value.(*syntax.StringLit); ok {
			return templateOf(s)
		}
	}
	return "", false
}

// templateOf is a template string as written: its text, each `{f.g}` a name or a field path
// (GRAMMAR.md @files); false for any other interpolation.
func templateOf(s *syntax.StringLit) (string, bool) {
	var b strings.Builder
	for _, p := range s.Parts {
		if p.Interp == nil {
			b.WriteString(p.Text)
			continue
		}
		name, ok := namePath(p.Interp.X)
		if !ok || p.Interp.Spec != nil {
			return "", false
		}
		b.WriteString(string(tplOpen) + name + string(tplClose))
	}
	return b.String(), true
}

// namePath is `a.b.c` written as names and selectors.
func namePath(e syntax.Expr) (string, bool) {
	switch x := e.(type) {
	case *syntax.IdentExpr:
		return x.Name, true
	case *syntax.SelectorExpr:
		head, ok := namePath(x.X)
		return head + string(fieldMark) + x.Name.Name, ok
	}
	return "", false
}

// expand fills a template's `{id}` with key, `{f}` and `{f.g}` from the new entry (API.md N2): a
// value only the template writes is judged, so a key no `{id}` names is never refused.
func (x *opCtx) expand(tpl string, rec *value.Record, key value.Value) (string, error) {
	var b strings.Builder
	for {
		open := strings.IndexByte(tpl, tplOpen)
		if open < 0 {
			b.WriteString(tpl)
			return b.String(), nil
		}
		end := strings.IndexByte(tpl[open:], tplClose)
		if end < 0 {
			return "", errTemplate
		}
		v, err := x.segmentValue(rec, tpl[open+1:open+end], key)
		if err != nil {
			return "", err
		}
		text, err := templateText(v)
		if err != nil {
			return "", err
		}
		b.WriteString(tpl[:open] + text)
		tpl = tpl[open+end+1:]
	}
}

// segmentValue is the value a template's segment name writes: the key for `{id}`, else rec's field.
func (x *opCtx) segmentValue(rec *value.Record, name string, key value.Value) (value.Value, error) {
	if name == pseudoID {
		return key, nil
	}
	return x.templateField(rec, strings.Split(name, string(fieldMark)))
}

// templateField is the value at a template's field path through records and the current case
// of variants, a field left out taking its default.
func (x *opCtx) templateField(rec *value.Record, names []string) (value.Value, error) {
	var cur value.Value = rec
	for _, name := range names {
		r, ok := cur.(*value.Record)
		if !ok {
			return nil, &ValueError{Expected: pathSegment, Got: name, Detail: errTemplate.Error()}
		}
		i := fieldIndex(fieldsOf(r.T), name)
		if i < 0 {
			return nil, errTemplate
		}
		cur = r.Fields[i]
		if cur == nil {
			cur, _ = x.a.defaultOf(r, i)
		}
	}
	return cur, nil
}

// templateText is a value written in a path (API.md N2): a member's or a case's wire name, a
// ref's key, an integer, a Bool, a String; none, a text a path cannot hold, and one starting with
// "." (a hidden file the scan skips, log-2026-09-29 U4c final) are ErrBadValue.
func templateText(v value.Value) (string, error) {
	var text string
	switch x := v.(type) {
	case *value.Member:
		text = x.Enum.Members[x.Index].Wire
	case *value.Record:
		c, ok := x.T.Base().(*types.CaseType)
		if !ok {
			return "", badTemplate(v)
		}
		text = c.Wire
	case *value.Ref:
		text = x.Key.Text()
	case *value.Int:
		text = strconv.FormatInt(x.V, decimalBase)
	case *value.Bool, *value.Str:
		text = x.CanonText()
	default:
		return "", badTemplate(v)
	}
	if text == "" || strings.HasPrefix(text, dotSeg) || strings.ContainsFunc(text, badPathRune) {
		return "", badTemplate(v)
	}
	return text, nil
}

func badPathRune(r rune) bool {
	return r == '/' || r == '\\' || unicode.IsControl(r)
}

// badTemplate is the ValueError of a value no path can hold (API.md N2).
func badTemplate(v value.Value) error {
	got := noneWord
	if v != nil {
		got = v.CanonText()
	}
	return &ValueError{Expected: pathSegment, Got: got, Detail: errTemplate.Error()}
}

// globPlace is where a new load.dir element goes without @files (API.md N4): <key>.json in the glob's
// directory, when only its last segment has a wildcard and matches it; else `order` (W5's way out where
// @files places it), or `format` for a last segment whose extension is no `.json` (foreignExt, 7.2).
func globPlace(f *syntax.File, load *syntax.LoadExpr, key string, keyed bool) (string, error) {
	dir, last, ok := globDir(load)
	name := key + ir.JSONExt
	switch {
	case foreignExt(last):
		return "", &NotEditableError{Reason: ReasonFormat}
	case !ok:
		return "", unplacedErr()
	}
	if match, err := path.Match(last, name); err != nil || !match {
		return "", unmatched(keyed)
	}
	if strings.HasPrefix(dir, string(rootMark)) {
		return path.Join(dir, name), nil
	}
	return path.Join(path.Dir(f.Src.Path), dir, name), nil
}

// foreignExt reports a glob's last segment whose extension is literal and no `.json`: every file
// it matches is a JSON source not named `.json`, which no edit writes (API.md 7.2 format).
func foreignExt(last string) bool {
	ext := path.Ext(last)
	return ext != "" && ext != ir.JSONExt && !strings.ContainsAny(ext, globMagic)
}

// loadPattern is the literal pattern of a load.dir.
func loadPattern(x *syntax.LoadExpr) (string, bool) {
	if len(x.Args) == 0 || x.Args[0].Name != nil {
		return "", false
	}
	s, ok := x.Args[0].Value.(*syntax.StringLit)
	if !ok {
		return "", false
	}
	return constString(s)
}

// canonEntryFile is a new entry file (API.md N5): the package line, a blank line, and
// `entry <value>.<key> { … }` printed canonically; a keyed list's body leaves its key out.
func (x *opCtx) canonEntryFile(let *syntax.LetDecl, rec *value.Record, key value.Value) ([]byte, error) {
	keyText, err := entryKeyText(key)
	if err != nil {
		return nil, err
	}
	body := rec
	if lt, ok := baseOf(present(x.res.root.obj.Type())).(*types.ListType); ok && lt.KeyedBy != nil {
		body = withField(rec, lt.KeyedBy.Index, nil)
	}
	text, err := x.newFileText(let.Name.Name+string(fieldMark)+keyText, body)
	if err != nil {
		return nil, err
	}
	src := packageWord + space + x.res.root.pkg.Path + blankLine + entryWord + space + text + newline
	return freshFile(x.res.root.pkg.Path, src)
}

// entryKeyText is a key as an entry declaration writes it: a word or an integer.
func entryKeyText(key value.Value) (string, error) {
	text, err := templateText(key)
	if _, perr := strconv.ParseUint(text, decimalBase, int64Bits); err != nil || !isWord(text) && perr != nil {
		return "", badTemplate(key)
	}
	return text, nil
}

// freshFile is src parsed, its kind read from its header, and printed as a new file (FORMATTER.md §13 step 7).
func freshFile(pkg, src string) ([]byte, error) {
	var fs source.FileSet
	f, err := fs.Add(pkg+project.SourceExt, pkg+project.SourceExt, []byte(src))
	if err != nil {
		return nil, err
	}
	bag := diag.NewBag(&fs, pkg)
	tree := syntax.Parse(f, syntax.FileSource, bag)
	if bag.Summary().Errors > 0 {
		return nil, errUnprinted
	}
	return format.Fresh(tree)
}

// jsonEntryFile is a new JSON element file: its wire form in canonical source layout, nested at
// the `at:` path of the load.dir reading it so that load reads it back (N5; DECISIONS 562).
func (x *opCtx) jsonEntryFile(load *syntax.LoadExpr, rec *value.Record) ([]byte, error) {
	n, err := x.a.entryNode(rec)
	if err != nil {
		return nil, err
	}
	if n, err = nestedAt(load, n); err != nil {
		return nil, err
	}
	return jsonsrc.Format(n), nil
}
