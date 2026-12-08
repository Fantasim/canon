// Command drv reads binary data files through rt/bin.go, as a generated data reader does, for the
// runtime unit tests of internal/gen/go (DECISIONS 415). Each input line is a case and each output
// line its verdict: "ok", or the refusal's text.
//
//	tpl <variant> <template>          an E8154 template whose arguments hold a site, from diag
//	case <value> <schema> <hex>       the file's bytes, opened as <value> labelled the/data.cbin
//	fuzz <value> <schema> <hex>       a case whose verdict is written at once
//	big <value> <schema> <n>          n zero bytes, opened as <value>
//	file <value> <schema> <path>      the file at path, read by rt.ReadBinFile then opened; the
//	                                  verdict, a tab, and the bytes allocated by ReadBinFile
package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"example.com/data/rt"
)

const label = "the/data.cbin"

// templates are the site-holding E8154 templates the generator would copy from diag, by variant.
var templates = map[string]string{}

func main() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<26)
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for in.Scan() {
		f := strings.SplitN(in.Text(), " ", 4)
		if f[0] == "tpl" {
			templates[f[1]] = f[2] + " " + f[3]
			continue
		}
		fmt.Fprintln(out, verdict(f[0], f[1], f[2], f[3]))
		if f[0] == "fuzz" {
			out.Flush()
		}
	}
}

// verdict is one case's verdict.
func verdict(mode, value, schema, arg string) string {
	r, ok := readers[value]
	if !ok {
		return "no reader for " + value
	}
	want := r.want
	want.Schema = schema
	if r.count {
		want.Count = templates["elementCount"]
	}
	switch mode {
	case "case", "fuzz":
		b, err := hex.DecodeString(arg)
		if err != nil {
			return err.Error()
		}
		return read(label, b, want, r.row)
	case "big":
		n, _ := strconv.Atoi(arg)
		return read(label, make([]byte, n), want, r.row)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	b, err := rt.ReadBinFile(arg)
	runtime.ReadMemStats(&after)
	text := ""
	if err != nil {
		text = err.Error()
	} else {
		text = read(arg, b, want, r.row)
	}
	return text + "\t" + strconv.FormatUint(after.TotalAlloc-before.TotalAlloc, 10)
}

// read opens b and reads every chunk, as an Open<V> does.
func read(file string, b []byte, want rt.BinExpect, row func(*rt.BinReader, int)) string {
	f, err := rt.OpenBin(file, b, want)
	if err != nil {
		return err.Error()
	}
	for c := range f.Chunks() {
		if err := f.Rows(c, row); err != nil {
			return err.Error()
		}
	}
	return "ok"
}
