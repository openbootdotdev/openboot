package ecosystem

import (
	"context"
	"os/exec"
	"sync"

	"github.com/openbootdotdev/openboot/internal/system"
)

// Runner is the swappable command executor for ecosystem managers.
// Default delegates to internal/system; tests swap it with a fake to avoid fork/exec.
type Runner interface {
	LookPath(file string) (string, error)
	OutputContext(ctx context.Context, name string, args ...string) (string, error)
	CombinedOutputContext(ctx context.Context, name string, args ...string) (string, error)
}

type execRunner struct{}

func (execRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (execRunner) OutputContext(ctx context.Context, name string, args ...string) (string, error) {
	return system.RunCommandOutputContext(ctx, name, args...)
}

func (execRunner) CombinedOutputContext(ctx context.Context, name string, args ...string) (string, error) {
	return system.RunCommandSilentContext(ctx, name, args...)
}

var (
	runnerMu sync.RWMutex
	runner   Runner = execRunner{}
)

func currentRunner() Runner {
	runnerMu.RLock()
	defer runnerMu.RUnlock()
	return runner
}

// SetRunner replaces the runner for tests and returns a restore function.
func SetRunner(r Runner) (restore func()) {
	runnerMu.Lock()
	prev := runner
	runner = r
	runnerMu.Unlock()
	return func() {
		runnerMu.Lock()
		runner = prev
		runnerMu.Unlock()
	}
}
