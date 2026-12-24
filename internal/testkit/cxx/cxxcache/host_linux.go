package cxxcache

import (
	"os"
	"syscall"
)

// hostOf is the number of the file info describes, and when it last changed in any way.
func hostOf(info os.FileInfo) (number uint64, changed int64) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0
	}
	return stat.Ino, stat.Ctim.Nano()
}
