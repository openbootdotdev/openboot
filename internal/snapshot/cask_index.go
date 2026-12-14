package snapshot

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/openbootdotdev/openboot/internal/httputil"
)

const (
	defaultCaskIndexURL   = "https://formulae.brew.sh/api/cask.json"
	caskIndexCacheFile    = "cask-index.json"
	caskIndexCacheTTL     = 24 * time.Hour
	caskIndexMaxBodyBytes = 50 << 20
)

var (
	caskIndexURL           = defaultCaskIndexURL
	caskIndexHTTPTransport http.RoundTripper
	caskIndexCacheDir      = func() string {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".openboot")
	}
)

// CaskIndexEntry is a compact representation of a Homebrew Cask's installable
// app bundles and binaries, extracted from formulae.brew.sh/api/cask.json.
type CaskIndexEntry struct {
	Token    string   `json:"token"`
	Desc     string   `json:"desc,omitempty"`
	Apps     []string `json:"apps,omitempty"`
	Binaries []string `json:"binaries,omitempty"`
}

type caskIndexCache struct {
	FetchedAt time.Time        `json:"fetched_at"`
	ETag      string           `json:"etag,omitempty"`
	Entries   []CaskIndexEntry `json:"entries"`
}

// CaskMatch is the result of matching an app bundle name or binary name against
// the Homebrew Cask index.
type CaskMatch struct {
	Token      string
	Desc       string
	Ambiguous  bool
	Candidates []string
}

// CaskIndex indexes Homebrew Casks by lowercased .app bundle name and binary name.
type CaskIndex struct {
	Entries []CaskIndexEntry
	byApp   map[string][]CaskIndexEntry
	byBin   map[string][]CaskIndexEntry
}

// NewCaskIndex builds lookup maps from a slice of compact cask entries.
func NewCaskIndex(entries []CaskIndexEntry) *CaskIndex {
	idx := &CaskIndex{
		Entries: entries,
		byApp:   make(map[string][]CaskIndexEntry, len(entries)),
		byBin:   make(map[string][]CaskIndexEntry, len(entries)/4),
	}
	for _, e := range entries {
		for _, app := range e.Apps {
			key := strings.ToLower(filepath.Base(app))
			if key != "" {
				idx.byApp[key] = append(idx.byApp[key], e)
			}
		}
		for _, bin := range e.Binaries {
			key := strings.ToLower(filepath.Base(bin))
			if key != "" {
				idx.byBin[key] = append(idx.byBin[key], e)
			}
		}
	}
	return idx
}

// SetCaskIndexLoader replaces the Cask index loader used by CaptureApplications
// and CaptureUserBins, returning a restore function for t.Cleanup. Test-only.
func SetCaskIndexLoader(fn func(dryRun bool) (*CaskIndex, error)) (restore func()) {
	prev := loadCaskIndexFn
	loadCaskIndexFn = fn
	return func() {
		loadCaskIndexFn = prev
	}
}

// LoadCaskIndex loads the compact Homebrew Cask index from disk cache when fresh,
// or fetches and refreshes it from formulae.brew.sh/api/cask.json.
// When dryRun is true, no cache files are written to disk.
// On network failure, a stale cache is returned if available.
func LoadCaskIndex(dryRun bool) (*CaskIndex, error) {
	cached, cacheErr := readCaskIndexCache()
	if cacheErr == nil && time.Since(cached.FetchedAt) <= caskIndexCacheTTL {
		return NewCaskIndex(cached.Entries), nil
	}

	etag := ""
	if cached != nil {
		etag = cached.ETag
	}

	entries, newETag, notModified, fetchErr := fetchCaskIndex(etag)
	if fetchErr != nil {
		if cached != nil {
			return NewCaskIndex(cached.Entries), nil
		}
		return nil, fmt.Errorf("load cask index: %w", fetchErr)
	}

	if notModified && cached != nil {
		cached.FetchedAt = time.Now()
		_ = writeCaskIndexCache(*cached, dryRun)
		return NewCaskIndex(cached.Entries), nil
	}

	_ = writeCaskIndexCache(caskIndexCache{
		FetchedAt: time.Now(),
		ETag:      newETag,
		Entries:   entries,
	}, dryRun)
	return NewCaskIndex(entries), nil
}

