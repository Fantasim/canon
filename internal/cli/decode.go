package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/project"
)

// runDecode is `canon decode <file> [packages…]` (CLI.md §3.20): on success the document bytes only, else the error findings and the summary.
func runDecode(inv *invocation) int {
	return inv.decodeOn(nil)
}

// decodeOn is runDecode reading through fsys, the OS's when nil.
func (inv *invocation) decodeOn(fsys canon.FS) int {
	if len(inv.args) == 0 {
		return inv.fail(fmt.Errorf(fmtArgs, cmdDecode, errBadDecode))
	}
	if len(inv.opt.layers) > 0 {
		return inv.fail(fmt.Errorf(fmtArgs, endOfFlags+flagLayer, errLayerDecode))
	}
	p, err := inv.openProjectFS(fsys)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = p.Close() }()
	rest := *inv
	rest.args = inv.args[1:]
	selectors := rest.selectors(p.Root())
	file, err := inv.decodeFile(p, fsys, inv.args[0])
	if err != nil {
		return inv.fail(err)
	}
	res, err := p.Decode(inv.ctx, file, canon.DecodeOptions{Packages: selectors})
	if errors.Is(err, canon.ErrUnknownPackage) {
		err = rest.asTyped(p, selectors, err)
	}
	if err != nil {
		return inv.fail(err)
	}
	if res.Check.HasErrors() {
		return inv.decodeFindings(res)
	}
	if err := inv.writeDecoded(res); err != nil {
		return inv.fail(err)
	}
	return exitOK
}

// decodeFile is arg as the API takes it (CLI.md §3.20): a path that names a file from the working directory is that file, as a display path when it lies in the project or under a root, else absolute; any other path is a display path as given.
func (inv *invocation) decodeFile(p *canon.Project, fsys canon.FS, arg string) (string, error) {
	if strings.HasPrefix(arg, rootMarkArg) {
		return arg, nil
	}
	abs := arg
	if !filepath.IsAbs(arg) {
		abs = inv.abs(arg)
	}
	if fsys == nil {
		fsys = build.OS()
	}
	if _, err := fsys.Stat(abs); errors.Is(err, fs.ErrNotExist) && filepath.IsLocal(arg) {
		return arg, nil
	}
	return inv.displayOf(p, filepath.ToSlash(abs))
}

// displayOf is abs as a display path when it is the project directory or lies in it, else `@root/rest` under the longest root that holds it, else abs itself (CLI.md §3.20).
func (inv *invocation) displayOf(p *canon.Project, abs string) (string, error) {
	if rel, ok := under(project.HostPaths().FromAPI(p.Root(), ""), abs); ok {
		return rel, nil
	}
	info, err := p.Info(inv.ctx)
	if err != nil {
		return "", err
	}
	best, bestDir := abs, ""
	for _, r := range info.Roots {
		dir := strings.TrimSuffix(filepath.ToSlash(r.Dir), pathSep)
		rel, ok := under(dir, abs)
		if !ok || len(dir) <= len(bestDir) {
			continue
		}
		best, bestDir = rootMarkArg+r.Name, dir
		if rel != dotSep {
			best += pathSep + rel
		}
	}
	return best, nil
}

// under is abs relative to dir, "." for dir itself; false outside it.
func under(dir, abs string) (string, bool) {
	if abs == dir {
		return dotSep, true
	}
	return strings.CutPrefix(abs, strings.TrimSuffix(dir, pathSep)+pathSep)
}

// decodeFindings prints the error findings, not the warnings, and the summary in check's form (CLI.md §3.20); exit 1.
func (inv *invocation) decodeFindings(res *canon.DecodeResult) int {
	errs := make([]canon.Finding, 0, res.Check.Summary.Errors)
	for _, f := range res.Check.Findings {
		if f.Severity == canon.SeverityError {
			errs = append(errs, f)
		}
	}
	sum := res.Check.Summary
	sum.Warnings = 0
	sum.Truncated = slices.Clone(sum.Truncated)
	for i := range sum.Truncated {
		sum.Truncated[i].Warnings = 0
	}
	if err := inv.writeFindings(errs, sum, res.Check.Duration); err != nil {
		return inv.fail(err)
	}
	return exitErrors
}

// decodeLine is the line canon decode --json prints on success (CLI.md §3.20).
type decodeLine struct {
	Decode struct {
		File     string          `json:"file"`
		Schema   string          `json:"schema"`
		Package  string          `json:"package"`
		Value    string          `json:"value"`
		Document json.RawMessage `json:"document"`
	} `json:"decode"`
}

// writeDecoded prints the document as it is, or in JSON its line with the document compacted.
func (inv *invocation) writeDecoded(res *canon.DecodeResult) error {
	if inv.opt.format != formatJSON {
		return writeText(inv.env.Stdout, string(res.Document))
	}
	var doc bytes.Buffer
	if err := json.Compact(&doc, res.Document); err != nil {
		return fmt.Errorf(fmtWrap, err)
	}
	var line decodeLine
	line.Decode.File, line.Decode.Schema = res.File, res.Schema
	line.Decode.Package, line.Decode.Value = res.Package, res.Value
	line.Decode.Document = doc.Bytes()
	return inv.writeJSONLine(line)
}
