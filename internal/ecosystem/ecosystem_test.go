package ecosystem

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRunner struct {
	available map[string]bool
	outputFn  func(name string, args ...string) (string, error)
	combFn    func(name string, args ...string) (string, error)
	calls     []string
}

func (f *fakeRunner) LookPath(file string) (string, error) {
	if f.available != nil && f.available[file] {
		return "/usr/local/bin/" + file, nil
	}
	return "", errors.New("not found")
}

func (f *fakeRunner) OutputContext(_ context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if f.outputFn != nil {
		return f.outputFn(name, args...)
	}
	return "", nil
}

func (f *fakeRunner) CombinedOutputContext(_ context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if f.combFn != nil {
		return f.combFn(name, args...)
	}
	return "", nil
}

func TestParsers(t *testing.T) {
	t.Run("ParseBunList", func(t *testing.T) {
		out := "/Users/dev/.bun/install/global node_modules (3)\n├── @openai/codex@0.1.0\n├── prettier@3.3.0\n└── bun@1.1.0\n"
		assert.Equal(t, []string{"@openai/codex", "prettier"}, ParseBunList(out))
	})

	t.Run("ParseUvToolList", func(t *testing.T) {
		out := "ruff v0.8.0\n- ruff\nhttpie v3.2.4\n- http\n- https\n"
		assert.Equal(t, []string{"ruff", "httpie"}, ParseUvToolList(out))
		assert.Empty(t, ParseUvToolList("No tools installed\n"))
	})

	t.Run("ParseCargoList", func(t *testing.T) {
		out := "ripgrep v14.1.0:\n    rg\nlocal-tool v0.1.0 (/Users/dev/src/local):\n    local-tool\nbat v0.24.0:\n    bat\n"
		assert.Equal(t, []string{"ripgrep", "bat"}, ParseCargoList(out))
	})

	t.Run("ParseGoVersionM", func(t *testing.T) {
		valid := "/Users/dev/go/bin/air: go1.24.0\n\tpath\tgithub.com/air-verse/air\n\tmod\tgithub.com/air-verse/air\tv1.61.5\th1:abc\n"
		assert.Equal(t, "github.com/air-verse/air", ParseGoVersionM(valid))

		devel := "/Users/dev/go/bin/mytool: go1.24.0\n\tpath\tgithub.com/me/mytool\n\tmod\tgithub.com/me/mytool\t(devel)\n"
		assert.Empty(t, ParseGoVersionM(devel))

		local := "/Users/dev/go/bin/cmd: go1.24.0\n\tpath\tcommand-line-arguments\n\tmod\tlocal/cmd\tv1.0.0\n"
		assert.Empty(t, ParseGoVersionM(local))
	})
}

func TestManagers_InstallAndDryRun(t *testing.T) {
	fr := &fakeRunner{
		available: map[string]bool{"bun": true, "uv": true, "cargo": true, "go": true},
		combFn: func(name string, args ...string) (string, error) {
			if len(args) > 0 && args[len(args)-1] == "fail-pkg" {
				return "err", errors.New("boom")
			}
			return "ok", nil
		},
	}
	t.Cleanup(SetRunner(fr))

	ctx := context.Background()

	// Dry-run executes zero commands.
	for _, mgr := range All() {
		installed, err := mgr.Install(ctx, []string{"pkg-a"}, true)
		require.NoError(t, err)
		assert.Equal(t, []string{"pkg-a"}, installed)
		require.NoError(t, mgr.Uninstall(ctx, []string{"pkg-a"}, true))
	}
	assert.Empty(t, fr.calls)

	// Real install with partial failure returns installed subset + error.
	installed, err := Uv().Install(ctx, []string{"ruff", "fail-pkg"}, false)
	assert.Error(t, err)
	assert.Equal(t, []string{"ruff"}, installed)

	// Go install appends @latest.
	installed, err = Go().Install(ctx, []string{"github.com/air-verse/air"}, false)
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com/air-verse/air"}, installed)
	assert.Contains(t, fr.calls, "go install github.com/air-verse/air@latest")
}

func TestGoManager_ListAndUninstall(t *testing.T) {
	binDir := t.TempDir()
	airPath := filepath.Join(binDir, "air")
	localPath := filepath.Join(binDir, "localtool")
	require.NoError(t, os.WriteFile(airPath, []byte("#!/bin/sh\n"), 0755))
	require.NoError(t, os.WriteFile(localPath, []byte("#!/bin/sh\n"), 0755))

	fr := &fakeRunner{
		available: map[string]bool{"go": true},
		outputFn: func(name string, args ...string) (string, error) {
			if len(args) == 2 && args[0] == "env" && args[1] == "GOBIN" {
				return binDir, nil
			}
			if len(args) == 3 && args[0] == "version" && args[1] == "-m" {
				if args[2] == airPath {
					return "path\tgithub.com/air-verse/air\nmod\tgithub.com/air-verse/air\tv1.61.5\n", nil
				}
				return "path\tgithub.com/me/local\nmod\tgithub.com/me/local\t(devel)\n", nil
			}
			return "", nil
		},
	}
	t.Cleanup(SetRunner(fr))

	ctx := context.Background()
	pkgs, err := Go().List(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com/air-verse/air"}, pkgs)

	require.NoError(t, Go().Uninstall(ctx, []string{"github.com/air-verse/air"}, false))
	_, err = os.Stat(airPath)
	assert.True(t, os.IsNotExist(err), "matched go binary should be removed")
	_, err = os.Stat(localPath)
	assert.NoError(t, err, "unmatched binary must not be removed")
}

func TestRefreshPATH_NoPanic(t *testing.T) {
	RefreshPATH()
	assert.NotNil(t, ByName("bun"))
	assert.NotNil(t, ByName("uv"))
	assert.NotNil(t, ByName("cargo"))
	assert.NotNil(t, ByName("go"))
	assert.Nil(t, ByName("unknown"))
}
