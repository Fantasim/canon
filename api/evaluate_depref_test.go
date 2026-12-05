package canon_test

import (
	"encoding/json"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
)

// depRefLaw is probe B/depref: `param: Param(ev.shape)` where `ev` is a ref.
var depRefLaw = map[string]string{
	"project.canon": `project acme {
  canon: "0.2"
}
`,
	"w/w.canon": `package w

/// What a parameter holds.
enum Shape { none_, item, level }

/// An event and its parameter's shape.
record Ev {
  /// Its name.
  name: String
  /// Its shape.
  shape: Shape
}

/// The events.
let events: [Ev] keyed by name = [{ name: "kill", shape: level }, { name: "drop", shape: item }]

/// A parameter by shape.
type Param(s: Shape) = match s {
  item => String
  level => Int(1..)
  _ => Bool
}

/// A reward.
record Reward {
  /// The event.
  ev: ref events
  /// Its filter.
  param: Param(ev.shape)
}

/// The rewards.
let rewards: [Reward] = [{ ev: "kill", param: 5 }, { ev: "drop", param: "sword" }]
`,
}

const (
	depRefInt    = `{"bits":64,"kind":"int","min":1,"signed":true}`
	depRefString = `{"kind":"string"}`
)

// depRefType is the resolved type Evaluate gives for the dependent field param, as compact JSON with keys in byte order.
func depRefType(t *testing.T, res *canon.EvalResult) string {
	t.Helper()
	raw, ok := res.Types["param"]
	if !ok {
		t.Fatalf("VIEWMODEL J13: no type for param among %d", len(res.Types))
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("VIEWMODEL J13: type %s: %v", raw, err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// VIEWMODEL J13, VIEWMODEL J14, API.md §11.
func TestEvaluateTypesThroughRef(t *testing.T) {
	p, _ := openLaw(t, depRefLaw)
	cases := []struct {
		name, path, want string
		findings         int
		draft            []canon.Op
	}{
		{"value kill", "w:rewards[0]", depRefInt, 0, nil},
		{"value drop", "w:rewards[1]", depRefString, 0, nil},
		{"draft kill to drop", "w:rewards[0]", depRefString, 0, []canon.Op{canon.Set("w:rewards[0].ev", canon.Key("drop")), canon.Set("w:rewards[0].param", canon.Str("y"))}},
		{"draft drop to kill", "w:rewards[1]", depRefInt, 0, []canon.Op{canon.Set("w:rewards[1].ev", canon.Key("kill")), canon.Set("w:rewards[1].param", canon.Int(7))}},
		{"ev only", "w:rewards[0]", depRefString, 1, []canon.Op{canon.Set("w:rewards[0].ev", canon.Key("drop"))}},
	}
	for _, c := range cases {
		res := evalDraft(t, p, c.path, c.draft...)
		if len(res.Findings) != c.findings {
			t.Errorf("VIEWMODEL J13 (%s): %d findings, want %d: %+v", c.name, len(res.Findings), c.findings, res.Findings)
		}
		if c.findings == 1 && len(res.Findings) == 1 && res.Findings[0].Code != string(diag.E3802.Def().Code) {
			t.Errorf("VIEWMODEL J13 (%s): finding %s, want %s", c.name, res.Findings[0].Code, diag.E3802.Def().Code)
		}
		if got := depRefType(t, res); got != c.want {
			t.Errorf("VIEWMODEL J14 (%s): param type %s, want %s", c.name, got, c.want)
		}
	}
}
