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

// The reads of canon_c_bin.h a generated reader makes at its place p, each moving it past an item (CODEGEN.md §8a.12 CBR-04, DECISIONS 784): a row's own, whose bytes Open checked.
const (
	BinGetSigned, BinGetUnsigned = "canon_bin_get_svarint(&p)", "canon_bin_get_uvarint(&p)"
	BinGetStr, BinGetFloatFormat = "canon_bin_get_str(&p)", "canon_bin_get_f%d(&p, &%s);"
	BinGetBool, BinGetOrdinal    = "*p++ != 0u", "(uint32_t)canon_bin_get_uvarint(&p)"
	BinRowBytes                  = "canon_bin_le32(p - 4)" // of a value's one row, from its first byte
)

// Those of a handle's bytes, none of them past end: one that traps at an item which does not end by it, one that is false there and gives the item, one that steps over it.
const (
	BinTakeSigned, BinTakeUnsigned      = "canon_bin_take_svarint(&p, end)", "canon_bin_take_uvarint(&p, end)"
	BinTakeStr, BinTakeFloatFormat      = "canon_bin_take_str(&p, end)", "canon_bin_take_f%d(&p, end, &%s);"
	BinTakeOrdinalFormat, BinTakeBool   = "canon_bin_take_ordinal(&p, end, %du)", "canon_bin_take_ordinal(&p, end, 2u) != 0u"
	BinTakeBitFormat, BinPlaceFormat    = "canon_bin_take_bit(p, end, %s)", "canon_bin_place(v->b_, end, %s, %s)"
	BinNextFormat, BinNextOrdinalFormat = "canon_bin_next_%s(&p, end, &%s)", "canon_bin_next_ordinal(&p, end, %du, &%s)"
	BinNextSvarint, BinNextUvarint      = "svarint", "uvarint"
	BinNextStr, BinNextCount            = "str", "count"
	BinPassFormat                       = "canon_bin_pass(&p, end, %s)"
	BinPassVarint, BinPassStr           = "canon_bin_pass_varint(&p, end)", "canon_bin_pass_str(&p, end)"
)

// The variants of E8154 a generated reader refuses with (BINARY.md §6.6), whose texts diag holds, as canon_bin_code's enumerators name them, CANON_BIN_ aside (CBR-09), and what starts a site's place in one.
const (
	BinVariantValue, BinVariantByteLength, BinVariantElementCount = "VALUE", "BYTE_LENGTH", "ELEMENT_COUNT"
	BinVariantAbsentBit, BinVariantNeverPresent                   = "ABSENT_BIT", "NEVER_PRESENT"
	BinVariantNoneArg, BinVariantArmMismatch                      = "NONE_ARG", "ARM_MISMATCH"
	BinVariantNoEntry, BinVariantUnknownValue                     = "NO_ENTRY", "UNKNOWN_VALUE"
	BinVariantMember, BinVariantSelector, BinVariantArm           = "MEMBER", "SELECTOR", "ARM"
	BinVariantLiteral, BinVariantKeyField, BinVariantCodeField    = "LITERAL", "KEY_FIELD", "CODE_FIELD"
	BinSitePlace, BinFnMark                                       = "{site", "$"
)

// The checks of a row (CODEGEN.md §8a.12 CBR-02): the places the reader c is at, what it reads, a Float outside its refinement, a Bool's name.
const (
	BinOffsetCall, BinAreaAt, BinBackFormat         = "canon_bin_offset(c)", "(uint32_t)(bits - c->file)", "canon_bin_offset(c) - %du"
	BinItemBool, BinItemF64, BinItemF32, BinItemStr = "byte01", "f64", "f32", "str"
	BinOutsideFormat, BinFloatBitsFormat            = "%[1]s(canon_bin_le%[2]d(c->p - %[3]d), %[4]s, %[5]s)", "UINT%d_C(0x%x)"
	BinBoolNameFormat                               = "canon_str_of(%s != 0u ? \"true\" : \"false\")"
)

// The most stack an open takes (CBR-07), a bound over every reference row at -O2 and -Os, frames and return addresses, each beside the most the data fixtures and the long packages take there.
const (
	BinStackOpen   = 704 // the open and the runtime below it: 544 measured, and 720 with a row's checks compiled into it, a level more (gcc x86-64 -O2)
	BinStackLevel  = 160 // one function checking a class or a part of it, its kept words aside: 128 measured, and 144 in a part of a hundred fields (gcc x86-64 -Os)
	BinStackCopies = 2   // what a class keeps for its notes: once in its array, once where gcc and clang spill it
	BinStackLoop   = 64  // what one loop inside another keeps
	BinStackHead   = 56  // a canon_bin_head on LP64, one kept for each file a snapshot opens
	BinStackFiles  = 224 // the snapshot's functions above those reading one file, its heads aside: 200 measured (clang x86-64 -O2)
	BinPlainBytes  = 128 // kept words past which clang zeroes them with a call (CBR-13)
)

