// Package fnsize measures the functions of generated Go, C++ and TypeScript text: for each
// function its name, the lines of its body and its top-level statements.
//
// Go goes through go/parser; C++ and TypeScript through small tokenizers that skip comments,
// strings, raw strings, template literals and preprocessor lines. A nested function is part of
// the outer one. A source it cannot read is an error, never a skipped function.
//
// Not seen: a TypeScript arrow with an expression body, a function a macro declares.
// ForeignReaders walks a generated tree for the foreign readers of the 750-line trigger.
package fnsize
