package cruntime

// The runtime stamp (CODEGEN.md §8a.8 CS-33, DECISIONS 727): the mark the text holds in its place, and its length in hex digits.
const (
	stampMark = "@CANON_C_STAMP@"
	stampLen  = 12
)

// What Identifiers skips in C text: comments, string and character literals, a directive's name and an #include line.
const (
	lineComment = "//"
	blockOpen   = "/*"
	blockClose  = "*/"
	newline     = "\n"
	includeName = "include"
	quoteMark   = '"'
	charMark    = '\''
	escapeMark  = '\\'
	underscore  = '_'
	blank       = " "
)

// hashMark begins a C directive and a comment line of a word list under text/.
const hashMark = "#"
