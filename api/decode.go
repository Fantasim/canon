package canon

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"time"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/workspace"
)

// DecodeOptions selects what Decode checks (API.md §13.3).
type DecodeOptions struct {
	Packages []string // selectors (R1); none = all
}

// DecodeResult is what Decode found (API.md §13.3).
type DecodeResult struct {
	Check    *CheckResult // the check's findings, and E8154 when the file does not decode
	File     string       // the file: a display path under the project or a root, else as given
	Schema   string       // the file's schema identifier, "" when it has none
	Package  string       // the matched value's package, "" when none
	Value    string       // the matched value, "" when none
	Document []byte       // the WIRE.md §8.2 document of the value; nil when Check has an error
}

// Decode is `canon decode` (CLI.md §3.20): a shared read (S8) that writes nothing; a file that cannot be read is a *PathError wrapping ErrBadPath (rules DC1-DC3).
func (p *Project) Decode(ctx context.Context, file string, o DecodeOptions) (res *DecodeResult, err error) {
	defer recoverInternal(&err)
	start := time.Now()
	s, err := p.read(ctx)
	if err != nil {
		return nil, err
	}
	key := workspace.Key(opDecode, o.Packages, file)
	r, err := share(ctx, s, key, func(ctx context.Context) (*build.DecodeResult, error) {
		return decodeOn(ctx, s, file, o.Packages)
	})
	if err != nil {
		return nil, err
	}
	res = decodeResultOf(r, time.Since(start))
	if res.Check.Revision, err = p.revision(ctx, s); err != nil {
		return nil, err
	}
	return res, nil
}

// decodeOn is the build's decode on s, an unreadable file as *PathError (rule DC1); any other error is share's to map.
func decodeOn(ctx context.Context, s *workspace.Snapshot, file string, selectors []string) (*build.DecodeResult, error) {
	b := s.Build()
	r, err := b.Decode(ctx, file, selectors)
	if errors.Is(err, build.ErrBadFile) {
		return nil, &PathError{Op: -1, Path: file, Err: ErrBadPath, Detail: unreadableDetail(b, file, err)}
	}
	return r, err
}

// unreadableDetail says why file could not be read (rule DC1): no place on disk, missing, a directory, else unreadable; never a path.
func unreadableDetail(b *build.Project, file string, cause error) string {
	abs, ok := b.Abs(file)
	if !ok {
		return detailNoPlace
	}
	if errors.Is(cause, fs.ErrNotExist) {
		return detailMissing
	}
	if info, err := b.FS().Stat(abs); err == nil && info.IsDir() {
		return detailDirectory
	}
	return detailUnreadable
}

// decodeResultOf is r in the API's form; the result may be shared with another call (S8), so the document is copied.
func decodeResultOf(r *build.DecodeResult, d time.Duration) *DecodeResult {
	return &DecodeResult{
		Check:    checkResultOf(*r.Check, d),
		File:     r.File,
		Schema:   r.Schema,
		Package:  r.Package,
		Value:    r.Value,
		Document: bytes.Clone(r.Document),
	}
}
