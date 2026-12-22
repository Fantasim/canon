package cxxcache

import "errors"

// errUnkeyed ends a store or a lookup the package cannot prove sound; the compile then just runs.
var errUnkeyed = errors.New("cxxcache: not cacheable")
