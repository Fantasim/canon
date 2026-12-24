package edit_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// wireNameSrc writes wire names on a record's fields and a case's, off the wire: no load, emit or `@text` reaches them.
const wireNameSrc = `package d

/// An order.
record Order {
  /// Named as the rename will name the field.
  total: Int @json("count")
  /// Named as the field.
  size: Int @json("size")

  /// Named, with another argument.
  pace: Duration @json("step", unit: s)
  /// Named raw.
  tall: Int @json(r"high")
  /// Named with an escape.
  wide: Int @json("br\u{6f}ad") // kept
  /// Not named.
  plain: Int

  /// Its price.
  fn price(self, each: Int) -> Int { return self.total * each }
}

/// A shape.
variant Shape {
  /// Round.
  circle {
    /// Named as the rename will name the field.
    radius: Int @json("width")
  }
  /// No shape.
  blank
}

/// The order.
let order: Order = { total: 1, size: 2, pace: 3s, tall: 4, wide: 5, plain: 6 }

/// The shape.
let shape: Shape = circle { radius: 1 }
`

// wireNameEmit puts Order and Shape on the wire (API.md E34).
const wireNameEmit = "\nemit json { out: \"out/\", values: [order, shape] }\n"

// wireNameRenames are renames of fields: the line of each off the wire and on it, and the line its Undo leaves on it,
// "" for the line it was.
var wireNameRenames = []struct{ name, path, to, off, on, undone string }{
	{"a record's field", "d:Order.total", "count", "  count: Int @json(\"count\")\n", "  count: Int\n", ""},
	{"beside another argument", "d:Order.pace", "step", "  step: Duration @json(\"step\", unit: s)\n", "  step: Duration @json(unit: s)\n", ""},
	{"a case's field", "d:Shape.circle.radius", "width", "    width: Int @json(\"width\")\n", "    width: Int\n", ""},
	{"no wire name", "d:Order.plain", "simple", "  simple: Int\n", "  simple: Int @json(\"plain\")\n", ""},
	{"to another name", "d:Order.total", "sum", "  sum: Int @json(\"count\")\n", "  sum: Int @json(\"count\")\n", ""},
	{"a method's parameter", "d:Order.price.each", "size", "fn price(self, size: Int)", "fn price(self, size: Int)", ""},
	// E37's exceptions, on the wire alone: a wire name equal to the field's own default, one written raw, one with an escape.
	{"named as the field", "d:Order.size", "mass", "  mass: Int @json(\"size\")\n", "  mass: Int @json(\"size\")\n", "  size: Int\n"},
	{"named raw", "d:Order.tall", "high", "  high: Int @json(r\"high\")\n", "  high: Int\n", "  tall: Int @json(\"high\")\n"},
	{"named with an escape", "d:Order.wide", "broad", "  broad: Int @json(\"br\\u{6f}ad\") // kept\n", "  broad: Int // kept\n", "  wide: Int @json(\"broad\") // kept\n"},
}

// DECISIONS 785 (2), API.md E34, E37: off the wire a rename leaves a field's wire name as written, the new name's default
// too, and its Undo gives every byte back; on the wire it drops one equal to the new name's default, and the Undo gives
// every byte back but where E37 names an exception. A method's parameter has no wire name.
func TestRenameNameWireNameUndo(t *testing.T) {
	t.Parallel()
	for _, emit := range []string{"", wireNameEmit} {
		src := wireNameSrc + emit
		fsys := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(src)}
		s := open(t, fsys, nil, "")
		for _, r := range wireNameRenames {
			line, want := r.off, src
			if emit != "" {
				line = r.on
				want = withLine(src, r.path, r.undone)
			}
			plan, after, back := renameUndone(t, s, fsys, edit.Operation{Kind: edit.OpRenameName, Path: r.path, Name: r.to})
			if got := fileText(after, "law/d/d.canon"); !strings.Contains(got, line) || len(plan.NotCanonical) > 0 {
				t.Errorf("API.md E34, %s, on the wire %v: no %q in\n%s", r.name, emit != "", line, got)
			}
			if got := fileText(back, "law/d/d.canon"); got != want {
				t.Errorf("%s%s, on the wire %v: the Undo leaves\n%s\nwant\n%s", undoRule, r.name, emit != "", got, want)
			}
		}
	}
}

// withLine is src with the line declaring the field path names replaced by line, src itself for "".
func withLine(src, path, line string) string {
	if line == "" {
		return src
	}
	field := "  " + path[strings.LastIndex(path, ".")+1:] + ": "
	before, rest, _ := strings.Cut(src, field)
	_, after, _ := strings.Cut(rest, "\n")
	return before + line + after
}

// DECISIONS 785 (2), API.md E31, E37: a request holds one RenameName, so two are two requests: the second one's Undo, then
// the first one's, give every byte back, on the wire and off it.
func TestRenameNameTwiceUndo(t *testing.T) {
	t.Parallel()
	for _, emit := range []string{"", wireNameEmit} {
		fsys := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(wireNameSrc + emit)}
		first, one, _ := renameUndone(t, open(t, fsys, nil, ""), fsys, edit.Operation{Kind: edit.OpRenameName, Path: "d:Order.total", Name: "count"})
		_, _, back := renameUndone(t, open(t, one, nil, ""), one, edit.Operation{Kind: edit.OpRenameName, Path: "d:Order.count", Name: "sum"})
		checkBytesBack(t, "the second rename", first, one, back)
		_, begun, _ := renameUndone(t, open(t, back, nil, ""), back, first.Undo[0])
		checkBytesBack(t, "both renames", first, fsys, begun)
	}
}
