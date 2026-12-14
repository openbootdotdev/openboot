package snapshot

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestDecodeCaskJSONStream(t *testing.T) {
	const payload = `[
		{
			"token": "codex-app",
			"desc": "OpenAI Codex desktop app",
			"disabled": false,
			"artifacts": [
				{"uninstall": [{"quit": "com.openai.codex"}]},
				{"app": ["Codex.app"], "target": "/Applications/Codex.app"}
			]
		},
		{
			"token": "renamed-app",
			"desc": "Renamed via map target",
			"disabled": false,
			"artifacts": [
				{"app": ["Original.app", {"target": "Custom Name.app"}]}
			]
		},
		{
			"token": "claude-code",
			"desc": "Terminal-based AI coding assistant",
			"disabled": false,
			"artifacts": [
				{"binary": ["claude"], "target": "$HOMEBREW_PREFIX/bin/claude"}
			]
		},
		{
			"token": "codexia",
			"desc": "Disabled cask",
			"disabled": true,
			"artifacts": [
				{"app": ["Codexia.app"], "target": "/Applications/Codexia.app"}
			]
		},
		{
			"token": "pkg-only",
			"desc": "Only a pkg installer",
			"disabled": false,
			"artifacts": [
				{"pkg": ["Installer.pkg"]}
			]
		}
	]`

	entries, err := decodeCaskJSONStream(bytes.NewBufferString(payload))
	require.NoError(t, err)
	require.Len(t, entries, 3)

	idx := NewCaskIndex(entries)

	m, ok := idx.MatchApp("Codex.app")
	require.True(t, ok)
	assert.Equal(t, "codex-app", m.Token)
	assert.Equal(t, "OpenAI Codex desktop app", m.Desc)
	assert.False(t, m.Ambiguous)

	m, ok = idx.MatchApp("custom name.app")
	require.True(t, ok)
	assert.Equal(t, "renamed-app", m.Token)

	m, ok = idx.MatchBinary("claude")
	require.True(t, ok)
	assert.Equal(t, "claude-code", m.Token)

	_, ok = idx.MatchApp("Codexia.app")
	assert.False(t, ok, "disabled cask must be skipped")
}

func TestCaskIndex_MatchApp_Disambiguation(t *testing.T) {
	idx := NewCaskIndex([]CaskIndexEntry{
		{Token: "firefox", Desc: "Firefox browser", Apps: []string{"Firefox.app"}},
		{Token: "firefox@nightly", Desc: "Firefox Nightly", Apps: []string{"Firefox.app"}},
		{Token: "foo", Desc: "Foo primary", Apps: []string{"Foo.app"}},
		{Token: "foo-pro", Desc: "Foo Pro", Apps: []string{"Foo.app"}},
		{Token: "beta-only@beta", Desc: "Beta only", Apps: []string{"BetaOnly.app"}},
	})

	t.Run("filters @-variant leaving unique primary", func(t *testing.T) {
		m, ok := idx.MatchApp("Firefox.app")
		require.True(t, ok)
		assert.Equal(t, "firefox", m.Token)
		assert.False(t, m.Ambiguous)
	})

	t.Run("multiple primary matches are ambiguous", func(t *testing.T) {
		m, ok := idx.MatchApp("Foo.app")
		require.True(t, ok)
		assert.True(t, m.Ambiguous)
		assert.Equal(t, []string{"foo", "foo-pro"}, m.Candidates)
	})

	t.Run("variant-only match is ambiguous", func(t *testing.T) {
		m, ok := idx.MatchApp("BetaOnly.app")
		require.True(t, ok)
		assert.True(t, m.Ambiguous)
		assert.Equal(t, []string{"beta-only@beta"}, m.Candidates)
	})

	t.Run("miss returns false", func(t *testing.T) {
		_, ok := idx.MatchApp("Unknown.app")
		assert.False(t, ok)
	})
}

