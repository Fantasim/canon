package binwire

import (
	"errors"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// sharedCase is one value of `record Pair { a: Node?, b: Node?, c: [Int]? }` (`record Node { next: Node? }`) whose fields share one chain, and the limit Limits must pass first.
type sharedCase struct {
	name   string
	chain  int  // nodes of the chain a holds, and b below wrap nodes of its own
	wrap   int  // nodes b holds above the shared chain
	shared bool // the over-count list c is held by the chain's last node too, so a meets it first
	count  bool // c holds MaxCount+1 elements
	what   Limit
	path   string // a fragment the limit's path holds, "" for no limit
}

// pairOf builds the value of c with its classes: a holds the chain, b wraps it, c is the over-count list or none.
func pairOf(c sharedCase) (*ir.Value, *value.Record) {
	ints := listOf(irInt)
	node := newClass("fix", "Node")
	node.t.Fields = []*types.Field{{Name: "next", WirePath: []string{"next"}}, {Name: "c", Index: 1, WirePath: []string{"c"}}}
	node.ir.Fields = []*ir.Field{
		{Name: "next", WirePath: []string{"next"}, Type: node.ref(), Optional: true},
		{Name: "c", WirePath: []string{"c"}, Type: ints, Optional: true},
	}
	pair := newClass("fix", "Pair", field{"a", node.ref(), true}, field{"b", node.ref(), true}, field{"c", ints, true})
	var over value.Value = none()
	if c.count {
		over = &value.List{Elems: make([]value.Value, MaxCount+1)}
	}
	var leaf value.Value = none()
	if c.shared {
		leaf = over
	}
	var chain value.Value = node.value(none(), leaf)
	for range c.chain - 1 {
		chain = node.value(chain, none())
	}
	wrapped := chain
	for range c.wrap {
		wrapped = node.value(wrapped, none())
	}
	top := pair.value(chain, wrapped, over)
	return &ir.Value{Name: "v", Schema: "fix.Pair@00000000", Type: pair.ref(), V: top}, top
}

// sharedCases: a row is level 1, a is level 2, so a chain of MaxDepth-1 nodes fits at a, and 10 wrap nodes push its tail past MaxDepth at b.
var sharedCases = []sharedCase{
	{name: "both within", chain: 4, wrap: 3},
	{name: "deeper at b", chain: MaxDepth - 1, wrap: 10, what: LimitDepth, path: "v.b.next"},
	{name: "deeper at b before c's count", chain: MaxDepth - 1, wrap: 10, count: true, what: LimitDepth, path: "v.b.next"},
	{name: "count after a shared chain", chain: 4, wrap: 3, count: true, what: LimitCount, path: "v.c"},
	{name: "count in the shared chain", chain: 4, wrap: 3, shared: true, count: true, what: LimitCount, path: "v.a.next.next.next.c"},
}

// BINARY.md §7 (BIN-25), DECISIONS 607: Limits passes the first limit Encode meets, which walks every place, at its path: a shared chain's deeper place is LimitDepth before c's count; a count after or inside a shared chain is LimitCount at its first place.
func TestLimitsSharedFirstLimit(t *testing.T) {
	for _, c := range sharedCases {
		t.Run(c.name, func(t *testing.T) {
			v, _ := pairOf(c)
			_, encErr := Encode(&Input{Pkg: &ir.Package{Name: "fix"}, Value: v})
			lim := Limits(&ir.Package{Name: "fix"}, v)
			if c.path == "" {
				if lim != nil || encErr != nil {
					t.Fatalf("Limits: %v, Encode: %v, want none", lim, encErr)
				}
				return
			}
			var got, want *LimitError
			if !errors.As(lim, &got) || !errors.As(encErr, &want) {
				t.Fatalf("Limits: %v, Encode: %v, want both a LimitError", lim, encErr)
			}
			if *got != *want || got.What != c.what || !strings.HasPrefix(got.Path, c.path) {
				t.Errorf("Limits: %+v, Encode: %+v, want %v at %s", *got, *want, c.what, c.path)
			}
		})
	}
}

// BINARY.md §7 (BIN-25): the deeper place of a shared chain is LimitDepth at level MaxDepth+1, at b's path down to that level.
func TestLimitsSharedDepthPath(t *testing.T) {
	c := sharedCases[1]
	v, _ := pairOf(c)
	var le *LimitError
	if err := Limits(&ir.Package{Name: "fix"}, v); !errors.As(err, &le) || le.What != LimitDepth {
		t.Fatalf("Limits: %v, want LimitDepth", err)
	}
	// b's first node is level 2; the node at level MaxDepth+1 is reached by MaxDepth-1 `next` steps.
	if want := "v.b" + strings.Repeat(".next", MaxDepth-1); le.Path != want || le.N != MaxDepth+1 {
		t.Errorf("LimitDepth at %d %q, want %d %q", le.N, le.Path, MaxDepth+1, want)
	}
}

// treeWalks are Limits' and Encode's verdicts on v, a value of `record Tree { a: Tree?, b: Tree? }`.
func treeWalks(tree class, v value.Value) (error, error) {
	iv := &ir.Value{Name: "v", Schema: "fix.Tree@00000000", Type: tree.ref(), V: v}
	_, encErr := Encode(&Input{Pkg: &ir.Package{Name: "fix"}, Value: iv})
	return Limits(&ir.Package{Name: "fix"}, iv), encErr
}

// BINARY.md §7 (BIN-25): p holds c at a and, 100 levels lower, at b, not walked again; p held 20 levels lower is LimitDepth through its b, as Encode finds it, so a hit counts its depth for p.
func TestLimitsSharedDepthThroughAMemo(t *testing.T) {
	tree := newClass("fix", "Tree")
	tree.t.Fields = []*types.Field{{Name: "a", WirePath: []string{"a"}}, {Name: "b", Index: 1, WirePath: []string{"b"}}}
	tree.ir.Fields = []*ir.Field{
		{Name: "a", WirePath: []string{"a"}, Type: tree.ref(), Optional: true},
		{Name: "b", WirePath: []string{"b"}, Type: tree.ref(), Optional: true},
	}
	wrap := func(v value.Value, n int) value.Value {
		for range n {
			v = tree.value(v, none())
		}
		return v
	}
	c := wrap(none(), 400)
	p := tree.value(c, wrap(c, 100))
	for _, top := range []struct {
		v    value.Value
		deep bool
	}{{tree.value(p, wrap(p, 9)), false}, {tree.value(p, wrap(p, 20)), true}} {
		lim, encErr := treeWalks(tree, top.v)
		var got, want *LimitError
		if !top.deep {
			if lim != nil || encErr != nil {
				t.Errorf("Limits: %v, Encode: %v, want none", lim, encErr)
			}
			continue
		}
		if !errors.As(lim, &got) || !errors.As(encErr, &want) || *got != *want || got.What != LimitDepth {
			t.Errorf("Limits: %v, Encode: %v, want the same LimitDepth", lim, encErr)
		}
	}
}

// BINARY.md §4.11 (BIN-12): a list of memoSteps Ints two rows' dependent fields share is judged in each row's scope: an [Int] under `kind: a`, a [String] it does not fit under `kind: b`, ErrInternal as Encode finds it.
func TestLimitsSharedDependentScope(t *testing.T) {
	kind := &ir.Enum{Pkg: "fix", Name: "Kind", Members: []*ir.EnumMember{{Name: "a"}, {Name: "b", Index: 1}}}
	kindT := &types.EnumType{Pkg: "fix", Name: "Kind", Members: []*types.Member{{Name: "a"}, {Name: "b", Index: 1}}}
	arms := []*ir.Branch{{Name: "a", Type: listOf(irInt)}, {Name: "b", Type: listOf(ir.TypeRef{Kind: types.String})}}
	dep := &ir.Dependent{Pkg: "fix", Name: "P", Disc: &ir.TypeRef{Kind: types.Enum, Named: kind}, ByMember: []int{0, 1}, Branches: arms}
	app := ir.TypeRef{Kind: types.TypeApp, Named: dep, Args: []*ir.Source{{From: types.ArgField, WirePath: []string{"kind"}}}}
	task := newClass("fix", "Task", field{"kind", ir.TypeRef{Kind: types.Enum, Named: kind}, false}, field{"p", app, false})
	shared := list(make([]value.Value, memoSteps)...)
	for i := range shared.Elems {
		shared.Elems[i] = num(1)
	}
	for _, c := range []struct {
		name  string
		kinds []int
		fails bool
	}{{"a then a", []int{0, 0}, false}, {"a then b", []int{0, 1}, true}} {
		rows := make([]value.Value, len(c.kinds))
		for i, k := range c.kinds {
			rows[i] = task.value(&value.Member{Enum: kindT, Index: k}, shared)
		}
		iv := &ir.Value{Name: "v", Schema: "fix.Tasks@00000000", Type: listOf(task.ref()), V: list(rows...)}
		_, encErr := Encode(&Input{Pkg: &ir.Package{Name: "fix"}, Value: iv})
		lim := Limits(&ir.Package{Name: "fix"}, iv)
		if errors.Is(lim, ErrInternal) != c.fails || errors.Is(encErr, ErrInternal) != c.fails {
			t.Errorf("%s: Limits %v, Encode %v, want ErrInternal %v", c.name, lim, encErr, c.fails)
		}
	}
}
