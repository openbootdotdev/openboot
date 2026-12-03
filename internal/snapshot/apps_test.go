package snapshot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createFakeAppBundle(t *testing.T, dir, appName, displayName, bundleID string, isMAS bool) string {
	t.Helper()
	appPath := filepath.Join(dir, appName)
	contentsDir := filepath.Join(appPath, "Contents")
	require.NoError(t, os.MkdirAll(contentsDir, 0755))

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDisplayName</key>
	<string>%s</string>
	<key>CFBundleIdentifier</key>
	<string>%s</string>
</dict>
</plist>`, displayName, bundleID)
	require.NoError(t, os.WriteFile(filepath.Join(contentsDir, "Info.plist"), []byte(plist), 0644))

	if isMAS {
		receiptDir := filepath.Join(contentsDir, "_MASReceipt")
		require.NoError(t, os.MkdirAll(receiptDir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(receiptDir, "receipt"), []byte("mas"), 0644))
	}
	return appPath
}

func TestCaptureApplications_ClassifyAndFilter(t *testing.T) {
	appsDir := t.TempDir()

	codexPath := createFakeAppBundle(t, appsDir, "Codex.app", "Codex", "com.openai.codex", false)
	createFakeAppBundle(t, appsDir, "BrewManaged.app", "BrewManaged", "com.example.brewmanaged", false)
	createFakeAppBundle(t, appsDir, "MASApp.app", "MASApp", "com.example.masapp", true)
	createFakeAppBundle(t, appsDir, "AppleUtility.app", "AppleUtility", "com.apple.utility", false)
	ambigPath := createFakeAppBundle(t, appsDir, "Ambiguous.app", "Ambiguous", "com.example.ambiguous", false)
	createFakeAppBundle(t, appsDir, "InternalTool.app", "Internal Tool", "com.example.internal", false)

	origDirs := appScanDirsFn
	origInstalled := installedCaskAppsFn
	origIndex := loadCaskIndexFn
	t.Cleanup(func() {
		appScanDirsFn = origDirs
		installedCaskAppsFn = origInstalled
		loadCaskIndexFn = origIndex
	})

	appScanDirsFn = func() []string { return []string{appsDir} }
	installedCaskAppsFn = func() (map[string]string, error) {
		return map[string]string{
			"brewmanaged.app": "brew-managed",
		}, nil
	}
	loadCaskIndexFn = func(_ bool) (*CaskIndex, error) {
		return NewCaskIndex([]CaskIndexEntry{
			{Token: "codex-app", Desc: "OpenAI Codex desktop app", Apps: []string{"Codex.app"}},
			{Token: "codex-app@beta", Desc: "Codex beta", Apps: []string{"Codex.app"}},
			{Token: "foo", Desc: "Foo", Apps: []string{"Ambiguous.app"}},
			{Token: "foo-alt", Desc: "Foo Alt", Apps: []string{"Ambiguous.app"}},
		}), nil
	}

	detected, unmanaged, descs, err := CaptureApplications(true)
	require.NoError(t, err)

	assert.Equal(t, []DetectedCask{
		{
			Token:      "codex-app",
			SourcePath: codexPath,
			SourceKind: "app",
			Ambiguous:  false,
		},
		{
			Token:      "foo",
			SourcePath: ambigPath,
			SourceKind: "app",
			Ambiguous:  true,
			Candidates: []string{"foo", "foo-alt"},
		},
	}, detected)
	assert.Equal(t, []UnmanagedApp{
		{Name: "Internal Tool", BundleID: "com.example.internal"},
	}, unmanaged)
	assert.Equal(t, "OpenAI Codex desktop app", descs["codex-app"])
	assert.Empty(t, descs["foo"], "ambiguous match must not populate description")
}

func TestCaptureApplications_OfflineFallback(t *testing.T) {
	appsDir := t.TempDir()
	createFakeAppBundle(t, appsDir, "Codex.app", "Codex", "com.openai.codex", false)

	origDirs := appScanDirsFn
	origInstalled := installedCaskAppsFn
	origIndex := loadCaskIndexFn
	t.Cleanup(func() {
		appScanDirsFn = origDirs
		installedCaskAppsFn = origInstalled
		loadCaskIndexFn = origIndex
	})

	appScanDirsFn = func() []string { return []string{appsDir} }
	installedCaskAppsFn = func() (map[string]string, error) { return map[string]string{}, nil }
	loadCaskIndexFn = func(_ bool) (*CaskIndex, error) { return nil, errors.New("offline") }

	detected, unmanaged, _, err := CaptureApplications(true)
	require.NoError(t, err)
	assert.Empty(t, detected)
	assert.Equal(t, []UnmanagedApp{{Name: "Codex", BundleID: "com.openai.codex"}}, unmanaged)
}

func TestAssembleSnapshot_AutoMergesUnambiguousDetectedCasks(t *testing.T) {
	r := &CaptureResults{
		Casks: []string{"raycast"},
		DetectedCasks: []DetectedCask{
			{Token: "codex-app", SourcePath: "/Applications/Codex.app", SourceKind: "app", Ambiguous: false},
			{Token: "raycast", SourcePath: "/Applications/Raycast.app", SourceKind: "app", Ambiguous: false},
			{Token: "foo", SourcePath: "/Applications/Ambiguous.app", SourceKind: "app", Ambiguous: true, Candidates: []string{"foo", "foo-alt"}},
		},
		UnmanagedApps: []UnmanagedApp{
			{Name: "Internal Tool", BundleID: "com.example.internal"},
		},
		DetectedDescs: map[string]string{
			"codex-app": "OpenAI Codex desktop app",
		},
	}

	snap := assembleSnapshot(r, nil, "test-host")
	assert.Equal(t, []string{"raycast", "codex-app"}, snap.Packages.Casks)
	assert.Len(t, snap.DetectedCasks, 3)
	assert.Equal(t, []UnmanagedApp{{Name: "Internal Tool", BundleID: "com.example.internal"}}, snap.UnmanagedApps)
	assert.Equal(t, "OpenAI Codex desktop app", snap.Packages.Descriptions["codex-app"])
}
