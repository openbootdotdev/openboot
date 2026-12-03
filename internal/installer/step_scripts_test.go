package installer

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openbootdotdev/openboot/internal/config"
	"github.com/openbootdotdev/openboot/internal/ecosystem"
)

func TestApplyScripts_CheckBinSkipsInstalled(t *testing.T) {
	origLook := lookPathFn
	origRun := runScriptInDirFn
	t.Cleanup(func() {
		lookPathFn = origLook
		runScriptInDirFn = origRun
	})

	lookPathFn = func(file string) (string, error) {
		if file == "claude" {
			return "/usr/local/bin/claude", nil
		}
		return "", errors.New("not found")
	}

	var ran []string
	runScriptInDirFn = func(_, _ string, args ...string) error {
		ran = append(ran, args[len(args)-1])
		return nil
	}

	plan := InstallPlan{
		Silent:           true,
		AllowPostInstall: true,
		Scripts: []config.ScriptInstall{
			{Name: "claude", CheckBin: "claude", Cmd: "echo should-skip"},
			{Name: "other", CheckBin: "other", Cmd: "echo should-run"},
		},
	}

	require.NoError(t, applyScripts(plan, NopReporter{}))
	assert.Equal(t, []string{"echo should-run"}, ran)
}

func TestApplyScripts_SilentRequiresAllowFlag(t *testing.T) {
	origLook := lookPathFn
	origRun := runScriptInDirFn
	t.Cleanup(func() {
		lookPathFn = origLook
		runScriptInDirFn = origRun
	})

	lookPathFn = func(string) (string, error) { return "", errors.New("not found") }
	executed := false
	runScriptInDirFn = func(_, _ string, _ ...string) error {
		executed = true
		return nil
	}

	plan := InstallPlan{
		Silent:           true,
		AllowPostInstall: false,
		Scripts: []config.ScriptInstall{
			{Name: "tool", CheckBin: "tool", Cmd: "echo blocked"},
		},
	}

	require.NoError(t, applyScripts(plan, NopReporter{}))
	assert.False(t, executed, "silent mode without AllowPostInstall must skip scripts")
}

func TestApplyScripts_DryRunNeverExecutes(t *testing.T) {
	origLook := lookPathFn
	origRun := runScriptInDirFn
	t.Cleanup(func() {
		lookPathFn = origLook
		runScriptInDirFn = origRun
	})

	lookPathFn = func(string) (string, error) { return "", errors.New("not found") }
	executed := false
	runScriptInDirFn = func(_, _ string, _ ...string) error {
		executed = true
		return nil
	}

	plan := InstallPlan{
		DryRun: true,
		Silent: true,
		Scripts: []config.ScriptInstall{
			{Name: "tool", Cmd: "echo dry"},
		},
	}

	require.NoError(t, applyScripts(plan, NopReporter{}))
	assert.False(t, executed)
}

type fakeEcoRunner struct {
	available map[string]bool
	installed []string
}

func (f *fakeEcoRunner) LookPath(file string) (string, error) {
	if f.available[file] {
		return "/opt/homebrew/bin/" + file, nil
	}
	return "", errors.New("not found")
}

func (f *fakeEcoRunner) OutputContext(_ context.Context, _ string, _ ...string) (string, error) {
	return "", nil
}

func (f *fakeEcoRunner) CombinedOutputContext(_ context.Context, name string, args ...string) (string, error) {
	f.installed = append(f.installed, name+":"+args[len(args)-1])
	return "", nil
}

func TestApplyEcosystems_MissingRuntimeAndDryRun(t *testing.T) {
	fr := &fakeEcoRunner{available: map[string]bool{"uv": true}}
	t.Cleanup(ecosystem.SetRunner(fr))

	// Dry-run succeeds even if runtime is missing and runs nothing.
	err := applyEcosystems(context.Background(), InstallPlan{
		DryRun: true,
		Uv:     []string{"ruff"},
		Cargo:  []string{"ripgrep"},
	}, NopReporter{})
	require.NoError(t, err)
	assert.Empty(t, fr.installed)

	// Non-dry-run with missing cargo warns & returns error while still installing uv.
	t.Setenv("HOME", t.TempDir())
	err = applyEcosystems(context.Background(), InstallPlan{
		DryRun: false,
		Uv:     []string{"ruff"},
		Cargo:  []string{"ripgrep"},
	}, NopReporter{})
	assert.Error(t, err)
	assert.Equal(t, []string{"uv:ruff"}, fr.installed)
}
