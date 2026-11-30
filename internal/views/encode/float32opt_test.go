package encode_test

import (
	"context"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/views/encode"
)

// served is a fixture host: it serves no file and finds every value valid.
type served struct{}

func (served) Load(context.Context, *syntax.LoadExpr, types.Type) (value.Value, bool) {
	return nil, false
}

func (served) Verify(context.Context, eval.Root, value.Value) bool { return true }

// float32OptSrc stores Float32 values in optionals: a let, an alias of one, a record field.
const float32OptSrc = `/// A.
package a

/// Rate.
type Rate = Float32?

/// Holder.
record Holder {
  /// Optional.
  o: Float32?
  /// Plain.
  f: Float32
}

/// O.
let o: Float32? = 0.1

/// Rate.
let rate: Rate = 0.1

/// Held.
let held: Holder = { o: 0.3, f: 0.3 }
`

// VIEWMODEL.md J10, WIRE.md 7.2: a present Float32 optional is written in binary32 digits.
func TestValueFloat32Optional(t *testing.T) {
	ctx := context.Background()
	fs := &source.FileSet{}
	src, err := fs.Add("a/a.canon", "/a/a.canon", []byte(float32OptSrc))
	if err != nil {
		t.Fatal(err)
	}
	files := []*syntax.File{syntax.Parse(src, syntax.FileSource, diag.NewBag(fs, ""))}
	bags := check.Bags{}
	prog := check.Check(ctx, project.New("demo", project.Version{Minor: 2}), files, bags, eval.NewFolder(bags, eval.Options{}))
	ev := eval.New(prog, served{}, bags, eval.Options{})
	for _, c := range []struct{ root, want string }{
		{"o", "0.1"},
		{"rate", "0.1"},
		{"held", `{"o":0.3,"f":0.3}`},
	} {
		v, _ := ev.Force(ctx, eval.Root{Pkg: "a", Name: c.root})
		if got := string(encode.Value(v)); got != c.want {
			t.Errorf("%s encodes %s, want %s", c.root, got, c.want)
		}
	}
}
