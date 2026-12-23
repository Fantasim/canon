package cruntime

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
)

// What the external tests, which binwire's own imports keep out of this package, take from its tests.
type BinCase = binCase

const (
	VectorsDir  = vectorsDir
	CodegenSpec = codegenSpec
	CbinSuffix  = cbinSuffix
	SeedHi      = seedHi
	SeedLo      = seedLo
)

var (
	RunBinCases = runBinCases
	FileLine    = fileLine
	SchemaOf    = schemaOf
	RefusalLine = refusalLine
	NewBinCase  = func(in, want string) BinCase { return binCase{in, want} }
	// NeedCase is a file's case with the scratch it needs before its verdict.
	NeedCase = func(c BinCase, bytes int) BinCase {
		return binCase{strings.Replace(c.in, fileCase, needCase, 1), fmt.Sprintf(needFmt, bytes, c.want)}
	}
	// SiteVariant reports whether a variant's text names a site: the driver prints its name and its offset.
	SiteVariant = func(name string) bool {
		return slices.ContainsFunc(diag.E8154.Def().Variants, func(v diag.Variant) bool { return v.Name == name && holdsSite(v) })
	}
	// HeldVariants are the variants canon_c_bin.c holds a text for.
	HeldVariants = func() []string {
		var out []string
		for _, m := range reTextEntry.FindAllStringSubmatch(BinSource, -1) {
			out = append(out, strings.ToLower(m[1][:1])+m[1][1:])
		}
		return out
	}
)
