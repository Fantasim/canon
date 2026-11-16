package genflag

// Seed is the flag of a generator's splitmix64 seed, SeedUsage its usage text.
const (
	Seed      = "seed"
	SeedUsage = "the splitmix64 seed"
)

// Out is the flag of the directory a generator writes its project into, OutUsage its usage text.
const (
	Out      = "out"
	OutUsage = "the directory to write the project into; refused if it already exists and holds files"
)
