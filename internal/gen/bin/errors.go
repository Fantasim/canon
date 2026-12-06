package bingen

import "errors"

// What Generate refuses instead of reporting a finding.
var (
	// ErrEmit is a nil package or emit, or an emit whose target is not bin.
	ErrEmit = errors.New("bingen: not a bin emit")
	// ErrValues is a values list naming no public value of the package, or one twice.
	ErrValues = errors.New("bingen: values do not select public values once each")
	// ErrSchema is a Value.Schema other than the fingerprint of the file written for it.
	ErrSchema = errors.New("bingen: Value.Schema differs from its file")
	// ErrFn is a stored export fn without its stored results.
	ErrFn = errors.New("bingen: export fn without its stored results")
	// ErrInternal is any refusal of the encoder but the file-size limit: check judges the other limits before build.
	ErrInternal = errors.New("bingen: internal error")
)
