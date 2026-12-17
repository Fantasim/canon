package cppgen

import (
	_ "embed"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/snapshot_load_def.txt
	snapshotLoadDefText string
	//go:embed text/reload_def.txt
	reloadDefText string
)

// accessStruct is a types emit's detail::<P>Access: the Decode<N> parts its cut decoders call (CODEGEN.md §2.11, §7.6).
func (g *gen) accessStruct() {
	g.c.printf(structOpenFormat, g.pl.AccessName())
	for _, decl := range g.partDecls {
		g.c.lineAt(1, decl)
	}
	g.c.line(closeClass)
	g.c.blank()
}

// outOfLine defines the members the header only declares, in class order (CODEGEN.md §2.7).
func (g *gen) outOfLine() {
	g.enumDefinitions()
	g.idFromWires()
	switch {
	case g.baked():
		g.bakedDefinitions()
	case g.data():
		g.binDefinitions()
	default:
		g.publicDecoders()
		g.textDecoders()
	}
}

// binDefinitions are a data emit's public readers: each container's Open and Load, a record's static pair for its only value, the free Open<V> and Load<V> of any other record value, the snapshot's Load and the store's Reload (CODEGEN.md §5.9, §5.11).
func (g *gen) binDefinitions() {
	for _, c := range g.classes {
		if v := g.loaders[c.rec]; c.rec != nil && v != nil {
			name := g.typeName(c.rec)
			g.binPublic(name, name+scopeSep+ir.CppOpen, name+scopeSep+ir.CppLoad, v)
		}
	}
	for _, v := range g.values {
		if !v.Reload && v.Type.Kind != types.Record {
			name := g.pl.ContainerName(v)
			g.binPublic(name, name+scopeSep+ir.CppOpen, name+scopeSep+ir.CppLoad, v)
		}
	}
	for _, v := range g.values {
		if name := g.pl.FreeLoader(v); name != "" {
			g.binPublic(g.valueClass(v), g.pl.OpenName(v), name, v)
		}
	}
	if g.reloads() > 0 {
		snap := g.pl.SnapshotName()
		g.c.printf(snapshotLoadDefText, snap, g.pl.AccessName(), g.pl.AccessSnapshotLoader(), ir.CppLoad)
		g.c.printf(reloadDefText, g.pl.StoreName(), snap, ir.CppLoad)
	}
}
