package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
	"github.com/fantasim/canonlang/internal/types"
)

// kind is the type family of a field, which decides how its values are drawn.
type kind int

// fieldSpec is one field of the Item record.
type fieldSpec struct {
	name     string
	kind     kind
	typ      string // the type text without its `?`
	optional bool
	def      string // the declared default literal, "" when none
	size     int    // an enum's member count; a ref's target size
	over     string // a dependent field's discriminant
}

// enumSpec is one enum the schema declares: its name and member count.
type enumSpec struct {
	name string
	size int
}

// fieldsOf are the 90 fields in their declaration order: the three discriminants first, the rest shuffled by r.
func fieldsOf(r *progen.Rand, rows int) []fieldSpec {
	keys := keyFields()
	rest := append(append(append(requiredFields(), optionalInts()...), enumFields()...), refFields(rows)...)
	rest = append(rest, scalarFields()...)
	rest = append(rest, depFieldsOf(keys)...)
	for i := len(rest) - 1; i > 0; i-- {
		j := r.Intn(i + 1)
		rest[i], rest[j] = rest[j], rest[i]
	}
	return append(keys, rest...)
}

// keyFields are the discriminants of the dependent fields: required enums of three members.
func keyFields() []fieldSpec {
	out := make([]fieldSpec, kindFields)
	for i := range out {
		out[i] = fieldSpec{name: fmt.Sprintf(keyFieldFmt, i), kind: kindEnum, typ: discEnum, size: len(discMembers)}
	}
	return out
}

// depFieldsOf are the optional dependent fields, one per discriminant, each an Arm of enums.
func depFieldsOf(keys []fieldSpec) []fieldSpec {
	out := make([]fieldSpec, depFields)
	for i := range out {
		out[i] = fieldSpec{name: fmt.Sprintf(depFieldFmt, i), kind: kindDep, typ: fmt.Sprintf(depTypeFmt, keys[i].name), over: keys[i].name, optional: true}
	}
	return out
}

// requiredFields are the six required fields that are no discriminant: two Ints, a String, a Bool, a Float and a Duration.
func requiredFields() []fieldSpec {
	return []fieldSpec{
		{name: fmt.Sprintf(intFieldFmt, 0), kind: kindInt, typ: types.Int32Type.String()},
		{name: fmt.Sprintf(intFieldFmt, 1), kind: kindInt, typ: types.Int32Type.String()},
		{name: fmt.Sprintf(stringFmt, 0), kind: kindString, typ: types.StringType.String()},
		{name: fmt.Sprintf(boolFmt, 0), kind: kindBool, typ: types.BoolType.String()},
		{name: fmt.Sprintf(floatFmt, 0), kind: kindFloat, typ: types.FloatType.String()},
		{name: fmt.Sprintf(durationFmt, 0), kind: kindDuration, typ: types.DurationType.String()},
	}
}

// optionalInts are the optional Int32 fields; the first defaultInts declare a default.
func optionalInts() []fieldSpec {
	out := make([]fieldSpec, plainIntFields-requiredInts)
	for i := range out {
		out[i] = optional(fieldSpec{name: fmt.Sprintf(intFieldFmt, i+requiredInts), kind: kindInt, typ: types.Int32Type.String()}, i < defaultInts, defaultInt)
	}
	return out
}

// optional makes f optional, declaring def when withDefault is set: 21 of the 81 optional fields do, as in the real
// Item (about a quarter).
func optional(f fieldSpec, withDefault bool, def string) fieldSpec {
	f.optional = true
	if withDefault {
		f.def = def
	}
	return f
}

// enumFields are the optional enum fields: twenty over a small enum each, ten over a big one each.
func enumFields() []fieldSpec {
	var out []fieldSpec
	for i, e := range enumsOf() {
		format := smallFmt
		if i >= smallEnumFields {
			format = bigFmt
		}
		out = append(out, fieldSpec{name: fmt.Sprintf(format, i+kindFields), kind: kindEnum, typ: e.name, optional: true, size: e.size})
	}
	return out
}

// enumsOf are the thirty enums of the optional enum fields, in field order.
func enumsOf() []enumSpec {
	var out []enumSpec
	for i, n := range smallEnumSizes {
		out = append(out, enumSpec{name: fmt.Sprintf(smallEnumFmt, i+kindFields), size: n})
	}
	for i, n := range bigEnumSizes {
		out = append(out, enumSpec{name: fmt.Sprintf(bigEnumFmt, i+smallEnumFields+kindFields), size: n})
	}
	return out
}

