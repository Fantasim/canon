package canon_test

import (
	"encoding/json"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// depRefLaw has a dependent field whose driver path passes a ref: `param: Param(ev.shape)`.
var depRefLaw = map[string]string{
	"project.canon": "project demo {\n  canon: \"0.2\"\n}\n",
	"w/w.canon": `/// W.
package w

/// A shape.
enum Shape { count, label }

/// What a shape carries.
type Param(s: Shape) = match s {
  count => Int
  label => String
}

/// An event.
record Event {
  /// Its shape.
  shape: Shape
}

/// The events.
let events: table Event = {
  few { shape: count }
  tag { shape: label }
}

/// A reward.
record Reward {
  /// Its event.
  ev: ref events
  /// Its parameter.
  param: Param(ev.shape)
}

/// The rewards.
let rewards: table Reward = {
  a { ev: few, param: 3 }
  b { ev: tag, param: "x" }
}
`,
}

// typeKind is the "kind" of the resolved type Evaluate gives for the dependent field param.
func typeKind(t *testing.T, res *canon.EvalResult) string {
	t.Helper()
	raw, ok := res.Types["param"]
	if !ok {
		t.Fatalf("VIEWMODEL J13: no type for param among %d", len(res.Types))
	}
	var ty struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &ty); err != nil {
		t.Fatalf("VIEWMODEL J13: type %s: %v", raw, err)
	}
	return ty.Kind
}

// VIEWMODEL J13, VIEWMODEL J14, API.md §11.
func TestEvaluateTypesThroughRef(t *testing.T) {
	p, _ := openLaw(t, depRefLaw)
	cases := []struct {
		name, path, want string
		draft            []canon.Op
	}{
		{"value few", "w:rewards.a", "int", nil},
		{"value tag", "w:rewards.b", "string", nil},
		{"draft few to tag", "w:rewards.a", "string", []canon.Op{canon.Set("w:rewards.a.ev", canon.Key("tag")), canon.Set("w:rewards.a.param", canon.Str("y"))}},
		{"draft tag to few", "w:rewards.b", "int", []canon.Op{canon.Set("w:rewards.b.ev", canon.Key("few")), canon.Set("w:rewards.b.param", canon.Int(5))}},
	}
	for _, c := range cases {
		res := evalDraft(t, p, c.path, c.draft...)
		if len(res.Findings) != 0 {
			t.Errorf("VIEWMODEL J13 (%s): findings %+v", c.name, res.Findings)
		}
		if got := typeKind(t, res); got != c.want {
			t.Errorf("VIEWMODEL J14 (%s): param kind %q, want %q", c.name, got, c.want)
		}
	}
}
