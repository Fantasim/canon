package ir

import "fmt"

// EmitValues is the values an emit writes, in its listed order, else every public value in declaration order (WIRE.md §8.1, §8.6); ErrEmitValues for a name that is no public value, a name listed twice or a value declared twice. The json and bin generators share it.
func EmitValues(p *Package, e *Emit) ([]*Value, error) {
	byName := make(map[string]*Value, len(p.Values))
	for _, v := range p.Values {
		if v == nil || byName[v.Name] != nil {
			return nil, fmt.Errorf(fmtEmitPackage, ErrEmitValues, p.Name)
		}
		byName[v.Name] = v
	}
	if len(e.Values) == 0 {
		return p.Values, nil
	}
	out := make([]*Value, 0, len(e.Values))
	listed := make(map[string]bool, len(e.Values))
	for _, name := range e.Values {
		if byName[name] == nil || listed[name] {
			return nil, fmt.Errorf(fmtEmitNamed, ErrEmitValues, name)
		}
		listed[name] = true
		out = append(out, byName[name])
	}
	return out, nil
}