// refFields are the four optional refs: two into the table, two into the text table.
func refFields(rows int) []fieldSpec {
	var out []fieldSpec
	for i := range ownRefFields {
		out = append(out, fieldSpec{name: fmt.Sprintf(ownRefFmt, i), kind: kindRef, typ: refOwnType, optional: true, size: rows})
	}
	for i := range textRefFields {
		out = append(out, fieldSpec{name: fmt.Sprintf(textRefFmt, i), kind: kindRef, typ: refTextType, optional: true, size: textRefTarget})
	}
	return out
}

// scalarFields are the optional strings, Floats, Durations, Bools, the flag list and the nested record; the first
// defaultFloats, defaultDurations and defaultBools of their kinds declare a default.
func scalarFields() []fieldSpec {
	var out []fieldSpec
	for i := range stringFields - requiredStrings {
		out = append(out, optional(fieldSpec{name: fmt.Sprintf(stringFmt, i+requiredStrings), kind: kindString, typ: types.StringType.String()}, false, ""))
	}
	for i := range floatFields - requiredFloats {
		out = append(out, optional(fieldSpec{name: fmt.Sprintf(floatFmt, i+requiredFloats), kind: kindFloat, typ: types.FloatType.String()}, i < defaultFloats, defaultFloat))
	}
	for i := range durationFields - requiredDurations {
		out = append(out, optional(fieldSpec{name: fmt.Sprintf(durationFmt, i+requiredDurations), kind: kindDuration, typ: types.DurationType.String()}, i < defaultDurations, defaultDuration))
	}
	for i := range boolFields - requiredBools {
		out = append(out, optional(fieldSpec{name: fmt.Sprintf(boolFmt, i+requiredBools), kind: kindBool, typ: types.BoolType.String()}, i < defaultBools, defaultBool))
	}
	out = append(out, fieldSpec{name: flagsField, kind: kindFlags, typ: "[" + flagEnum + "]", optional: true})
	return append(out, fieldSpec{name: nestedField, kind: kindNested, typ: nestedType, optional: true})
}

// rowGen draws the rows of the table: one random source and, per String field, the strings it has written.
type rowGen struct {
	r      *progen.Rand
	fields []fieldSpec
	rows   int
	pools  map[string][]string
}

func newRowGen(r *progen.Rand, fields []fieldSpec, rows int) *rowGen {
	return &rowGen{r: r, fields: fields, rows: rows, pools: map[string][]string{}}
}

// entry is row i as a table entry: its key and its written fields.
func (g *rowGen) entry(i int) string {
	var parts []string
	disc := map[string]string{}
	for _, f := range g.fields {
		text, written := g.field(f, disc)
		if written {
			parts = append(parts, fmt.Sprintf(fieldFmt, f.name, text))
		}
	}
	return fmt.Sprintf(entryFmt, fmt.Sprintf(itemKeyFmt, i+1), strings.Join(parts, listSep))
}

// field is f's literal in the current row and whether the row writes it: a none is omitted, or written `none` when
// the field declares a default (omitting it would mean the default); a default is omitted. A dependent field over
// the arm c, whose type is Never, is none.
func (g *rowGen) field(f fieldSpec, disc map[string]string) (text string, written bool) {
	if f.kind == kindDep && disc[f.over] == discMembers[len(discMembers)-1] {
		return noneLit, false
	}
	if f.optional {
		u := g.r.Intn(permille)
		switch {
		case u < nonePermille:
			return noneLit, f.def != ""
		case u < nonePermille+defaultPermille && f.def != "":
			return "", false
		}
	}
	text = g.value(f)
	if f.kind == kindEnum && f.typ == discEnum {
		disc[f.name] = text
	}
	return text, true
}

