package snapshot

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var userBinDirsFn = defaultUserBinDirs

func defaultUserBinDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, "bin"),
	}
}

func buildManagedBinSet(r *CaptureResults) map[string]bool {
	managed := make(map[string]bool)
	add := func(list []string) {
		for _, item := range list {
			if item != "" {
				managed[strings.ToLower(filepath.Base(item))] = true
			}
		}
	}
	add(r.Formulae)
	add(r.Casks)
	add(r.Npm)
	add(r.Bun)
	add(r.Uv)
	add(r.Cargo)
	add(r.Go)
	return managed
}

// CaptureUserBins scans ~/.local/bin and ~/bin for standalone executables not
// already managed by Homebrew or supported ecosystems, and matches them against
// Homebrew Cask binary artifacts as informational candidates (never auto-merged).
func CaptureUserBins(dryRun bool, managedBins map[string]bool) ([]DetectedCask, error) {
	idx, err := loadCaskIndexFn(dryRun)
	if err != nil || idx == nil {
		return nil, nil
	}
	return captureUserBinsWithIndex(idx, managedBins)
}

func captureUserBinsWithIndex(idx *CaskIndex, managedBins map[string]bool) ([]DetectedCask, error) {
	if idx == nil {
		return nil, nil
	}

	home, _ := os.UserHomeDir()
	skipPrefixes := []string{
		"/opt/homebrew/",
		"/usr/local/Cellar/",
		"/Applications/",
	}
	if home != "" {
		skipPrefixes = append(skipPrefixes,
			filepath.Join(home, ".bun")+string(os.PathSeparator),
			filepath.Join(home, ".cargo")+string(os.PathSeparator),
			filepath.Join(home, ".local", "share", "uv")+string(os.PathSeparator),
			filepath.Join(home, "go", "bin")+string(os.PathSeparator),
		)
	}

	var detected []DetectedCask
	seen := make(map[string]bool)

	for _, dir := range userBinDirsFn() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			low := strings.ToLower(name)
			if seen[low] || managedBins[low] {
				continue
			}

			binPath := filepath.Join(dir, name)
			if target, err := filepath.EvalSymlinks(binPath); err == nil {
				if hasAnyPrefix(target, skipPrefixes) {
					continue
				}
			}

			fi, err := os.Stat(binPath)
			if err != nil || fi.IsDir() || fi.Mode()&0111 == 0 {
				continue
			}

			seen[low] = true
			if match, ok := idx.MatchBinary(name); ok {
				detected = append(detected, DetectedCask{
					Token:      match.Token,
					SourcePath: binPath,
					SourceKind: "bin",
					Ambiguous:  match.Ambiguous,
					Candidates: match.Candidates,
				})
			}
		}
	}

	sort.Slice(detected, func(i, j int) bool {
		if detected[i].Token != detected[j].Token {
			return detected[i].Token < detected[j].Token
		}
		return detected[i].SourcePath < detected[j].SourcePath
	})
	return detected, nil
}

func hasAnyPrefix(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}
