package config

import "os"

// RequireCC reports whether RequireCCEnv is set.
func RequireCC() bool { return os.Getenv(RequireCCEnv) != "" }
