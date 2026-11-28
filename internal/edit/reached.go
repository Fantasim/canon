package edit

import (
	"maps"
	"slices"
	"strings"
)

// reached is trial, an op's plan made from the state reached, with the files, owners and layout of one
// request making the ops so far and it, against the state the edit started from; its Undo, ids and drops
// stay trial's (API.md E17, E18, M9).
func (a *applier) reached(trial *Plan) (*Plan, error) {
	so := a.netChanges(map[string][]writeStep{})
	odd, bad := a.layoutFlags()
	if len(so) == 0 && len(odd) == 0 && len(bad) == 0 {
		return trial, nil
	}
	c := &applier{ctx: a.ctx, env: a.env, base: a.base, files: map[string]*fileState{}, owners: a.owners, emptied: maps.Clone(a.emptied)}
	for display, s := range a.files { //canon:unordered copies a map
		copied := *s
		c.files[display] = &copied
	}
	var dirs []Change
	for _, ch := range trial.Changes {
		if ch.Kind == ChangeRemovedDir {
			dirs = append(dirs, ch)
			continue
		}
		if err := c.land(ch); err != nil {
			return nil, err
		}
	}
	own, err := c.removedDirs()
	if err != nil {
		return nil, err
	}
	whole := *trial
	whole.Changes = append(c.netChanges(map[string][]writeStep{}), mergedDirs(own, dirs)...)
	touched, unowned := a.owned(so)
	whole.Touched, whole.Unowned = sortedUnion(trial.Touched, touched), sortedUnion(trial.Unowned, unowned)
	whole.NotCanonical = sortedUnion(trial.NotCanonical, odd)
	whole.Unparsed = slices.CompactFunc(slices.SortedFunc(slices.Values(slices.Concat(bad, trial.Unparsed)), compareUnparsed),
		func(x, y *UnparsedError) bool { return x.File == y.File })
	return &whole, nil
}

// layoutFlags are the files the operations so far normalized and those they could not print into, in
// path order (M9).
func (a *applier) layoutFlags() (odd []string, bad []*UnparsedError) {
	for _, display := range slices.Sorted(maps.Keys(a.files)) {
		if s := a.files[display]; s.normalized {
			odd = append(odd, display)
		}
		if s := a.files[display]; s.bad != nil {
			bad = append(bad, s.bad)
		}
	}
	return odd, bad
}

// land puts ch, a change of a plan made on the state a holds, into a's files: their final state.
func (a *applier) land(ch Change) error {
	s, err := a.state(ch.Path)
	if err != nil {
		return err
	}
	if ch.Kind == ChangeRenamed {
		old, err := a.state(ch.OldPath)
		if err != nil {
			return err
		}
		old.cur, s.origin = nil, old.origin
	}
	s.cur = nil
	if ch.Kind != ChangeDeleted {
		s.cur = append(make([]byte, 0, len(ch.After)), ch.After...) // a file that exists: never nil
	}
	return nil
}

// mergedDirs are the directories either list removes, once each, in path order (N6).
func mergedDirs(x, y []Change) []Change {
	out := slices.SortedFunc(slices.Values(slices.Concat(x, y)), func(p, q Change) int { return strings.Compare(p.Path, q.Path) })
	return slices.CompactFunc(out, func(p, q Change) bool { return p.Path == q.Path })
}

// sortedUnion is the strings of x and y, once each, in byte order.
func sortedUnion(x, y []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(slices.Concat(x, y))))
}

func compareUnparsed(x, y *UnparsedError) int { return strings.Compare(x.File, y.File) }
