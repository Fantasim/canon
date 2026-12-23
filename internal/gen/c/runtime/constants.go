package cruntime

// The runtime stamps (CODEGEN.md §8a.8 CS-33, §8a.12 CBR-12; DECISIONS 727, 773): the marks the texts hold in the place of canon_c.h's and of the binary runtime's, and a stamp's length in hex digits.
const (
	stampMark    = "@CANON_C_STAMP@"
	binStampMark = "@CANON_C_BIN_STAMP@"
	stampLen     = 12
)

// What Identifiers leaves out of C text besides comments and literals: a directive's name and an #include line (DECISIONS 739).
const (
	newline     = "\n"
	includeName = "include"
)

// hashMark begins a C directive and a comment line of a word list under text/.
const hashMark = "#"

// The words of C names (CODEGEN.md §3.3 CN-02, CN-05, CN-11; DECISIONS 678, 722): gen/c writes every name from the plan and these, declaring none of its own.
const (
	CToName, CToWire, CFromWire      = "ToName", "ToWire", "FromWire"
	CIsRetired, CMember, CLiveMember = "IsRetired", "Member", "LiveMember"
	CFromCode, CToPosition, CView    = "FromCode", "ToPosition", "View"
	CKind, CBranch, CID              = "Kind", "Branch", "Id"
	CLen, CAt, CReadAt               = "Len", "At", "ReadAt"
	CGet, CGetID, CFind              = "Get", "GetId", "Find"
	CFindBy, CKey, CRetired          = "FindBy", "Key", "Retired"
	CRead, CReadRec, CBegin          = "Read", "ReadRec", "Begin"
	CNext, CKeyAt, CValueAt          = "Next", "KeyAt", "ValueAt"
	CReadValueAt, CAtValue, CGetKind = "ReadValueAt", "AtValue", "GetKind"
	CAs, CValue, CRow                = "As", "Value", "Row"
	CElem, CCell, CResult            = "Elem", "Cell", "Result"
)

// The names C prototypes and views write beside the plan's words (CODEGEN.md §8a.5 CS-11, §8a.6 CS-20, CS-21, §8a.7 CS-26; DECISIONS 747 (8)): the prototypes' own parameters, the stamp mark and the pool of the reference layout, a view's fixed members.
const (
	CParamEval, CParamView, CParamRow     = "ev", "v", "row"
	CParamCells, CStampMark, CPool        = "cells", "_L", "pool"
	CMemberAs, CMemberKind, CMemberBranch = "as", "kind", "branch"
	CMemberHas                            = "has_"
)

// The parameters and locals the generated C writes beside the prototype words (DECISIONS 748 (6)): a FromWire's and a FromCode's parameters, a position, an index, a view reader's view; a search's bounds, probe, position and comparison, a scan's count.
const (
	CParamWire, CParamOut, CParamCode = "wire", "out", "code"
	CParamPos, CParamIndex            = "p", "i"
	CLocalProbe, CLocalAt             = "probe", "at"
	cParamViewOf                      = "view"
	cLocalLo, cLocalHi                = "lo", "hi"
	cLocalCmp, cLocalSeen             = "c", "seen"
)

// The parameters and locals of baked accessors (DECISIONS 748 (6)): a list's and a map's handle, a key, a map's value, an
// id, a recursive record's handle, a cursor, a row handle, an element's row; a row handle's and a container's one member.
const (
	CParamList, CParamMap, CParamKey  = "l", "m", "key"
	CParamValue, CParamID, CParamRec  = "value", "id", "h"
	CParamCursor, CLocalRow, CLocalEl = "cur", "r", "e"
	CMemberRow, CMemberReserved       = "i_", "reserved_"
)

// The names a data emit adds (CODEGEN.md §3.3 CN-03, CN-05, §5.11, §8a.12 CBR-01; DECISIONS 769, 772): a value's open and its scratch size, the snapshot of the @reload values and the struct of their files' bytes, the end of that struct's length members, and the end of a define table's name (§5.8, DECISIONS 779 (4)).
const (
	COpen, CScratchSize       = "Open", "ScratchSize"
	CSnapshot, CSnapshotBytes = "Snapshot", "SnapshotBytes"
	CMemberLen, CDefines      = "_len", "Defines"
)

// The members of a data emit's containers (CODEGEN.md §3.5 CN-08, §8a.12; DECISIONS 781 (2)): the file's bytes, its head and its row count, the rows' directory, the key column or a String one's ends and bytes, the keys' order, the retired rows.
const (
	CMemberBytes, CMemberHead, CMemberRows        = "b_", "head_", "rows_"
	CMemberDir, CMemberKeys, CMemberKeyEnds       = "dir_", "keys_", "key_ends_"
	CMemberKeyBytes, CMemberOrder, CMemberRetired = "key_bytes_", "order_", "retired_"
)

// The parameters of a data emit's open and scratch size prototypes (CODEGEN.md §5.11, §8a.12 CBR-01; DECISIONS 748 (6)): a file's bytes and their count, the caller's scratch and its bytes, the peak found, the refusal, a snapshot and its files.
const (
	CParamBytes, CParamLen            = "bytes", "len"
	CParamScratch, CParamScratchBytes = "scratch", "scratch_bytes"
	CParamNeed, CParamErr             = "need", "err"
	CParamSnapshot, CParamFiles       = "s", "in"
)

// C names' own parts: a count's and a code index's words, reference layout's d_, the include guard's ends (CODEGEN.md §3.3 CN-02, §3.5 CN-08), C's reserved shapes (_X, __ and C17 §7.31's library shapes) and the word CN-01 keeps for canon.
const (
	CCount, CLiveCount, COrdinalOfCode = "Count", "LiveCount", "OrdinalOfCode"
	CDetail, CGuardStart, CGuardEnd    = "d", "CANON_C_GEN_", "_H"
	CReservedPattern                   = `^(_[A-Z]|E[0-9A-Z]|(is|to|str|mem|wcs)[a-z])|__`
	CMemberPattern                     = `^_[A-Z]|__` // the shapes CN-06's appended _ cannot clear (DECISIONS 746 (1))
	CCanon                             = "canon"
)
