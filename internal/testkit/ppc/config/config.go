package config

import "os"

// All reports whether AllEnv is set.
func All() bool { return os.Getenv(AllEnv) != "" }
