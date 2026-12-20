//go:build race

package progen_test

// raceScale multiplies the child and replay time limits: a -race child is several times slower, and the race step shares its CPUs with other packages.
const raceScale = 5
