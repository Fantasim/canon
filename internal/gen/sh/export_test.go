package shgen

// Hostile is P1's fragment pool (quote_test.go's), for the run test of package shgen_test: one pool, one sentinel mark.
func Hostile() []string { return hostile() }

// SentinelMark is the text of a hostile string that stands for the sentinel directory.
const SentinelMark = sentinelMark
