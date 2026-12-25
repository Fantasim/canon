package progen_test

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
)

// binTargets are what a binary suite builds: the readers' four targets, the binary files and their JSON twins.
var binTargets = []ir.Target{ir.TargetGo, ir.TargetCpp, ir.TargetC, ir.TargetTS, ir.TargetBin, ir.TargetJSON}

// bfile is a file emit bin writes: its value, its package, its bytes and its path under the project.
type bfile struct {
	p    *ir.Package
	v    *ir.Value
	data []byte
	path string
}

// bbuilt is a project built for the binary suites: the opened project, its directory, its checked project file,
// its packages, every output by its path under the project, and the files emit bin wrote.
type bbuilt struct {
	open  *build.Project
	dir   string
	proj  *project.Project
	pkgs  []*ir.Package
	out   map[string][]byte
	files []bfile
	// directed holds each value's directed files, a func() ([]bindiff.Case, error) by <package>.<value>.
	directed *sync.Map
}

// writeBinProgs writes the programs' files under a new directory, beside one project file.
func writeBinProgs(progs []*bprog) (string, error) {
	dir, err := os.MkdirTemp("", binTempPattern)
	if err != nil {
		return "", err
	}
	for _, p := range progs {
		for name, src := range p.files { //canon:unordered each file alone
			if err := writeTypedFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(src)); err != nil {
				return dir, err
			}
		}
	}
	return dir, nil
}

// buildBin opens the project at dir, read roots redirected as roots says, and builds selectors (none: every package)
// in check mode, writing nothing; an error finding is an error holding every error finding's code and message.
func buildBin(dir string, roots map[string]string, selectors []string) (*bbuilt, error) {
	return buildTargets(dir, roots, selectors, binTargets)
}

// buildTargets is buildBin for the targets given.
func buildTargets(dir string, roots map[string]string, selectors []string, targets []ir.Target) (*bbuilt, error) {
	ctx := context.Background()
	p, err := build.Open(project.OS(), filepath.ToSlash(dir), build.Options{Roots: roots})
	if err != nil {
		return nil, err
	}
	res, err := p.Build(ctx, build.BuildOptions{Packages: selectors, Targets: targets, Check: true})
	if err != nil {
		return nil, err
	}
	if res.Summary.Errors > 0 {
		return nil, fmt.Errorf("%w: %s", errBinFindings, errorFindings(res.Findings.List))
	}
	a, err := p.Analyze(ctx, selectors)
	if err != nil {
		return nil, err
	}
	proj, err := loadProjectFile(dir)
	if err != nil {
		return nil, err
	}
	b := &bbuilt{open: p, dir: dir, proj: proj, pkgs: a.IR(), out: map[string][]byte{}, directed: &sync.Map{}}
	for _, o := range res.Outputs {
		rel, err := filepath.Rel(dir, o.Abs)
		if err != nil {
			return nil, err
		}
		b.out[filepath.ToSlash(rel)] = o.Content
		if o.Target == ir.TargetBin {
			b.files = append(b.files, b.fileOf(o, filepath.ToSlash(rel)))
		}
	}
	return b, nil
}

// errorFindings are the error findings of list, one `CODE message` a line.
func errorFindings(list []diag.Finding) string {
	var lines []string
	for _, f := range list {
		if f.Severity == diag.Error {
			lines = append(lines, string(f.Code)+" "+f.Message)
		}
	}
	return strings.Join(lines, "\n")
}

// loadProjectFile is the checked project.canon of dir.
func loadProjectFile(dir string) (*project.Project, error) {
	name := filepath.Join(dir, projectFile)
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	set := &source.FileSet{}
	src, err := set.Add(projectFile, filepath.ToSlash(name), data)
	if err != nil {
		return nil, err
	}
	return project.Load(src, diag.NewBag(set, ""))
}

// fileOf is the file of emit bin output o: its package's value named by the file.
func (b *bbuilt) fileOf(o build.Output, rel string) bfile {
	f := bfile{data: o.Content, path: rel, p: b.pkg(o.Package)}
	if f.p != nil {
		name := strings.TrimSuffix(path.Base(rel), types.BinaryDataExt)
		if i := slices.IndexFunc(f.p.Values, func(v *ir.Value) bool { return v.Name == name }); i >= 0 {
			f.v = f.p.Values[i]
		}
	}
	return f
}

// pkg is the package named name, or nil.
func (b *bbuilt) pkg(name string) *ir.Package {
	if i := slices.IndexFunc(b.pkgs, func(p *ir.Package) bool { return p.Name == name }); i >= 0 {
		return b.pkgs[i]
	}
	return nil
}

// file is the file emit bin wrote of value name of package pkg.
func (b *bbuilt) file(pkg, name string) (bfile, bool) {
	i := slices.IndexFunc(b.files, func(f bfile) bool { return f.p != nil && f.v != nil && f.p.Name == pkg && f.v.Name == name })
	if i < 0 {
		return bfile{}, false
	}
	return b.files[i], true
}

// jsonTwin is the output of emit json for f: the same path under the json/ directory, `.json`.
func (b *bbuilt) jsonTwin(f bfile) ([]byte, bool) {
	rel := strings.Replace(strings.TrimSuffix(f.path, types.BinaryDataExt)+binJSONExt, binBinDir, binJSONDir, 1)
	data, ok := b.out[rel]
	return data, ok
}
