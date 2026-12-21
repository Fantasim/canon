package build

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/jsonsrc"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/wire"
)

// place finds collisions, keeps what a plain or --only-root build writes (DECISIONS 343), drops the outputs under an absent optional root, refuses an output through a symbolic link (E8027), then finds files an output may not overwrite (CODEGEN.md §2.4, API.md B2); the legacy text manifests the build deletes come last (CODEGEN.md §2.9).
func (r *run) place(outputs []*output, opt BuildOptions) ([]*output, error) {
	outputs = r.skipAbsent(r.makeRoot(consumers(r.collisions(outputs), opt.OnlyRoot), opt.OnlyRoot), opt.Check)
	if linked, err := r.throughLinks(outputs); linked || err != nil { // E8027: nothing written (DECISIONS 342)
		return outputs, err
	}
	own, err := r.owners(outputs)
	if err != nil {
		return nil, err
	}
	if linked, err := r.throughLinks(own.gone); linked || err != nil {
		return outputs, err
	}
	if err := r.dirSpellings(outputs, opt.OnlyRoot); err != nil { // DECISIONS 377
		return nil, err
	}
	for _, o := range outputs {
		if o.remove {
			continue
		}
		old, err := r.p.fs.ReadFile(o.Abs)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			o.Status = StatusWritten
			continue
		case err != nil:
			return nil, DisplayError(o.Path, err)
		}
		o.old, o.existed = old, true
		if err := r.spelling(o); err != nil {
			return nil, err
		}
		if err := r.judge(o, opt.Adopt, own); err != nil {
			return nil, err
		}
	}
	return append(outputs, own.gone...), nil
}

// judge sets an existing output's status: unchanged, canon's to overwrite, adopted, or E8001; ownership is read only when the content differs or the file is to respell (CODEGEN.md §2.4, §2.9). A file to respell, or below a renamed directory, is written, whatever its bytes (DECISIONS 357, 377).
func (r *run) judge(o *output, adopt []string, own *ownership) error {
	if o.respell == "" && bytes.Equal(o.old, o.Content) {
		o.Status = StatusUnchanged
		if r.renamedAbove(o.Abs) {
			o.Status = StatusWritten
		}
		return nil
	}
	owned, err := own.owned(o, o.old)
	switch {
	case err != nil:
		return err
	case owned:
		o.Status = StatusWritten
	case adoptable(o, adopt):
		o.Status = StatusAdopted
	default:
		o.respell = "" // DECISIONS 377: renamed only where the build may overwrite it
		diag.E8001.At(o.at, o.Path).Report(r.bags[o.Package])
	}
	return nil
}

// reserved are the canon.lock and canon.outputs paths of every package directory, by lower-cased file, each with its display path: no output may be written there (CODEGEN.md §2.9).
func (r *run) reserved() map[string]string {
	out := map[string]string{}
	for _, lock := range lockPaths(r.s.names) {
		for _, rel := range []string{lock, path.Join(path.Dir(lock), outputsName)} {
			out[strings.ToLower(project.Join(r.p.dir, rel))] = rel
		}
	}
	return out
}

// collisions drops the clashes of outputs, reporting each E8152 stage E did not report already (WIRE.md §8.1, DECISIONS 355).
func (r *run) collisions(outputs []*output) []*output {
	kept, found := r.clashes(outputs)
	for _, c := range found {
		if !r.writes().collided[c.key] {
			c.b.Report(r.bags[c.pkg])
		}
	}
	return kept
}

// adoptable reports an output the build may take over: a C++ header or a file of a text emit but its canon.outputs, listed (CODEGEN.md §2.4, §2.9).
func adoptable(o *output, adopt []string) bool {
	return (o.Target == ir.TargetCpp && path.Ext(o.Path) == headerExt || o.Target == ir.TargetText && !o.listing) && slices.Contains(adopt, o.Path)
}

// runtimeFile reports a runtime helper file, which several emits write alike (CODEGEN.md §2.3).
func runtimeFile(abs string) bool {
	return slices.ContainsFunc(runtimeFiles[:], func(name string) bool { return strings.HasSuffix(abs, pathSep+name) })
}

// marked reports a file canon generated (CODEGEN.md §2.4, VIEWMODEL.md V1).
func marked(o Output, content []byte) bool {
	switch {
	case o.Target == ir.TargetView:
		return jsonMarked(content, viewMarker)
	case o.Target == ir.TargetBash || o.Target == ir.TargetEnv:
		return firstLineMatches(content, textMarker) // SH-05: the # form
	case path.Ext(o.Abs) == ir.JSONExt:
		return jsonMarked(content, wire.SchemaPattern)
	case path.Ext(o.Abs) == types.BinaryDataExt:
		_, ok := binwire.Marker(content)
		return ok
	}
	return firstLineMatches(content, codeMarker)
}

// firstLineMatches reports content whose first line, a final `\r` aside, matches marker (CODEGEN.md §2.4, §2.9).
func firstLineMatches(content []byte, marker *regexp.Regexp) bool {
	return marker.Match(firstLine(content))
}

// firstLineIs reports content whose first line, a final `\r` aside, is line.
func firstLineIs(content []byte, line string) bool {
	return string(firstLine(content)) == line
}

// firstLine is content's first line, without its `\n` and a final `\r`.
func firstLine(content []byte) []byte {
	line, _, _ := bytes.Cut(content, []byte(lineEnd))
	return bytes.TrimSuffix(line, []byte(carriageReturn))
}

// jsonMarked reports a JSON object whose first member is a canon $schema (WIRE.md §8.4).
func jsonMarked(content []byte, schema *regexp.Regexp) bool {
	_, ok := jsonSchema(content, schema)
	return ok
}

// jsonSchema is the $schema of a JSON object whose first member is one schema matches.
func jsonSchema(content []byte, schema *regexp.Regexp) (string, bool) {
	content = bytes.TrimPrefix(content, []byte(jsonsrc.UTF8BOM))
	if !json.Valid(content) {
		return "", false
	}
	dec := json.NewDecoder(bytes.NewReader(content))
	var got string
	want := []func(json.Token) bool{
		func(t json.Token) bool { return t == json.Delim(objectOpen) },
		func(t json.Token) bool { return t == wire.KeySchema },
		func(t json.Token) bool { got, _ = t.(string); return schema.MatchString(got) },
	}
	for _, ok := range want {
		t, err := dec.Token()
		if err != nil || !ok(t) {
			return "", false
		}
	}
	return got, true
}
