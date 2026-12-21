package cruntime

// The runtime stamp (CODEGEN.md §8a.8 CS-33, DECISIONS 727): the mark the text holds in its place, and its length in hex digits.
const (
	stampMark = "@CANON_C_STAMP@"
	stampLen  = 12
)

// What Identifiers leaves out of C text besides comments and literals: a directive's name and an #include line (DECISIONS 739).
const (
	newline     = "\n"
	includeName = "include"
)

// hashMark begins a C directive and a comment line of a word list under text/.
const hashMark = "#"