// A data value's container and accessors (CBR-01, CBR-03, CBR-04): its members and the places of a checked head they hold, its open's words, its accessors' arguments and reads.
const (
	BinMemberPrefix                                        = "v->"
	BinHeadHead, BinHeadRows, BinHeadDir                   = "h->head", "h->k.rows", "h->dir"
	BinHeadKeys, BinHeadText, BinHeadOrder, BinHeadRetired = "h->k.keys", "h->k.text", "h->k.order", "h->retired"
	BinOpenParams, BinOpenArgs                             = "%s *v, const uint8_t *bytes, size_t len, canon_bin_error *err", "v, bytes, len, err"
	BinOpenScratchParams, BinOpenScratchArgs               = "%s *v, const uint8_t *bytes, size_t len, uint32_t *scratch, size_t scratch_bytes, canon_bin_error *err", "v, bytes, len, scratch, scratch_bytes, err"
	BinExpectFormat, BinIDArg, BinReadsMark                = "{%s, %s, %du, (uint8_t)%s, (uint8_t)%s}", "&id", "@reads@"
	BinJudgeRowFormat, BinHeadKeysArg, BinRowFirstArg      = "            if (!%s(&c%s)) return false;\n", "&h->k", "&key"
	BinEnterRow                                            = "            if (!canon_bin_enter(&c)) return false;\n"
	BinFindArgs, BinGetArgs, BinFindStr, BinFindInt        = "v, key, out", "v, id", "canon_bin_find_str", "canon_bin_find_int"
	BinKeysDecl, BinKeysSetFormat, BinOrdinalOfFormat      = "    canon_bin_keys k;\n", "%s(v, &k);", "(int64_t)%s(%s)"
	BinRowKeyStr, BinRowKeyInt                             = "canon_bin_key_str(&k, row.i_)", "canon_bin_key_int(&k, row.i_)"
	BinRowRetired                                          = "canon_bin_bit(v->b_ + v->retired_, row.i_)"
)

// The snapshot of a data emit's @reload values (CODEGEN.md §5.11, §8a.12 CBR-14): its open's and its scratch size's parameters and arguments, a head's bytes, a head's key column among those its row checks are passed.
const (
	BinSnapshotParams, BinSnapshotArgs               = "%s *s, const %s *in, canon_bin_error *err", "s, in, err"
	BinSnapshotScratchParams, BinSnapshotScratchArgs = "%s *s, const %s *in, uint32_t *scratch, size_t scratch_bytes, canon_bin_error *err", "s, in, scratch, scratch_bytes, err"
	BinSnapshotSizeParams, BinSnapshotSizeArgs       = "const %s *in, size_t *need, canon_bin_error *err", "in, need, err"
	BinHeadBytes, BinHeadsKeysFormat                 = "h->k.b", "&heads[%d].k"
)

// C names' own parts: a count's and a code index's words, reference layout's d_, the include guard's ends (CODEGEN.md §3.3 CN-02, §3.5 CN-08), C's reserved shapes (_X, __ and C17 §7.31's library shapes) and the word CN-01 keeps for canon.
const (
	CCount, CLiveCount, COrdinalOfCode = "Count", "LiveCount", "OrdinalOfCode"
	CDetail, CGuardStart, CGuardEnd    = "d", "CANON_C_GEN_", "_H"
	CReservedPattern                   = `^(_[A-Z]|E[0-9A-Z]|(is|to|str|mem|wcs)[a-z])|__`
	CMemberPattern                     = `^_[A-Z]|__` // the shapes CN-06's appended _ cannot clear (DECISIONS 746 (1))
	CCanon                             = "canon"
)

// The texts and refusals of a reader (CBR-13): a text's place, a refusal's row, the bytes past which their offsets take 32 bits, a define table's arguments.
const (
	BinTextFormat, BinTextMemberFormat, BinTextValueFormat = "%s(%du)", "char t%d[%d];", "%s,"
	BinRefusalFormat                                       = "{CANON_BIN_%s, %du, %du, %du},"
	BinWideTexts                                           = 65535
	BinDefineArgs                                          = "%[1]s.value, %[1]s.ends, %[1]s.text, %[2]du"
)
