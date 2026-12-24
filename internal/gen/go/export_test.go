package gogen

import "github.com/fantasim/canonlang/internal/ir"

// The causes of the dependent-type refusals, which tests match with errors.Is (go.md §3: never an error's text).
var (
	ErrDependentNoDisc   = errDependentNoDisc
	ErrDependentDisc     = errDependentDisc
	ErrDependentNested   = errDependentNested
	ErrDependentValue    = errDependentValue
	ErrDependentNoBranch = errDependentNoBranch
	ErrDependentNever    = errDependentNever
	ErrDependentUnion    = errDependentUnion
)

// GenerateWithPartLines is Generate with a smaller line budget of a function's body, so a test cuts a small package into parts (CODEGEN.md §2.11, DECISIONS 435).
func GenerateWithPartLines(p *ir.Package, e *ir.Emit, partLines int) ([]ir.File, error) {
	return generate(p, e, partLines)
}

// The texts of the control-flow refusals (CODEGEN.md §5.10): TestControlMalformed compares each case's whole error with the one its guard writes, so a case never passes on an earlier refusal.
const (
	MatchOnFormat      = matchOnFormat
	NoClauseFormat     = noClauseFormat
	NoBodyFormat       = noBodyFormat
	OutsideFormat      = outsideFormat
	AfterDefaultFormat = afterDefaultFormat
	RepeatedFormat     = repeatedFormat
	UnlabelledFormat   = unlabelledFormat
	NoLocalFormat      = noLocalFormat
	MemberFormat       = memberFormat
	BreakWord          = breakWord
	ContinueWord       = continueWord
)

// The texts of the structured-value refusals (CODEGEN.md §5.10; DECISIONS 524-527).
const (
	OptionalFormat   = optionalFormat
	NoOptionalFormat = noOptionalFormat
	RecordFormat     = recordFormat
	FieldIndexFormat = fieldIndexFormat
	ForOverFormat    = forOverFormat
	NoSelfFormat     = noSelfFormat
)

// KindText and QName name a kind and a type as the refusals print them.
var (
	KindText = kindText
	QName    = qname
)

// The texts of the binary driver's own failures (ADR-0028 §9.6).
const (
	DriverUnknownText = driverUnknownText
	DriverModeText    = driverModeText
	DriverNoPathText  = driverNoPathText
	DriverUnreadText  = driverUnreadText
	DriverOtherText   = driverOtherText
	DriverFaultText   = driverFaultText
)
