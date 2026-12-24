package rng

// splitmix64's constants.
const (
	mixGamma  uint64 = 0x9e3779b97f4a7c15
	mixA      uint64 = 0xbf58476d1ce4e5b9
	mixB      uint64 = 0x94d049bb133111eb
	drawBytes        = 8 // a draw's bytes, read for its low bits
)
