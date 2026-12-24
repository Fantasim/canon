package golden

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// defaultTargets are the targets an example without its own row in exampleTargets is built for.
var defaultTargets = []canon.Target{canon.TargetGo, canon.TargetTS, canon.TargetJSON, canon.TargetBin}

// exampleTargets overrides defaultTargets; an example with a row must have expected/MANIFEST (embedded: no Go emit, Go embedded mode is owed for v0.2, DECISIONS 320).
var exampleTargets = map[string][]canon.Target{
	"pipeline":             {canon.TargetGo, canon.TargetCpp, canon.TargetJSON, canon.TargetBin, canon.TargetView},
	"features.dependent":   {canon.TargetGo, canon.TargetCpp, canon.TargetJSON, canon.TargetBin},
	"features.copies":      {canon.TargetGo, canon.TargetCpp, canon.TargetTS, canon.TargetJSON, canon.TargetBin},
	"features.c":           {canon.TargetC},
	"features.binary":      {canon.TargetGo, canon.TargetCpp, canon.TargetTS, canon.TargetJSON, canon.TargetBin},
	"features.lookup":      {canon.TargetGo, canon.TargetCpp, canon.TargetTS},
	"features.control":     {canon.TargetGo, canon.TargetCpp, canon.TargetTS},
	"features.math":        {canon.TargetGo, canon.TargetCpp, canon.TargetTS},
	"features.formulas":    {canon.TargetGo, canon.TargetCpp, canon.TargetTS},
	"features.shared":      {canon.TargetGo, canon.TargetCpp, canon.TargetC, canon.TargetTS, canon.TargetJSON, canon.TargetBin},
	"features.structured":  {canon.TargetGo, canon.TargetCpp, canon.TargetTS},
	"features.embedded":    {canon.TargetTS},
	"features.textemit":    {canon.TargetGo, canon.TargetCpp, canon.TargetC, canon.TargetTS, canon.TargetJSON, canon.TargetText},
	"features.gotypes":     {canon.TargetGo, canon.TargetText},
	"features.definesonly": {canon.TargetCpp, canon.TargetView},
	"features.shell":       {canon.TargetBash, canon.TargetEnv, canon.TargetJSON},
	"features.ids":         {canon.TargetGo, canon.TargetCpp, canon.TargetC, canon.TargetTS, canon.TargetJSON},
	"features.ids.loaded":  {canon.TargetGo, canon.TargetCpp, canon.TargetTS, canon.TargetJSON, canon.TargetBin},
	"features.ids.peer":    {canon.TargetGo, canon.TargetCpp, canon.TargetTS},
	"guide.legacyport":     {canon.TargetJSON, canon.TargetText},
	"guide.legacyformula":  {canon.TargetGo, canon.TargetCpp, canon.TargetTS},
	"guide.binarydata":     {canon.TargetGo, canon.TargetCpp, canon.TargetTS, canon.TargetJSON, canon.TargetBin},
	"resource.farm":        {canon.TargetGo, canon.TargetJSON, canon.TargetView},
	"resource.events":      {canon.TargetGo, canon.TargetJSON, canon.TargetView},
	"resource.vocab":       {canon.TargetCpp, canon.TargetC, canon.TargetView},
	"telemetry":            {canon.TargetGo, canon.TargetCpp, canon.TargetC, canon.TargetText},
}

// cEmitHead opens an emit c declaration.
const cEmitHead = "\nemit c "

// acceptanceCEmits are the emits c the binary readers' tests add to their copy of the examples (ADR-0031 §9.2, GOLDEN-CBINVERDICT: no example of the acceptance package has one yet), by source file: data for the packages a reader of values reads, baked for the ids they import.
var acceptanceCEmits = map[string]string{
	"features/binary/binary.canon":            cEmitHead + "{ out: \"out/c/binary/\", mode: data }\n",
	"features/binary/ids/ids.canon":           cEmitHead + "{ out: \"../out/c/ids/\" }\n",
	"features/binary/staledep/staledep.canon": cEmitHead + "{ out: \"../out/staledep/c/\", mode: data }\n",
}

// targetsFor is exampleTargets[name], or defaultTargets without a row.
func targetsFor(name string) []canon.Target {
	if t, ok := exampleTargets[name]; ok {
		return t
	}
	return defaultTargets
}

// withTargetManifests adds to manifests the expected/MANIFEST of every example exampleTargets
// names that has none yet: -update creates it; without -update its absence fails the test, so a
// row whose MANIFEST is deleted cannot silently stop freezing its outputs.
func withTargetManifests(t *testing.T, root string, manifests []string) []string {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(exampleTargets)) {
		m := filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(name, ".", "/")), expectedDir, manifestFile)
		if slices.Contains(manifests, m) {
			continue
		}
		if !*update {
			t.Errorf("%s: exampleTargets builds it but it has no %s (run -update)", name, manifestFile)
			continue
		}
		manifests = append(manifests, m)
	}
	slices.Sort(manifests)
	return manifests
}
