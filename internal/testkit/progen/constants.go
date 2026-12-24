package progen

const (
	projectDir = "/p" // where Run places a project in its file system
	rootDir    = "/"
	currentDir = "."

	findingFormat = "%s %s:%d:%d"
	panicFormat   = "panic: %v\n%s"

	// halves is ddmin's split factor.
	halves     = 2
	shrinkFile = "shrink.canon"

	keySuite     = "suite"
	keyName      = "name"
	keyCase      = "case"
	keySeed      = "seed"
	keySig       = "sig"
	keyOpen      = "open"
	keyBorn      = "born"
	keyGuard     = "guard"
	keyLeft      = "left"
	keyPackages  = "packages"
	keyLayers    = "layers"
	keyWant      = "want"
	keyNote      = "failure"
	keyLink      = "link" // one header line per symbolic link: its path, then its target
	fieldSep     = " "
	headerFormat = "%s %s\n"
	decimal      = 10
	seedBits     = 64
)

// headerKeys are the keys of a counterexample's header, in the order Format writes them.
var headerKeys = []string{keySuite, keyName, keyCase, keySeed, keyOpen, keyBorn, keyGuard, keyLeft, keySig, keyPackages, keyLayers, keyWant, keyNote}
