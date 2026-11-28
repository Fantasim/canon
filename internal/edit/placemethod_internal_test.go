package edit

import "testing"

// API.md E22 (DECISIONS 273, 570), a pin: the Undo's verification lets an entry it recreates lie at any
// path its @files template gives its key, a method's `{m}` standing for one path segment as a field's
// `{f}` does: never two, never none, never a hidden one.
func TestTemplateMatchMethodSegment(t *testing.T) {
	match, ok := templateMatch("d", "items/{jobFolder}/{kindFolder}/{id}.canon", "II_A")
	if !ok {
		t.Fatal("the template does not compile to a match")
	}
	for _, c := range []struct {
		path string
		want bool
	}{
		{"d/items/Knight/Weapon/II_A.canon", true},
		{"d/items/Common/Armor/II_A.canon", true},
		{"d/items/Knight/II_A.canon", false},
		{"d/items/Knight/Weapon/Bow/II_A.canon", false},
		{"d/items/Knight/Weapon/II_B.canon", false},
		{"d/items/.Knight/Weapon/II_A.canon", false},
	} {
		if got := match(c.path); got != c.want {
			t.Errorf("%s: matched %v, want %v", c.path, got, c.want)
		}
	}
}
