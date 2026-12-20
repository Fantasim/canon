package cxx_test

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	goBinary = "go"
	// missingCompiler names no file: every probe of it answers false.
	missingCompiler = "/nonexistent/canon-cxx-probe"
	goVersion       = "version"
	versionIs       = "go version"
)

// Example shows the first flag every compile uses; it never invokes a compiler.
func Example() {
	fmt.Println(cxx.Flags[0])
	// Output: -std=c++17
}

func ExampleExactnessSets() {
	fmt.Println(cxx.ExactnessSets("/usr/bin/g++")[0][0])
	// Output: -O2
}

func ExampleIsClang() {
	fmt.Println(cxx.IsClang(missingCompiler))
	// Output: false
}

func ExampleSanitizersLink() {
	fmt.Println(cxx.SanitizersLink(missingCompiler), cxx.SanitizerFlags[0])
	// Output: false -fsanitize=address,undefined
}

func ExampleSanitizersProbe() {
	ok, out := cxx.SanitizersProbe(missingCompiler)
	fmt.Println(ok, out != "")
	// Output: false true
}

func ExampleHold() {
	func() {
		defer cxx.Hold()()
		fmt.Println("holding a slot")
	}()
	// Output: holding a slot
}

func ExampleCombined() {
	out, err := cxx.Combined(exec.Command(goBinary, goVersion))
	fmt.Println(err, strings.HasPrefix(string(out), versionIs))
	// Output: <nil> true
}

func ExampleOutput() {
	out, err := cxx.Output(exec.Command(goBinary, goVersion))
	fmt.Println(err, strings.HasPrefix(string(out), versionIs))
	// Output: <nil> true
}

func ExampleCompile() {
	out, err := cxx.Compile(exec.Command(goBinary, goVersion))
	fmt.Println(err, strings.HasPrefix(string(out), versionIs))
	// Output: <nil> true
}

func ExampleFMAHost() {
	sets := cxx.ExactnessSets("g++")
	if cxx.FMAHost() {
		sets = cxx.RunSets("g++")
	}
	fmt.Println(len(sets) > 0, len(cxx.RunSets("g++")) > 0)
	// Output: true true
}

func ExampleV3Host() {
	fmt.Println(!cxx.V3Host() || cxx.FMAHost())
	// Output: true
}
