package config

import "os"

// RequireShell reports whether RequireShellEnv is set.
func RequireShell() bool { return os.Getenv(RequireShellEnv) != "" }
