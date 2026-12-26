//go:build !race

package edit

// raceOn reports a build with the race detector, under which a timed run is some ten times longer (timed).
const raceOn = false