func TestLoadCaskIndex_CacheAndETagAndDryRun(t *testing.T) {
	tmpDir := t.TempDir()
	origDir := caskIndexCacheDir
	origTransport := caskIndexHTTPTransport
	t.Cleanup(func() {
		caskIndexCacheDir = origDir
		caskIndexHTTPTransport = origTransport
	})
	caskIndexCacheDir = func() string { return tmpDir }

	const body = `[{"token":"cmux","desc":"Terminal","artifacts":[{"app":["cmux.app"],"target":"/Applications/cmux.app"}]}]`

	calls := 0
	var lastIfNoneMatch string
	caskIndexHTTPTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		lastIfNoneMatch = req.Header.Get("If-None-Match")
		if lastIfNoneMatch == `"v1"` {
			return &http.Response{
				StatusCode: http.StatusNotModified,
				Body:       io.NopCloser(bytes.NewReader(nil)),
				Header:     http.Header{"Etag": []string{`"v1"`}},
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewBufferString(body)),
			Header:     http.Header{"Etag": []string{`"v1"`}},
		}, nil
	})

	// 1. Dry-run fetches but does NOT write cache file.
	idx, err := LoadCaskIndex(true)
	require.NoError(t, err)
	assert.Equal(t, 1, calls)
	m, ok := idx.MatchApp("cmux.app")
	require.True(t, ok)
	assert.Equal(t, "cmux", m.Token)
	_, statErr := os.Stat(filepath.Join(tmpDir, caskIndexCacheFile))
	assert.True(t, os.IsNotExist(statErr), "dry-run must not write cache")

	// 2. Non-dry-run fetches and writes cache.
	idx, err = LoadCaskIndex(false)
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
	_, ok = idx.MatchApp("cmux.app")
	assert.True(t, ok)
	_, statErr = os.Stat(filepath.Join(tmpDir, caskIndexCacheFile))
	require.NoError(t, statErr)

	// 3. Fresh cache hit makes zero HTTP calls.
	idx, err = LoadCaskIndex(false)
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
	_, ok = idx.MatchApp("cmux.app")
	assert.True(t, ok)

	// 4. Expired cache sends If-None-Match and refreshes on 304.
	require.NoError(t, writeCaskIndexCache(caskIndexCache{
		FetchedAt: time.Now().Add(-48 * time.Hour),
		ETag:      `"v1"`,
		Entries:   idx.Entries,
	}, false))
	idx, err = LoadCaskIndex(false)
	require.NoError(t, err)
	assert.Equal(t, 3, calls)
	assert.Equal(t, `"v1"`, lastIfNoneMatch)
	_, ok = idx.MatchApp("cmux.app")
	assert.True(t, ok)

	// 5. Network failure with stale cache falls back gracefully.
	require.NoError(t, writeCaskIndexCache(caskIndexCache{
		FetchedAt: time.Now().Add(-48 * time.Hour),
		ETag:      `"v1"`,
		Entries:   idx.Entries,
	}, false))
	caskIndexHTTPTransport = roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, errors.New("offline")
	})
	idx, err = LoadCaskIndex(false)
	require.NoError(t, err)
	_, ok = idx.MatchApp("cmux.app")
	assert.True(t, ok)
}

func TestParseInstalledCaskAppPaths(t *testing.T) {
	paths, err := parseInstalledCaskAppPaths([]byte(`{
		"casks": [
			{
				"token": "antigravity",
				"artifacts": [
					{"app": ["Antigravity.app"], "target": "/Applications/Antigravity.app"}
				]
			}
		]
	}`))
	require.NoError(t, err)
	assert.Equal(t, "antigravity", paths["/applications/antigravity.app"])
	assert.Equal(t, "antigravity", paths["antigravity.app"])
}

func TestInstalledPkgAppPaths(t *testing.T) {
	paths, err := parseInstalledCaskAppPaths([]byte(`{"casks":[
		{"token":"microsoft-office","artifacts":[
			{"uninstall":[{"delete":[
				"/Applications/Microsoft Word.app","/Applications/Microsoft Excel.app",
				"/Applications/*.app","/Applications/Utilities/Other.app",
				"/Library/Helper.app","/Applications/../Applications/Other.app",
				"/Applications/Support"
			]}]},
			{"pkg":["Office.pkg",{"choices":[]}]},
			{"zap":[{"trash":["/Applications/OneDrive.app"]}]}
		]},
		{"token":"single","artifacts":[{"pkg":["Single.pkg"]},{"uninstall":[{"delete":"/Applications/Single.app"}]}]},
		{"token":"other","artifacts":[{"uninstall":[{"delete":"/Applications/Other.app"}]}]}
	]}`))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"/applications/microsoft word.app":  "microsoft-office",
		"/applications/microsoft excel.app": "microsoft-office",
		"/applications/single.app":          "single",
	}, paths)
	assert.True(t, isManagedByBrew("/Applications/Microsoft Word.app", "microsoft word.app", paths))
	assert.False(t, isManagedByBrew("/home/example/Applications/Microsoft Word.app", "microsoft word.app", paths))
	assert.False(t, isManagedByBrew("/Applications/OneDrive.app", "onedrive.app", paths))
}
