// Package benchkit is the support the opt-in benches share (benchgen, vectorgen): the flag names
// of a generator, the canon build, the machine line and a measured run (wall time and the peak
// resident set of the largest process) that reports the command's own memory, never the test's.
package benchkit
