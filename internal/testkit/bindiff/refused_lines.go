package bindiff

import "strings"

// RefusedLine is a line of a value of a snapshot that a driver cannot go on with, what is wrong with it, and what the driver says on stderr before it exits 1.
type RefusedLine struct{ Name, Line, Err string }

// RefusedLines are such lines, each made from r, a good request of two values at least, by one fault (ADR-0031 §5.2); unread, other and noPath are the driver's texts for a file it cannot read, for a name that is of no value of the snapshot or was given before, and for a word that names no file.
func (r Request) RefusedLines(unread, other, noPath string) []RefusedLine {
	first, others, _ := strings.Cut(r.With, reqSep)
	name, path, _ := strings.Cut(first, withMark)
	rest := strings.Fields(others)
	own, none, gone := r.Value+reqSep+r.Path, name+name, path+name
	line := func(what string, words []string, at, why string) RefusedLine {
		return RefusedLine{what, strings.Join(append([]string{own}, words...), reqSep) + lineEnd, at + pathSep + why + lineEnd}
	}
	return []RefusedLine{
		line("the file of a value missing", rest, "", unread),
		line("a file that is not there", append([]string{name + withMark + gone}, rest...), gone, unread),
		line("a file of no value of it", []string{r.With, none + withMark + path}, none, other),
		line("another's file twice", []string{r.With, first}, name, other),
		line("its own file twice", []string{r.With, r.Value + withMark + r.Path}, r.Value, other),
		line("a file of no name", []string{r.With, path}, path, noPath),
	}
}
