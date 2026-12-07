//go:build !race

package binwire_test

// raceOn reports a build with the race detector, whose allocations are counted as the program's.
const raceOn = false
