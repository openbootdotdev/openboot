package snapshot

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCaptureUserBins(t *testing.T) {
	binDir := t.TempDir()

	claudePath := filepath.Join(binDir, "claude")
	require.NoError(t, os.WriteFile(claudePath, []byte("#!/bin/sh\n"), 0755))

	managedPath := filepath.Join(binDir, "codex")
	require.NoError(t, os.WriteFile(managedPath, []byte("#!/bin/sh\n"), 0755))

	nonExecPath := filepath.Join(binDir, "readme")
	require.NoError(t, os.WriteFile(nonExecPath, []byte("not executable"), 0644))

	origDirs := userBinDirsFn
	origIndex := loadCaskIndexFn
	t.Cleanup(func() {
		userBinDirsFn = origDirs
		loadCaskIndexFn = origIndex
	})

	userBinDirsFn = func() []string { return []string{binDir} }
	loadCaskIndexFn = func(_ bool) (*CaskIndex, error) {
		return NewCaskIndex([]CaskIndexEntry{
			{Token: "claude-code", Desc: "Claude Code", Binaries: []string{"claude"}},
			{Token: "codex", Desc: "Codex CLI", Binaries: []string{"codex"}},
			{Token: "readme-tool", Desc: "Readme", Binaries: []string{"readme"}},
		}), nil
	}

	detected, err := CaptureUserBins(true, map[string]bool{"codex": true})
	require.NoError(t, err)
	assert.Equal(t, []DetectedCask{
		{Token: "claude-code", SourcePath: claudePath, SourceKind: "bin"},
	}, detected)

	// Verify assembleSnapshot does NOT auto-merge SourceKind=="bin" into Packages.Casks.
	snap := assembleSnapshot(&CaptureResults{UserBinCasks: detected}, nil, "test-host")
	assert.Empty(t, snap.Packages.Casks)
	assert.Equal(t, detected, snap.DetectedCasks)
}
