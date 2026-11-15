package std_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	fmaScanEnv    = "CANON_FMA_SCAN"
	fmaScanOn     = "1"
	fmaCanonSym   = "github.com/fantasim/canonlang"
	fmaGOOS       = "GOOS=linux"
	fmaGOARCH     = "GOARCH=arm64"
	fmaNoCgo      = "CGO_ENABLED=0"
	fmaBinary     = "std.test"
	fmaGoCmd      = "go"
	fmaTestFlag   = "test"
	fmaCompile    = "-c"
	fmaOutFlag    = "-o"
	fmaToolArg    = "tool"
	fmaObjdumpArg = "objdump"
	fmaSymbolFlag = "-s"
	fmaSymbolRe   = "^" + fmaCanonSym
	fmaFusedRe    = `\b(FMADD[DS]|FMSUB[DS]|FNMADD[DS]|FNMSUB[DS]|VFMADD|VFMSUB|VFNMADD|VFNMSUB)`
	fmaTextHeader = "TEXT "
)

// TestFloatArithNeverFuses is DECISIONS 518 (CONFORMANCE.md §5): no fused multiply-add in Canon code on arm64.
func TestFloatArithNeverFuses(t *testing.T) {
	if os.Getenv(fmaScanEnv) != fmaScanOn {
		t.Skip(fmaScanEnv + " is not set")
	}
	bin := filepath.Join(t.TempDir(), fmaBinary)
	env := append(os.Environ(), fmaGOOS, fmaGOARCH, fmaNoCgo)
	build := exec.Command(fmaGoCmd, fmaTestFlag, fmaCompile, fmaOutFlag, bin, ".")
	build.Env = env
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go test -c: %v\n%s", err, out)
	}
	dump := exec.Command(fmaGoCmd, fmaToolArg, fmaObjdumpArg, fmaSymbolFlag, fmaSymbolRe, bin)
	dump.Env = env
	out, err := dump.Output()
	if err != nil {
		t.Fatalf("go tool objdump: %v", err)
	}
	fused := regexp.MustCompile(fmaFusedRe)
	symbol := ""
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, fmaTextHeader) {
			symbol = line
		}
		if fused.MatchString(line) {
			t.Errorf("fused instruction in %s: %s", symbol, strings.TrimSpace(line))
		}
	}
}
