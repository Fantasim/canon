package gogen_test

import (
	"bytes"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// ADR-0028 §9.6: the values the driver opens are derived from the IR: each value a project's go data emit writes, a snapshot's included, is driven: the driver's dispatch names it.
func TestBinDriverValues(t *testing.T) {
	t.Parallel()
	for _, pr := range bdProjects {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			b := bdBuild(t, pr)
			for _, pkg := range bdPackages(b.d) {
				drv := string(b.driverText(t, pkg))
				for _, v := range slices.Concat(bdEmitted(b.d.pkgs[pkg]), bdReloaded(b.d.pkgs[pkg])) {
					if !strings.Contains(drv, "case "+strconv.Quote(v.Name)+":") {
						t.Errorf("%s.%s is not driven", pkg, v.Name)
					}
				}
			}
		})
	}
}

// bdCellsSrc is a table opened alone whose refs into itself stand in lookups' cells alone, in its rows and in a record they hold.
const bdCellsSrc = `/// Refs in cells alone.
package cells

/// A lead.
enum Lead { near, far }

/// A hop, reached through its step.
record Hop {
  /// Its number.
  n: Int
  /// The steps by lead.
  export fn by(self, at: Lead) -> [ref steps] { return if at == near { [b, a] } else { [] } }
}

/// A step.
record Step {
  /// Its hop.
  hop: Hop
  /// The next by lead.
  export fn next(self, at: Lead) -> ref steps { return if at == near { a } else { b } }
  /// The last by lead, maybe.
  export fn last(self, at: Lead) -> ref steps? { return if at == near { none } else { a } }
}

/// The steps.
let steps: table Step = {
  a { hop: { n: 1 } }
  b { hop: { n: 2 } }
}

emit json { out: "@out/json/cells/" }
emit bin { out: "@out/bin/cells/" }
emit go { out: "@out/go/cells", package: "cells", mode: data }
`

// driverText is the driver source of package pkg as the module holds it.
func (b *bdBuilt) driverText(t *testing.T, pkg string) []byte {
	t.Helper()
	text, err := readModuleFile(b.dir, bdDriverFile(pkg))
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// ADR-0028 §9.6 Decision 1, DOCTRINE §5: DriverSource refuses an emit that is no go emit (ErrTarget) and a go emit that is not a data emit (ErrMalformed), and writes the same driver, byte for byte, each time.
func TestBinDriverSource(t *testing.T) {
	t.Parallel()
	b := bdBuild(t, bdProjects[0])
	p := b.d.pkgs["all"]
	if _, err := gogen.DriverSource(nil, nil); !errors.Is(err, gogen.ErrTarget) {
		t.Errorf("DriverSource(nil, nil): %v, want ErrTarget", err)
	}
	elsewhere := *bdGoEmit(p)
	elsewhere.Target = ir.TargetCpp
	if _, err := gogen.DriverSource(p, &elsewhere); !errors.Is(err, gogen.ErrTarget) {
		t.Errorf("DriverSource of a cpp emit: %v, want ErrTarget", err)
	}
	baked := *bdGoEmit(p)
	baked.Mode = ir.ModeBaked
	if _, err := gogen.DriverSource(p, &baked); !errors.Is(err, gogen.ErrMalformed) {
		t.Errorf("DriverSource of a baked emit: %v, want ErrMalformed", err)
	}
	first, err := gogen.DriverSource(p, bdGoEmit(p))
	if err != nil {
		t.Fatal(err)
	}
	again, err := gogen.DriverSource(p, bdGoEmit(p))
	if err != nil || len(first) != 1 || len(again) != 1 || first[0].Path != again[0].Path || !bytes.Equal(first[0].Content, again[0].Content) {
		t.Errorf("two DriverSource runs differ (%v)", err)
	}
}

// bdEmptySources are packages a driver has nothing, or nothing in a record, to dump: one with no value to open, one whose only record has no field.
var bdEmptySources = []bdProject{
	{name: "e1", sources: map[string]string{"e1/e1.canon": bdEmptySrc("e1", "record R {\n  /// A field.\n  a: Int\n}\n")}},
	{name: "e2", sources: map[string]string{"e2/e2.canon": bdEmptySrc("e2", "record Empty {}\n\n/// The value.\nlet empty: Empty = {}\n")}},
}

// bdEmptySrc is a package named name of body, with a json, a bin and a go data emit.
func bdEmptySrc(name, body string) string {
	return "/// Nothing much.\npackage " + name + "\n\n/// A record.\n" + body + "\nemit json { out: \"@out/json/" + name + "/\" }\nemit bin { out: \"@out/bin/" + name + "/\" }\nemit go { out: \"@out/go/" + name + "\", package: \"" + name + "\", mode: data }\n"
}

// CODEGEN.md §5.9, ADR-0028 §9.6: a driver of a package with no value to open, and of a record with no field, compiles and vets, and the second reads its file.
func TestBinDriverEmpty(t *testing.T) {
	t.Parallel()
	for _, pr := range bdEmptySources {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			b := bdBuild(t, pr)
			pkg := bdPackages(b.d)[0]
			exe := bdExeOf(t, b, pkg)
			if len(bdEmitted(b.d.pkgs[pkg])) == 0 {
				if o := bdExec(t, exe, ""); o.status != 0 || o.out != "" || o.err != "" {
					t.Errorf("%+v", o)
				}
				return
			}
			files := bdGood(t, b, pkg)
			if n := bdDifferential(t, b, pkg).compare(t, files); n != len(files) {
				t.Errorf("%d of %d good files accepted", n, len(files))
			}
		})
	}
}

