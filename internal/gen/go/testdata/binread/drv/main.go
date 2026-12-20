// Command drv reads binary data files through the readers canon generates for package br, for the
// reader tests of internal/gen/go (ADR-0028 §7). Each input line is a case and each output line its
// verdict: "ok", or the refusal's text, its backslashes doubled and its newlines escaped.
//
//	open <value> <hex>    the bytes, opened by Open<V>, labelled <value>.cbin
//	snap <dir>            LoadBrSnapshot of the directory
package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"example.com/binread/go/br"
)

// openers are the Open<V> of each value of br that is not @reload.
var openers = map[string]func([]byte) error{
	"recs":   func(b []byte) error { _, err := br.OpenRecs(b); return err },
	"shapes": func(b []byte) error { _, err := br.OpenShapes(b); return err },
}

func main() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<26)
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for in.Scan() {
		f := strings.Fields(in.Text())
		fmt.Fprintln(out, verdict(f))
	}
}

// verdict is one case's verdict.
func verdict(f []string) string {
	var err error
	switch f[0] {
	case "snap":
		_, err = br.LoadBrSnapshot(f[1])
	default:
		b, derr := hex.DecodeString(f[2])
		if derr != nil {
			return derr.Error()
		}
		open, ok := openers[f[1]]
		if !ok {
			return "no opener for " + f[1]
		}
		err = open(b)
	}
	if err != nil {
		return strings.NewReplacer(`\`, `\\`, "\n", `\n`).Replace(err.Error())
	}
	return "ok"
}
