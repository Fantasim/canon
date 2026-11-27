package check

import "github.com/fantasim/canonlang/internal/types"

// builtinNameSet is every built-in type and function name (TYPES.md §3.3 step 6).
var builtinNameSet = func() map[string]bool {
	set := make(map[string]bool, len(builtinTypes)+len(freeFunctions))
	for name := range builtinTypes {
		set[name] = true
	}
	for _, s := range freeFunctions {
		set[s.name] = true
	}
	return set
}()

// IsBuiltinName reports name a built-in type or function (DECISIONS 496).
func IsBuiltinName(name string) bool { return builtinNameSet[name] }

// IsRefinementName reports name `it` (DECISIONS 334).
func IsRefinementName(name string) bool { return name == itName }

// viewNameSet is the names every view sees (VIEWMODEL.md §3.4, G7, G11).
var viewNameSet = func() map[string]bool {
	set := map[string]bool{idMember: true, keyName: true, indexMember: true, selfKey: true}
	for _, f := range types.DefineType.Fields {
		set[f.Name] = true
	}
	return set
}()

// IsViewName reports name one a view brings (DECISIONS 496).
func IsViewName(name string) bool { return viewNameSet[name] }