// value is a random literal of f's type.
func (g *rowGen) value(f fieldSpec) string {
	switch f.kind {
	case kindInt:
		return fmt.Sprintf(intFmt, g.intOf())
	case kindEnum:
		return g.enum(f)
	case kindRef:
		return g.ref(f)
	case kindString:
		return g.str(f.name)
	case kindFloat:
		return fmt.Sprintf(floatLitFmt, g.r.Intn(floatWhole), g.r.Intn(floatFraction))
	case kindDuration:
		return g.duration()
	case kindBool:
		return g.boolean()
	case kindFlags:
		return g.flags()
	case kindNested:
		return g.nested()
	case kindDep:
		return g.dep()
	}
	return noneLit
}

// enum is a random member of f's enum: the discriminants' are named by letter.
func (g *rowGen) enum(f fieldSpec) string {
	if f.typ == discEnum {
		return discMembers[g.r.Intn(len(discMembers))]
	}
	return fmt.Sprintf(enumLitFmt, memberPrefix, g.r.Intn(f.size))
}

// intOf is a magnitude drawn per value: over the Int cells that are not none, the default ones included, 78% of one byte, 12% of two, 10% of three or four (ADR-0028 §10.1).
func (g *rowGen) intOf() int {
	switch u := g.r.Intn(permille); {
	case u < intShortDrawPermille:
		return g.r.Intn(intShortLimit)
	case u < intShortDrawPermille+intMediumDrawPermille:
		return intShortLimit + g.r.Intn(intMediumLimit-intShortLimit)
	}
	return intMediumLimit + g.r.Intn(intLongLimit-intMediumLimit)
}

// ref is a key of the table the ref names.
func (g *rowGen) ref(f fieldSpec) string {
	if f.typ == refOwnType {
		return fmt.Sprintf(itemKeyFmt, g.r.Intn(g.rows)+1)
	}
	return fmt.Sprintf(textKeyFmt, g.r.Intn(textRefTarget)+1)
}

// str is a string of field name: new one time in three, else one of those the field wrote before.
func (g *rowGen) str(name string) string {
	pool := g.pools[name]
	if len(pool) > 0 && g.r.Intn(permille) >= stringDistinctPermille {
		return pool[g.r.Intn(len(pool))]
	}
	b := make([]byte, stringMinLen+g.r.Intn(stringMaxLen-stringMinLen))
	for i := range b {
		b[i] = stringAlphabet[g.r.Intn(len(stringAlphabet))]
	}
	s := fmt.Sprintf(stringLitFmt, string(b))
	g.pools[name] = append(pool, s)
	return s
}

// duration is a whole number of seconds or of milliseconds.
func (g *rowGen) duration() string {
	if g.r.OneIn(boolChoices) {
		return fmt.Sprintf(secondsFmt, 1+g.r.Intn(durationSeconds))
	}
	return fmt.Sprintf(millisFmt, 1+g.r.Intn(durationMillis))
}

func (g *rowGen) boolean() string {
	if g.r.OneIn(boolChoices) {
		return strconv.FormatBool(true)
	}
	return strconv.FormatBool(false)
}

// flags are up to flagsMax distinct members of Flag, in order.
func (g *rowGen) flags() string {
	want := g.r.Intn(flagsMax + 1)
	var out []string
	for i := 0; i < flagMembers && len(out) < want; i++ {
		if g.r.OneIn(boolChoices) {
			out = append(out, fmt.Sprintf(enumLitFmt, flagPrefix, i))
		}
	}
	return fmt.Sprintf(flagListFmt, strings.Join(out, listSep))
}

// nested is an Inner with each of its three optional fields written half the time.
func (g *rowGen) nested() string {
	var parts []string
	for _, f := range [nestedFields]fieldSpec{{name: nestedA, kind: kindInt}, {name: nestedB, kind: kindString}, {name: nestedC, kind: kindBool}} {
		if g.r.OneIn(boolChoices) {
			parts = append(parts, fmt.Sprintf(fieldFmt, f.name, g.value(f)))
		}
	}
	return fmt.Sprintf(nestedFmt, strings.Join(parts, listSep))
}

// dep is the value of an Arm: a member of ArmA for a, of ArmB for b (both have the same members).
func (g *rowGen) dep() string {
	return fmt.Sprintf(enumLitFmt, memberPrefix, g.r.Intn(armMembers))
}

// textEntry is the text table's entry i.
func textEntry(i int) string {
	return fmt.Sprintf(entryFmt, fmt.Sprintf(textKeyFmt, i+1), fmt.Sprintf(textBodyFmt, i+1))
}
