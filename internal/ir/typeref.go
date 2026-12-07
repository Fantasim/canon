package ir

import "github.com/fantasim/canonlang/internal/types"

// TypeRef is a type as generators and the fingerprint see it (GEN-02). Named is the IR type (a *Dependent for TypeApp); Elem is also a map's value and a union's base; Key a ref's key; Range the level's range or length refinement, alias chain intersected (TYPES.md §7.4), nil on a ref's key, read by decoders and bound constants (CODEGEN.md §5.15), by no generated type and no fingerprint (FINGERPRINT.md §5); NoneArgs, on a type function's expansion without a match, the arguments that can read none and make it Never, the outermost application's first (TYPES.md §11.6, DECISIONS 685).
type TypeRef struct {
	Kind     types.Kind
	Bits     int
	Signed   bool
	Named    Type
	Case     *Case
	Elem     *TypeRef
	Key      *TypeRef
	KeyedBy  *KeyField
	Ref      *RefTarget
	Literals []string
	Args     []*Source
	Range    *types.Bound
	Coded    *IDSet // a public coded table's own type and every ref into one, one shared pointer per table; nil for a local one (DECISIONS 619; IMPLEMENTATION-PLAN §4.5)
	NoneArgs []*Source
}

// KeyField is the key field of a keyed list.
type KeyField struct {
	Name     string
	WirePath []string
}

// RefTarget is the collection a ref targets (CG-03); Value is "" for an enclosing field.
type RefTarget struct {
	Coll     types.CollKind
	Pkg      string
	Value    string
	Path     []string
	Elem     Type
	Keyed    bool
	Local    bool
	BigInt   bool        // the key field at the chain's leaf is @ts(bigint), at every level: TypeScript keys the ref as a bigint (DECISIONS 278, 456)
	Cpp      NameOptions // the target let's @cpp(name:), which names its accessor in its owner's emit (CODEGEN.md §3.3, §5.9)
	Go       NameOptions // the target let's @go(name:), which names its accessor in its owner's go emit (CODEGEN.md §3.3, §5.9)
	FieldPkg string      // a ref through a let path to a table or keyed-list field: the package of the record declaring that field, whose `<id type>` the key has; "" otherwise (CODEGEN.md §4.2, §5.8; IMPLEMENTATION-PLAN.md §4.5)
}

// Source is where a type argument is read from (FINGERPRINT.md §4.4); KeyDepth, for ArgKey, counts the dependent maps out from the innermost holding the argument to the one whose key it reads, 0 that innermost.
type Source struct {
	From     types.ArgSource
	Param    int
	WirePath []string
	KeyDepth int
}
