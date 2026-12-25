//go:build linux

package main

// The bounds of C's rows (ADR-0031 §5.5, DECISIONS 792): on the generated table, then, where they differ, on the real `items`.
const (
	noBound         = -1 // no caller's bound: the table names C's, and a row it lacks misses
	boundCB2        = 0.10
	boundCB2Cxx     = 2
	boundCB3        = 0.02
	boundCB3Cxx     = 1.5
	boundCB4        = 0
	boundCB5        = 64 << 10
	boundCB6        = 0
	boundCB6Context = 56
	boundCB7Mem     = 8 << 10
	boundCRow       = 1000 // nanoseconds
	boundCWalk      = 1.25
	boundCScan      = 0.8
	boundRealCB2Cxx = 0.8
	boundRealCB3Cxx = 0.8
	boundRealCWalk  = 0.5
)

// The C build of the bench (ADR-0031 §5.5): the compilers, the standard of their rows, the files and names, and the C++ compiler each is compared with.
const (
	cGCC         = "gcc"
	cClang       = "clang"
	cOpt         = "-O2"
	cLinkFlag    = "-o"
	cSourceExt   = ".c"
	cDirPrefix   = "c-"
	cDriverExe   = "driver"
	cHarnessExe  = "harness"
	cHarnessFile = "harness_c.c"
	textCHarness = "text/harness_c.c.txt"
)

// The tokens of the C harness and the C++ expressions of its scan.
const (
	tokDriver     = "@DRIVER@"
	tokContainer  = "@C@"
	tokCOpen      = "@OPEN@"
	tokCRow       = "@ROW@"
	tokCName      = "@NAME@"
	tokScan       = "@SCAN@"
	tokScratch    = "@SCRATCH@"
	tokSize       = "@SIZE@"
	cSizeFmt      = "if (!%s(f.bytes, f.len, &need, &h_err)) return 1;"
	cNoSize       = "(void)need;"
	cNoScratch    = "0"
	cOpenFmt      = "%s(c, f->bytes, f->len, &h_err)"
	cOpenSizedFmt = "open_%s(c, f, &h_err)"
	cLenFmt       = "%s(&c)"
	cOne          = "1"
	cStringKey    = "(canon_str){ .ptr = key, .len = strlen(key) }"
	cNoRow        = "    (void)c;\n    (void)key;\n    return true;"
	cRowFmt       = "    (void)key;\n    %s row;\n    %s view;\n    if (!%s(c, %s, &row)) return false;\n    %s(c, row, &view);\n    h_sink += (uint64_t)row.i_ + (uint64_t)*(const unsigned char *)&view;\n    return true;"
	cxxScanNumber = "static_cast<std::uint64_t>(r.%s())"
	cxxScanString = "static_cast<std::uint64_t>(r.%s().size())"
	cxxScanLoop   = "for (const auto& r : c.All()) sum += %s;"
)

// The planted regression (TestCPlantedOnStandIn): the file, and what is written into it.
const (
	standInCGen    = "out/data/c/binary/binary.gen.c"
	plantStdlib    = "#include <stdlib.h>\n"
	plantAlloc     = "    void *volatile planted = malloc(1u);\n    free(planted);\n"
	plantSpin      = "    for (volatile uint32_t spin = 0u; spin < 100000u; ++spin) {}\n"
	plantDirty     = "    static volatile unsigned char planted_pages[262144];\n    for (uint32_t at = 0u; at < 262144u; ++at) planted_pages[at] = 1u;\n    (void)planted_pages[0];\n"
	plantedGlob    = "data/c/items/*.gen.c"
	plantedFmt     = "PLANT %s, %s: C-scan %.4g (bound %.4g)"
	plantCursor    = "&p"
	plantOwnCursor = "&q"
	plantFills     = 6 // three stand at 0.73 to 1.07 of the open, too near the bound on a loaded machine
	plantFillFmt   = "    { const uint8_t *q = p; %s __asm__ volatile(\"\" ::: \"memory\"); }\n"
	// plantDirtyBytes is what plantDirty writes, 256 KB.
	plantDirtyBytes = 256 << 10
)

// The modes of the C programs, the keys of their lines and the walk's other argument.
const (
	modeRow      = "row"
	modeWalkmap  = "walkmap"
	modeScan3    = "scan3"
	modeArray    = "array"
	modeScan     = "scan"
	walkOpenArg  = "open"
	cOpenSuffix  = "-open"
	cAllocPrefix = modeAlloc + " "
	keyScratch   = "scratch"
	keyNeed      = "need"
	keySized     = "sized_ns"
	keyAlone     = "alone_ns"
	keyPS        = "ps"
	keyOpenNS    = "open_ns"
	keyWalkNS    = "walk_ns"
	keyViewsNS   = "views_ns"
	keyBeforeKB  = "before_kb"
	keyAfterKB   = "after_kb"
	keySizeof    = "sizeof"
	picoPerNano  = 1000.0
	tmpfsMagic   = 0x01021994
	valueItems   = "items/items"
)

// The ids of C's rows (ADR-0031 §5.5): x is against the C++ reader, o is Open alone for a value with a scratch.
const (
	idB2Open     = "B2o"
	idB2Cxx      = "B2x"
	idB2CxxOpen  = "B2xo"
	idB3Open     = "B3o"
	idB3Cxx      = "B3x"
	idB3CxxOpen  = "B3xo"
	idB4Symbols  = "B4nm"
	idB6Context  = "B6ctx"
	idCRow       = "C-row"
	idCWalk      = "C-walk"
	idCScan      = "C-scan"
	idCScanArray = "C-scan/array"
	idCScanViews = "C-scan/views"
	idCScanCxx   = "C-scan/cpp"
)

// The lines the C rows log, and the note of a run with no C emit.
const (
	cOneFmt      = "%s %dx: open and one row (%s) %v; %s the same %v"
	cWalkFmt     = "%s %dx: open alone %v, walk %v"
	cSymbolsFmt  = "%s: allocators among the reader's undefined symbols: %v"
	cTmpfsFmt    = "%s %dx: %s is on a tmpfs, B5 is unmeasured"
	cKeptFmt     = "%s %dx %s: the reader grows the heap %d bytes over %d rows, context %d bytes, takes a scratch %d, ScratchSize %d bytes, Open's stack %d bytes"
	cScanFmt     = "%s %dx: scan of 3 fields: reader %v, eager array %v, array of views %v, %s %v"
	cNotMeasured = "no C data emit for any value: C's rows are not measured"
	cReloadFmt   = "%s/%s is @reload, opened with its snapshot alone: its C rows are not measured"
	cScanSkipFmt = "%s %dx: no Int, enum and String field to scan: C-scan is not measured"
	cNoKeyFmt    = "%s %dx: %s has no key: B3 and C-row are not measured"
)
