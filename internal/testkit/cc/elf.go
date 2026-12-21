package cc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// hostProbes caches hostReason's answer for each compiler and readelf pair.
var (
	hostMu     sync.Mutex
	hostProbes = map[string]string{}
)

// hostReason is why this Linux host's objects are not ELF files readelf reads, or "" when they are; cached per process.
func hostReason(gcc, readelf string) string {
	hostMu.Lock()
	defer hostMu.Unlock()
	key := gcc + keySep + readelf
	if reason, ok := hostProbes[key]; ok {
		return reason
	}
	reason := objectReason(gcc, readelf)
	hostProbes[key] = reason
	return reason
}

// objectReason compiles a trivial object with gcc and has readelf read its header: what failed, or "".
func objectReason(gcc, readelf string) string {
	dir, err := os.MkdirTemp("", elfDirPattern)
	if err != nil {
		return fmt.Sprintf(notReadFmt, err, "")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := os.WriteFile(filepath.Join(dir, probeSource), []byte(probeText), filePerm); err != nil {
		return fmt.Sprintf(notReadFmt, err, "")
	}
	if out, err := compile(dir, gcc, compileOnly, outFlag, probeObject, probeSource); err != nil {
		return fmt.Sprintf(notReadFmt, err, out)
	}
	out, err := cxx.Output(&exec.Cmd{Path: readelf, Args: []string{readelf, readelfHeader, filepath.Join(dir, probeObject)}})
	if err != nil {
		return fmt.Sprintf(notReadFmt, err, out)
	}
	return ""
}
