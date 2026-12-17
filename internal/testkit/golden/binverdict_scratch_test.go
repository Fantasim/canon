package golden

import (
	"testing"

	"github.com/fantasim/canonlang/internal/project"
)

// TestScratchFilesKeepsCaller: scratchBuilt writes the project file into a copy of its caller's map, never the caller's (it fails when scratchFiles writes into its argument).
func TestScratchFilesKeepsCaller(t *testing.T) {
	t.Parallel()
	in := map[string][]byte{"a/a.canon": []byte("x")}
	out := scratchFiles(in)
	if _, ok := in[project.FileName]; ok || len(in) != 1 {
		t.Errorf("the caller's map holds %d files after scratchFiles, want 1 and no project file", len(in))
	}
	if string(out[project.FileName]) != vectorsProject || len(out) != 2 {
		t.Errorf("scratchFiles gives %d files, want the caller's and the project file", len(out))
	}
}
