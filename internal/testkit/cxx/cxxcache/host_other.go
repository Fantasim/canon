//go:build !linux

package cxxcache

import "os"

// hostOf is not asked for off Linux, which the cache does not serve.
func hostOf(os.FileInfo) (number uint64, changed int64) { return 0, 0 }
