package main

import (
	"os"

	"github.com/fantasim/canonlang/internal/testkit/benchkit/genflag"
)

// Flags, usage and exit codes (mirrors internal/testkit/cmd/benchgen).
const (
	flagSeed   = genflag.Seed
	flagTarget = genflag.Out
	flagN      = "n"
	flagRecv   = "recv"
	usageSeed  = genflag.SeedUsage
	usageOut   = genflag.OutUsage
	usageN     = "the number of captured test calls (ADR-0027 §13.4)"
	usageRecv  = "the number of test receivers: 0 writes a free function, more a method of a record"
	exitOK     = 0
	exitFail   = 1
	exitUsage  = 2
	fmtFail    = "vectorgen: %v\n"
)

const (
	defaultN    = 5000
	defaultSeed = 1
)

const (
	filePerm os.FileMode = 0o600
	dirPerm  os.FileMode = 0o750
)

// The probe function is min(heal + a*3 + b, resultCap); an argument is drawn from -argBound..argBound.
const (
	argBound  = 1_000_000
	healBound = 1_000_000
	factor    = 3
	both      = 2 // the two signs of an argument
	resultCap = 10_000_000
)

// callsPerBlock is how many calls one `test` block of a free function holds.
const callsPerBlock = 250

// The probe's project layout: the files written, relative to -out.
const (
	canonFile   = "probe/probe.canon"
	goModFile   = "probe/out/go/go.mod"
	projectText = `project probe {
  canon: "0.2"
  budget: 100_000_000
  roots {
    gen: "probe/out/go"
  }
  go_module {
    gen: "example.com/probe"
  }
}
`
	goModText = "module example.com/probe\n\ngo 1.25\n"
)

// The package source's fixed parts; the formats take the numbers of the model.
const (
	headText = `/// The conformance scale probe (ADR-0027 §13.4), written by internal/testkit/cmd/vectorgen.
/// Not committed: regenerate it, never edit it by hand.
package probe

`
	freeFnText = `/// The probed function: two Int parameters, translated to every target.
export fn price(a: Int, b: Int) -> Int { return min(a * 3 + b, 10_000_000) }
`
	recordText = `/// A receiver of the probed method.
record Item {
  /// The receiver's base amount.
  heal: Int(1..=1_000_000)
  /// The probed method: one receiver field and two Int parameters, translated to every target.
  export fn price(self, a: Int, b: Int) -> Int { return min(heal + a * 3 + b, 10_000_000) }
}
`
	emitText = `
emit go { out: "out/go/", package: "probe", mode: baked }
emit cpp { out: "out/cpp/", namespace: "probe", mode: baked }
emit ts { out: "out/probe.ts" }
`
	blockOpenFmt  = "\ntest \"%s %d\" {\n"
	blockClose    = "}\n"
	letFmt        = "  let r: Item = { heal: %d }\n"
	expectFreeFmt = "  expect price(%d, %d) == %d\n"
	expectMethFmt = "  expect r.price(%d, %d) == %d\n"
	blockCalls    = "calls"
	blockReceiver = "receiver"
)