func readCaskIndexCache() (*caskIndexCache, error) {
	data, err := os.ReadFile(filepath.Join(caskIndexCacheDir(), caskIndexCacheFile))
	if err != nil {
		return nil, fmt.Errorf("read cask index cache: %w", err)
	}
	var cached caskIndexCache
	if err := json.Unmarshal(data, &cached); err != nil {
		return nil, fmt.Errorf("parse cask index cache: %w", err)
	}
	return &cached, nil
}

func writeCaskIndexCache(entry caskIndexCache, dryRun bool) error {
	if dryRun {
		return nil
	}
	dir := caskIndexCacheDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("mkdir cask index cache: %w", err)
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal cask index cache: %w", err)
	}
	path := filepath.Join(dir, caskIndexCacheFile)
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return fmt.Errorf("write cask index cache: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename cask index cache: %w", err)
	}
	return nil
}

func fetchCaskIndex(etag string) ([]CaskIndexEntry, string, bool, error) {
	req, err := http.NewRequest(http.MethodGet, caskIndexURL, nil)
	if err != nil {
		return nil, "", false, fmt.Errorf("create cask index request: %w", err)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: caskIndexHTTPTransport,
	}
	resp, err := httputil.Do(client, req)
	if err != nil {
		return nil, "", false, fmt.Errorf("fetch cask index: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // standard HTTP body cleanup

	if resp.StatusCode == http.StatusNotModified {
		return nil, etag, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("fetch cask index: HTTP %d", resp.StatusCode)
	}

	entries, err := decodeCaskJSONStream(io.LimitReader(resp.Body, caskIndexMaxBodyBytes))
	if err != nil {
		return nil, "", false, fmt.Errorf("decode cask index: %w", err)
	}
	return entries, resp.Header.Get("ETag"), false, nil
}

type rawCaskRecord struct {
	Token     string                       `json:"token"`
	Desc      string                       `json:"desc"`
	Disabled  bool                         `json:"disabled"`
	Artifacts []map[string]json.RawMessage `json:"artifacts"`
}

func decodeCaskJSONStream(r io.Reader) ([]CaskIndexEntry, error) {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("read opening token: %w", err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '[' {
		return nil, fmt.Errorf("expected JSON array, got %v", tok)
	}

	var entries []CaskIndexEntry
	for dec.More() {
		var raw rawCaskRecord
		if err := dec.Decode(&raw); err != nil {
			return nil, fmt.Errorf("decode cask entry: %w", err)
		}
		if raw.Disabled || raw.Token == "" {
			continue
		}
		apps, bins := extractCaskArtifacts(raw.Artifacts)
		if len(apps) == 0 && len(bins) == 0 {
			continue
		}
		entries = append(entries, CaskIndexEntry{
			Token:    raw.Token,
			Desc:     raw.Desc,
			Apps:     apps,
			Binaries: bins,
		})
	}
	return entries, nil
}

func extractCaskArtifacts(artifacts []map[string]json.RawMessage) (apps []string, bins []string) {
	seenApps := make(map[string]bool)
	seenBins := make(map[string]bool)

	for _, art := range artifacts {
		if rawApp, ok := art["app"]; ok {
			if name := extractArtifactBaseName(rawApp, art["target"], ".app"); name != "" {
				low := strings.ToLower(name)
				if !seenApps[low] {
					seenApps[low] = true
					apps = append(apps, name)
				}
			}
		}
		if rawBin, ok := art["binary"]; ok {
			if name := extractArtifactBaseName(rawBin, art["target"], ""); name != "" {
				low := strings.ToLower(name)
				if !seenBins[low] {
					seenBins[low] = true
					bins = append(bins, name)
				}
			}
		}
	}
	return apps, bins
}

func extractArtifactBaseName(rawItems json.RawMessage, rawTarget json.RawMessage, requiredExt string) string {
	// 1. Prefer top-level "target" string (standard in formulae.brew.sh/api/cask.json).
	if len(rawTarget) > 0 {
		var target string
		if json.Unmarshal(rawTarget, &target) == nil && target != "" {
			base := filepath.Base(target)
			if requiredExt == "" || strings.EqualFold(filepath.Ext(base), requiredExt) {
				return base
			}
		}
	}

	// 2. Inspect artifact array elements: ["Foo.app"] or ["Foo.app", {"target": "Bar.app"}].
	var elems []json.RawMessage
	if err := json.Unmarshal(rawItems, &elems); err != nil || len(elems) == 0 {
		return ""
	}
	var fallback string
	for _, elem := range elems {
		var opt struct {
			Target string `json:"target"`
		}
		if json.Unmarshal(elem, &opt) == nil && opt.Target != "" {
			base := filepath.Base(opt.Target)
			if requiredExt == "" || strings.EqualFold(filepath.Ext(base), requiredExt) {
				return base
			}
		}
		var s string
		if fallback == "" && json.Unmarshal(elem, &s) == nil && s != "" {
			base := filepath.Base(s)
			if requiredExt == "" || strings.EqualFold(filepath.Ext(base), requiredExt) {
				fallback = base
			}
		}
	}
	return fallback
}

// MatchApp matches a macOS .app bundle name (e.g. "Codex.app") against the index.
func (idx *CaskIndex) MatchApp(appBundleName string) (CaskMatch, bool) {
	if idx == nil || appBundleName == "" {
		return CaskMatch{}, false
	}
	return matchEntries(idx.byApp[strings.ToLower(filepath.Base(appBundleName))])
}

// MatchBinary matches an executable name (e.g. "claude") against the index.
func (idx *CaskIndex) MatchBinary(binName string) (CaskMatch, bool) {
	if idx == nil || binName == "" {
		return CaskMatch{}, false
	}
	return matchEntries(idx.byBin[strings.ToLower(filepath.Base(binName))])
}

func matchEntries(matches []CaskIndexEntry) (CaskMatch, bool) {
	if len(matches) == 0 {
		return CaskMatch{}, false
	}

	seen := make(map[string]bool, len(matches))
	var unique []CaskIndexEntry
	for _, e := range matches {
		if !seen[e.Token] {
			seen[e.Token] = true
			unique = append(unique, e)
		}
	}

	var primary []CaskIndexEntry
	for _, e := range unique {
		if !strings.Contains(e.Token, "@") {
			primary = append(primary, e)
		}
	}

	if len(primary) == 1 {
		return CaskMatch{
			Token: primary[0].Token,
			Desc:  primary[0].Desc,
		}, true
	}

	candidates := make([]string, 0, len(unique))
	for _, e := range unique {
		candidates = append(candidates, e.Token)
	}
	sort.Strings(candidates)
	return CaskMatch{
		Token:      candidates[0],
		Ambiguous:  true,
		Candidates: candidates,
	}, true
}

func parseInstalledCaskAppPaths(data []byte) (map[string]string, error) {
	var info struct {
		Casks []struct {
			Token     string                       `json:"token"`
			Artifacts []map[string]json.RawMessage `json:"artifacts"`
		} `json:"casks"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, fmt.Errorf("parse installed casks json: %w", err)
	}

	out := make(map[string]string, len(info.Casks)*2)
	for _, c := range info.Casks {
		if c.Token == "" {
			continue
		}
		for _, path := range installedPkgAppPaths(c.Artifacts) {
			out[path] = c.Token
		}
		for _, art := range c.Artifacts {
			rawApp, ok := art["app"]
			if !ok {
				continue
			}
			if rawTarget, hasTarget := art["target"]; hasTarget {
				var target string
				if json.Unmarshal(rawTarget, &target) == nil && target != "" {
					out[strings.ToLower(filepath.Clean(target))] = c.Token
				}
			}
			if base := extractArtifactBaseName(rawApp, art["target"], ".app"); base != "" {
				out[strings.ToLower(base)] = c.Token
			}
		}
	}
	return out, nil
}

// Installer suites can list their app bundles only in uninstall.delete.
// Use literal paths from installed pkg casks, never basenames or patterns:
// a separate copy in the user's Applications folder may be unmanaged.
func installedPkgAppPaths(artifacts []map[string]json.RawMessage) []string {
	var paths []string
	hasPkg := false
	for _, art := range artifacts {
		if _, ok := art["pkg"]; ok {
			hasPkg = true
		}
		raw, ok := art["uninstall"]
		if !ok {
			continue
		}
		var entries []struct {
			Delete json.RawMessage `json:"delete"`
		}
		if json.Unmarshal(raw, &entries) != nil {
			continue
		}
		for _, entry := range entries {
			var targets []string
			if json.Unmarshal(entry.Delete, &targets) != nil {
				var single string
				if json.Unmarshal(entry.Delete, &single) != nil {
					continue
				}
				targets = []string{single}
			}
			for _, target := range targets {
				if filepath.Dir(target) == "/Applications" && filepath.Clean(target) == target &&
					strings.EqualFold(filepath.Ext(target), ".app") && !strings.ContainsAny(target, "*?[]{}") {
					paths = append(paths, strings.ToLower(target))
				}
			}
		}
	}
	if !hasPkg {
		return nil
	}
	return paths
}