// ADR-0028 §9.6 (a driver fault is never printed as ERR): a getter that panics ends the process with Go's status 2 and prints no verdict line; a ref whose entry a reader's getter lost does the same.
func TestBinDriverFault(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	in, _ := bdInput(t, bdGood(t, b, "all")[:1])
	for _, c := range []struct {
		plant bdPlant
		text  string
	}{
		{bdReplace("go/all/all.gen.go", "func (self *Scalars) I8() int8 { return self.i8 }", "func (self *Scalars) I8() int8 { panic(1) }"), "panic: 1"},
		{bdReplace("go/all/all.gen.go", "func (self *Refs) R() *Row { return self.r }", "func (self *Refs) R() *Row { return nil }"), "panic: " + gogen.DriverFaultText},
	} {
		exe := bdPlanted(t, b, "all", c.plant)
		if o := bdExec(t, exe, in); o.status != 2 || strings.Contains(o.out, "ERR") || !strings.Contains(o.err, c.text) {
			t.Errorf("%+v, want a panic with %q and no ERR line", o, c.text)
		}
	}
}

// ADR-0028 §9.6: a Parse<X>ID that refuses a key of the IR's domain is a fault of the driver, not a zero id read on: built with every Parse failing, the driver of toll's lookup over badges ends with a panic and no verdict line.
func TestBinDriverParseFault(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	in, _ := bdInput(t, []diffFile{bdFileOf(t, b, "toll", "tolls")})
	parse := regexp.MustCompile(`(\w+)\.ParseBadgeID\(`)
	plant := bdPlant{bdDriverFile("toll"), func(text string) string {
		return parse.ReplaceAllString(text, "parseFail[$1.BadgeID](") + "\nfunc parseFail[T any](string) (T, bool) { var zero T; return zero, false }\n"
	}}
	if o := bdExec(t, bdPlanted(t, b, "toll", plant), in); o.status != 2 || o.out != "" || !strings.Contains(o.err, "panic: "+gogen.DriverFaultText) {
		t.Errorf("%+v, want a panic with %q and no verdict line", o, gogen.DriverFaultText)
	}
}

// ADR-0028 §9.6, spec gap on integer lookup domains: a record's lookup over an integer parameter cannot be built (integer lookups are package-level, which a data emit refuses, E8013), so the IR of all's Row is cloned with its first lookup's parameter an Int: DriverSource refuses it as malformed IR, and its text says why and where it is owed.
func TestBinDriverIntegerDomain(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	p := b.d.pkgs["all"]
	rec := *p.Types[slices.IndexFunc(p.Types, func(x ir.Type) bool { r, ok := x.(*ir.Record); return ok && r.Name == "Row" })].(*ir.Record)
	rec.Methods = slices.Clone(rec.Methods)
	at := slices.IndexFunc(rec.Methods, func(fn *ir.ExportFn) bool { return fn.Kind == ir.FnLookup })
	fn := *rec.Methods[at]
	fn.Params = slices.Clone(fn.Params)
	param := *fn.Params[0]
	param.Type = ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	fn.Params[0] = &param
	rec.Methods[at] = &fn
	cloned := *p
	cloned.Types = slices.Clone(p.Types)
	cloned.Types[slices.IndexFunc(p.Types, func(x ir.Type) bool { r, ok := x.(*ir.Record); return ok && r.Name == "Row" })] = &rec
	rows := *p.Values[slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == "rows" })]
	elem := *rows.Type.Elem
	elem.Named = &rec
	rows.Type.Elem = &elem
	cloned.Values = slices.Clone(p.Values)
	cloned.Values[slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == "rows" })] = &rows
	_, err := gogen.DriverSource(&cloned, bdGoEmit(p))
	if !errors.Is(err, gogen.ErrMalformed) || !strings.Contains(err.Error(), "owed 143") {
		t.Errorf("DriverSource over an integer domain: %v, want ErrMalformed naming owed 143", err)
	}
}

// WIRE.md §5.3, ADR-0028 §9.6: the driver prints a bits field as its getter gives it (never sorted), so a reader returning members out of code order shows: built with the mask loop reversed, a file whose flags are [x, z] is dumped otherwise than binwire's.
func TestBinDriverBitsOrder(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	exe := bdPlanted(t, b, "all", bdReplace("go/all/all.gen.go", "[...]Flag{FlagY, FlagZ, FlagX}", "[...]Flag{FlagX, FlagZ, FlagY}"))
	x := bdDifferential(t, b, "all")
	x.cmd = bdCmd(exe)
	if x.diffs(t, []diffFile{bdFileOf(t, b, "all", "rows")}) == 0 {
		t.Error("the reversed mask loop is not seen")
	}
}
