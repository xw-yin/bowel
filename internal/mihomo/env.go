package mihomo

import "os"

// What a core's garbage collector starts with. It collects once garbage is
// half of what lives, not as much again, which is where most of the memory
// saved comes from. The limit is for a core that grows far past what any
// config needs. It counts all the Go runtime holds, and is no cap: a core
// that lives near it collects without pause and has little time left for
// traffic (issue 580, at 64 MiB). 10000 nodes with large rule sets live in
// some 80 MB.
const (
	memLimit = "256MiB"
	gcGrowth = "50"
)

// Env is the environment to start a core with: this process's, with the
// above where it sets none of its own.
func Env() []string {
	env := os.Environ()
	if os.Getenv("GOMEMLIMIT") == "" {
		env = append(env, "GOMEMLIMIT="+memLimit)
	}
	if os.Getenv("GOGC") == "" {
		env = append(env, "GOGC="+gcGrowth)
	}
	return env
}
