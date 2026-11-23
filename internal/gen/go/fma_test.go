package gogen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/types"
)

// fusedInstruction is every fused multiply-add the Go disassemblers print (arm64 FMADDD, ppc64le and s390x FMADD, riscv64 FMSUBD, loong64 and amd64 mnemonics alike).
var fusedInstruction = regexp.MustCompile(`\b(VFN?M(ADD|SUB)\w*|FN?M(ADD|SUB)\w*)\b`)

// hexField captures the machine-code bytes of an objdump line.
var hexField = regexp.MustCompile(`\t0x[0-9a-f]+\t+([0-9a-f]+)`)

const (
	vexPrefix    = "c4"
	vexMapMask   = 0x1f // the opcode map of a VEX prefix's first payload byte
	vexMap0F38   = 2
	vexPayload   = 2 // hex digits from the prefix to its first payload byte
	vexOpcode    = 6 // hex digits from the prefix to the opcode byte
	vexWidth     = 8 // hex digits of a prefix, two payload bytes and the opcode
	byteDigits   = 2
	fmaOpcodeLo  = 0x96
	fmaOpcodeHi  = 0xbf
	fmaFamilyBit = 0x0f // the low nibble of the opcode, 6..F in rows 9, A and B
	fmaFirstLow  = 6
	hexBase      = 16
	byteBits     = 8
	symbolMark   = "TEXT "
	controlName  = "main.control"
	archAmd64    = "amd64"
)

// vexFMA counts the FMA3 instructions in one line's bytes: Go's x86 disassembler does not decode that family and loses its place after it, so every even offset is read (map 0F38, opcodes 96-9F, A6-AF, B6-BF).
func vexFMA(hex string) int {
	n := 0
	for i := 0; i+vexWidth <= len(hex); i += byteDigits {
		if hex[i:i+byteDigits] != vexPrefix {
			continue
		}
		payload, _ := strconv.ParseUint(hex[i+vexPayload:i+vexPayload+byteDigits], hexBase, byteBits)
		op, _ := strconv.ParseUint(hex[i+vexOpcode:i+vexOpcode+byteDigits], hexBase, byteBits)
		if payload&vexMapMask == vexMap0F38 && op >= fmaOpcodeLo && op <= fmaOpcodeHi && op&fmaFamilyBit >= fmaFirstLow {
			n++
		}
	}
	return n
}

// fusedCount is how many fused multiply-adds a go tool objdump listing holds: by mnemonic, and on amd64 also by VEX bytes.
func fusedCount(dump, goarch string) int {
	n := len(fusedInstruction.FindAllString(dump, -1))
	if goarch != archAmd64 {
		return n
	}
	for _, m := range hexField.FindAllStringSubmatch(dump, -1) {
		n += vexFMA(m[1])
	}
	return n
}

// splitSymbols splits a listing into the fixture package's symbols and main.control, the positive control.
func splitSymbols(dump string) (generated, control string) {
	var g, c strings.Builder
	into := &g
	for _, line := range strings.SplitAfter(dump, "\n") {
		if strings.HasPrefix(line, symbolMark) {
			into = &g
			if strings.HasPrefix(line, symbolMark+controlName+"(") {
				into = &c
			}
		}
		into.WriteString(line)
	}
	return g.String(), c.String()
}

// fmaTargets are the architectures whose Go compiler fuses a product into a sum without a conversion (CONFORMANCE.md §5; ADR-0027 §3 lists all six).
var fmaTargets = [][]string{
	{"GOARCH=arm64"},
	{"GOARCH=ppc64le"},
	{"GOARCH=s390x"},
	{"GOARCH=riscv64"},
	{"GOARCH=loong64"},
	{"GOARCH=amd64", "GOAMD64=v3"},
}

