package benchkit

import "time"

// HelperEnv, set, makes a test binary the RSS helper (Main).
const HelperEnv = "CANON_BENCHKIT_RSS_HELPER"

const (
	loadAvgPath = "/proc/loadavg"
	cpuModelKey = "model name"
	loadFields  = 3 // the 1, 5 and 15 minute averages
	unknownCPU  = "unknown CPU"
	machineFmt  = "machine: %s, %d cores, load average %s"
	cpuSep      = ":"
	fieldSep    = " "
)

const (
	canonBin  = "canon"
	canonPath = "./cmd/canon"
	goBinEnv  = "GOBIN="
	goModName = "go.mod"
)

const (
	hashNameFmt   = "%s\n"
	hiddenPrefix  = "."
	strayStateFmt = "canon left %s/%s, not the state directory %s the bench clears: its commands would not start cold"
)

const (
	reportFD     = 3 // the first of cmd.ExtraFiles
	reportName   = "rss-report"
	helperArgs   = 2 // the command's path and its argv[0]
	rssSep       = " "
	envSep       = "="
	decimal      = 10
	rssBits      = 64
	rssFields    = 3 // KiB, ns, signal
	signalField  = 2
	exitSignaled = 3 // the helper's exit when its command was killed by a signal
	exitFail     = 1
	exitUsage    = 2
	rssUnit      = 1024 // ru_maxrss is in KiB on Linux
	waitDelay    = 10 * time.Second
	helperValue  = "1"
)
