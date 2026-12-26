package libfuzz

import "time"

const (
	// Jobs is the default count of jobs and workers (libFuzzer reads -workers only with -jobs).
	Jobs = 2
	// timeoutSeconds and rssLimitMB are -timeout and -rss_limit_mb.
	timeoutSeconds, rssLimitMB = 10, 2048
	// Margin is how long past its time the fuzzer may take to wind down before it is killed.
	Margin = 2 * time.Minute
	// tailBytes is how much of a report a failing run shows.
	tailBytes = 4096
)

// The names under a work directory, and libFuzzer's flags.
const (
	corpusName   = "corpus"
	seedsName    = "seeds"
	logGlob      = "fuzz-*.log"
	maxLenFlag   = "-max_len="
	timeoutFlag  = "-timeout="
	rssFlag      = "-rss_limit_mb="
	jobsFlag     = "-jobs="
	workersFlag  = "-workers="
	totalFlag    = "-max_total_time="
	statsFlag    = "-print_final_stats=1"
	artifactFlag = "-artifact_prefix="
	dictFlag     = "-dict="
	mergeFlag    = "-merge=1"
	logHeadFmt   = "--- %s\n%s\n"
	failureFmt   = "libFuzzer: %v\n%s"
	runFmt       = "%s: %w"
)