// fmaPkg is the fusion fixture of DECISIONS 517 (D-FPCONTRACT): products that feed sums. Only the vectors refinedLit(0.4) = 0.74 and refinedLevel(149) = 15.6 tell a fused product from an unfused one; the rest hold on both.
func fmaPkg() *ir.Package {
	a, b, c, d, x := prm(0, fltT), prm(1, fltT), prm(2, fltT), prm(3, fltT), prm(0, fltT)
	mul := func(l, r ir.PExpr) ir.PExpr { return bin(ir.OpMul, fltT, l, r) }
	level := builtin(ir.BuiltinFloat, fltT, prm(0, intT))
	unit := func(f float64) *ir.Lit { return lit(fltT, flt(f)) }
	carried := &ir.Block{T: fltT, Stmts: []ir.Stmt{
		&ir.LetStmt{Name: "p", Value: mul(a, b)},
		ret(bin(ir.OpAdd, fltT, &ir.LocalRef{T: fltT, Name: "p"}, c)),
	}}
	ratio := bin(ir.OpAdd, fltT, mul(bin(ir.OpDiv, fltT, prm(0, durT), prm(1, durT)), prm(2, fltT)), unit(0.5))
	specs := []spec{
		{name: "powAdd", params: params(fltT, "a", "c"), result: fltT, body: bin(ir.OpAdd, fltT, builtin(ir.BuiltinPow, fltT, a, lit(intT, num(3))), prm(1, fltT)), vecs: []vec{ok(nil, flt(9), flt(2), flt(1))}},
		{name: "mulAdd", params: params(fltT, "a", "b", "c"), result: fltT, body: bin(ir.OpAdd, fltT, mul(a, b), c), vecs: []vec{ok(nil, flt(7), flt(2), flt(3), flt(1))}},
		{name: "mulSub", params: params(fltT, "a", "b", "c"), result: fltT, body: bin(ir.OpSub, fltT, mul(a, b), c), vecs: []vec{ok(nil, flt(1), flt(0.5), flt(4), flt(1))}},
		{name: "subMul", params: params(fltT, "a", "b", "c"), result: fltT, body: bin(ir.OpSub, fltT, c, mul(a, b)), vecs: []vec{ok(nil, flt(1), flt(2), flt(2), flt(5))}},
		{name: "det", params: params(fltT, "a", "b", "c", "d"), result: fltT, body: bin(ir.OpSub, fltT, mul(a, b), mul(c, d)), vecs: []vec{ok(nil, flt(2), flt(3), flt(4), flt(2), flt(5))}},
		{name: "lerp", params: params(fltT, "a", "b", "t"), result: fltT, body: bin(ir.OpAdd, fltT, a, mul(bin(ir.OpSub, fltT, b, a), c)), vecs: []vec{ok(nil, flt(2.5), flt(0), flt(10), flt(0.25))}},
		{name: "scaled", params: params(fltT, "x"), result: fltT, body: bin(ir.OpAdd, fltT, mul(x, unit(1.1)), unit(0.3)), vecs: []vec{ok(nil, flt(11.3), flt(10))}},
		{name: "viaLet", params: params(fltT, "a", "b", "c"), result: fltT, body: carried, vecs: []vec{ok(nil, flt(7), flt(2), flt(3), flt(1))}},
		{
			name: "ratio", params: []*ir.Param{{Name: "a", Type: durT}, {Name: "b", Type: durT}, {Name: "k", Type: fltT}}, result: fltT,
			body: ratio, vecs: []vec{ok(nil, flt(4.5), ms(2000), ms(1000), flt(2))},
		},
		{
			name: "refinedLit", params: []*ir.Param{{Name: "x", Type: fltT, Range: floatInclusive(0, 100)}}, result: fltT,
			body: bin(ir.OpAdd, fltT, mul(x, unit(1.1)), unit(0.3)), vecs: []vec{ok(nil, flt(11.3), flt(10)), ok(nil, flt(0.74), flt(0.4))},
		},
		{
			name: "refinedLevel", params: []*ir.Param{{Name: "level", Type: intT, Range: between(1, 150)}}, result: fltT,
			body: bin(ir.OpAdd, fltT, mul(level, unit(0.1)), unit(0.7)), vecs: []vec{ok(nil, flt(1.7), num(10)), ok(nil, flt(15.6), num(149))},
		},
	}
	p := &ir.Package{Name: "formulas", Dir: "formulas"}
	for i, s := range specs {
		p.Fns = append(p.Fns, s.build(i+1))
	}
	p.Emits = []*ir.Emit{{Target: ir.TargetGo, Out: "out/go/", Dir: "formulas/out/go", GoImport: calcModule, Mode: ir.ModeBaked, GoPackage: "formulas"}}
	return p
}

// floatInclusive is the float range lo..=hi.
func floatInclusive(lo, hi float64) *types.Bound {
	b := floatBetween(lo, hi)
	b.HiIncluded = true
	return b
}

// fmaMain calls every fixture fn, so the linker keeps them all, and holds the positive control.
func fmaMain(p *ir.Package) []byte {
	var b strings.Builder
	b.WriteString("package main\n\nimport (\n\t\"fmt\"\n\n\t\"" + calcModule + "\"\n)\n\nfunc main() {\n")
	for _, fn := range p.Fns {
		args := make([]string, len(fn.Params))
		for i, prm := range fn.Params {
			args[i] = "3.5"
			switch prm.Type.Kind {
			case intT.Kind:
				args[i] = "3"
			case durT.Kind:
				args[i] = "2000"
			}
		}
		b.WriteString("\tfmt.Println(formulas." + strings.ToUpper(fn.Name[:1]) + fn.Name[1:] + "(" + strings.Join(args, ", ") + "))\n")
	}
	b.WriteString("\tfmt.Println(control(3.5, 3.5, 3.5))\n}\n\n")
	b.WriteString("// control is a plain product feeding a sum: the scan must find it fused.\n//\n//go:noinline\nfunc control(a, b, c float64) float64 { return a*b + c }\n")
	return []byte(b.String())
}

// CONFORMANCE.md §5 (CNF-03), DECISIONS 517 (D-FPCONTRACT): the generated Go and its rt helpers hold no fused multiply-add on any architecture that fuses; main.control, a plain a*b + c, shows each scan can see one.
func TestTranslatedFloatNeverFuses(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	p := fmaPkg()
	files := calcFiles(t, p)
	files["go.mod"] = []byte("module " + calcModule + "\n\ngo " + goVersion(t) + "\n")
	files["cmd/main.go"] = fmaMain(p)
	dir := t.TempDir()
	for _, path := range sortedPaths(files) {
		content := files[path]
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range fmaTargets {
		goarch := strings.TrimPrefix(target[0], "GOARCH=")
		bin := filepath.Join(dir, "main-"+goarch)
		build := exec.Command("go", "build", "-o", bin, "./cmd")
		build.Env = append(os.Environ(), append([]string{"GOTOOLCHAIN=local", "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off", "CGO_ENABLED=0", "GOOS=linux"}, target...)...)
		build.Dir = dir
		if out, err := cxx.Combined(build); err != nil {
			t.Fatalf("%v: %v\n%s", target, err, out)
		}
		dump := exec.Command("go", "tool", "objdump", "-s", `^(main\.|`+calcModule+`)`, bin)
		dump.Dir = dir
		out, err := cxx.Combined(dump)
		if err != nil {
			t.Fatalf("%v: objdump: %v\n%s", target, err, out)
		}
		generated, control := splitSymbols(string(out))
		if !strings.Contains(generated, "MulAdd") {
			t.Fatalf("%v: objdump shows no fixture function (selector wrong):\n%.2000s", target, out)
		}
		if fusedCount(control, goarch) == 0 {
			t.Errorf("%v: the control a*b + c is not fused (or the scan cannot see it):\n%s", target, control)
		}
		if n := fusedCount(generated, goarch); n > 0 {
			t.Errorf("%v: %d fused instructions", target, n)
		}
	}
}

// v3Flags are the /proc/cpuinfo flags GOAMD64=v3 needs (lzcnt is abm; Linux lists no osxsave, and clears avx when the OS does not save its state).
var v3Flags = []string{"avx", "avx2", "bmi1", "bmi2", "f16c", "fma", "abm", "movbe"}

// hasV3 reports whether this machine runs GOAMD64=v3 code.
func hasV3() bool {
	if runtime.GOARCH != archAmd64 || runtime.GOOS != "linux" {
		return false
	}
	info, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return false
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(info), "\n") {
		if name, list, found := strings.Cut(line, ":"); found && strings.TrimSpace(name) == "flags" {
			for _, f := range strings.Fields(list) {
				have[f] = true
			}
			break
		}
	}
	for _, f := range v3Flags {
		if !have[f] {
			return false
		}
	}
	return true
}

// CONFORMANCE.md §5 (CNF-03), DECISIONS 517 (D-FPCONTRACT): the fixture's generated conformance test passes when compiled for GOAMD64=v3, where Go fuses.
func TestTranslatedFloatConformanceV3(t *testing.T) {
	if !hasV3() {
		t.Skip("this CPU does not run GOAMD64=v3")
	}
	out, err := goTest(t, calcFiles(t, fmaPkg()), "GOAMD64=v3")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
