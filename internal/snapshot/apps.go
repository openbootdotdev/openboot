package snapshot

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/openbootdotdev/openboot/internal/system"
)

var (
	appScanDirsFn       = defaultAppScanDirs
	installedCaskAppsFn = installedCaskAppPaths
	loadCaskIndexFn     = LoadCaskIndex
)

func installedCaskAppPaths() (map[string]string, error) {
	if !isBrewInstalled() {
		return map[string]string{}, nil
	}
	out, err := system.RunCommandOutput("brew", "info", "--cask", "--installed", "--json=v2")
	if err != nil {
		return nil, fmt.Errorf("brew info --cask --installed: %w", err)
	}
	return parseInstalledCaskAppPaths([]byte(out))
}

func defaultAppScanDirs() []string {
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

// CaptureApplications scans /Applications and ~/Applications for non-Homebrew
// desktop apps, skipping Apple system apps, Mac App Store apps (_MASReceipt),
// and apps already managed by installed Homebrew Casks.
// Matched apps are returned as DetectedCasks; unmatched apps as UnmanagedApps.
func CaptureApplications(dryRun bool) ([]DetectedCask, []UnmanagedApp, map[string]string, error) {
	idx, err := loadCaskIndexFn(dryRun)
	if err != nil {
		idx = nil
	}
	return captureApplicationsWithIndex(idx)
}

func captureApplicationsWithIndex(idx *CaskIndex) ([]DetectedCask, []UnmanagedApp, map[string]string, error) {
	installedCaskApps, err := installedCaskAppsFn()
	if err != nil {
		installedCaskApps = map[string]string{}
	}

	var detected []DetectedCask
	var unmanaged []UnmanagedApp
	descs := make(map[string]string)
	seenApps := make(map[string]bool)

	for _, dir := range appScanDirsFn() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.EqualFold(filepath.Ext(name), ".app") {
				continue
			}
			lowName := strings.ToLower(name)
			if seenApps[lowName] {
				continue
			}

			appPath := filepath.Join(dir, name)
			if isSystemSymlink(appPath) {
				continue
			}
			if isMASApp(appPath) {
				continue
			}
			if isManagedByBrew(appPath, lowName, installedCaskApps) {
				continue
			}

			displayName, bundleID := readAppInfoPlist(appPath)
			if strings.HasPrefix(strings.ToLower(bundleID), "com.apple.") {
				continue
			}

			seenApps[lowName] = true

			if idx != nil {
				if match, ok := idx.MatchApp(name); ok {
					detected = append(detected, DetectedCask{
						Token:      match.Token,
						SourcePath: appPath,
						SourceKind: "app",
						Ambiguous:  match.Ambiguous,
						Candidates: match.Candidates,
					})
					if !match.Ambiguous && match.Desc != "" {
						descs[match.Token] = match.Desc
					}
					continue
				}
			}

			unmanaged = append(unmanaged, UnmanagedApp{
				Name:     displayName,
				BundleID: bundleID,
			})
		}
	}

	sort.Slice(detected, func(i, j int) bool {
		if detected[i].Token != detected[j].Token {
			return detected[i].Token < detected[j].Token
		}
		return detected[i].SourcePath < detected[j].SourcePath
	})
	sort.Slice(unmanaged, func(i, j int) bool {
		return strings.ToLower(unmanaged[i].Name) < strings.ToLower(unmanaged[j].Name)
	})

	return detected, unmanaged, descs, nil
}

func isSystemSymlink(appPath string) bool {
	target, err := os.Readlink(appPath)
	if err != nil {
		return false
	}
	return strings.HasPrefix(target, "/System/")
}

func isMASApp(appPath string) bool {
	_, err := os.Stat(filepath.Join(appPath, "Contents", "_MASReceipt"))
	return err == nil
}

func isManagedByBrew(appPath, lowName string, installedCaskApps map[string]string) bool {
	if len(installedCaskApps) == 0 {
		return false
	}
	if _, ok := installedCaskApps[strings.ToLower(filepath.Clean(appPath))]; ok {
		return true
	}
	if _, ok := installedCaskApps[lowName]; ok {
		return true
	}
	return false
}

func readAppInfoPlist(appPath string) (displayName, bundleID string) {
	fallbackName := strings.TrimSuffix(filepath.Base(appPath), filepath.Ext(appPath))
	plistPath := filepath.Join(appPath, "Contents", "Info.plist")

	raw, err := os.ReadFile(plistPath)
	if err != nil {
		return fallbackName, ""
	}

	var xmlBytes []byte
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("<?xml")) {
		xmlBytes = raw
	} else {
		out, convErr := system.RunCommandOutput("plutil", "-convert", "xml1", "-o", "-", plistPath)
		if convErr != nil {
			return fallbackName, ""
		}
		xmlBytes = []byte(out)
	}

	dict, err := parsePlistDict(xmlBytes)
	if err != nil {
		return fallbackName, ""
	}

	if v, ok := dict["CFBundleDisplayName"].(string); ok && strings.TrimSpace(v) != "" {
		displayName = strings.TrimSpace(v)
	} else if v, ok := dict["CFBundleName"].(string); ok && strings.TrimSpace(v) != "" {
		displayName = strings.TrimSpace(v)
	} else {
		displayName = fallbackName
	}

	if v, ok := dict["CFBundleIdentifier"].(string); ok {
		bundleID = strings.TrimSpace(v)
	}
	return displayName, bundleID
}

// parsePlistDict parses an XML plist whose root element is a <dict>, reusing
// readDict from dock.go.
func parsePlistDict(data []byte) (plistDict, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("reading plist dict: %w", err)
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "dict" {
			return readDict(dec)
		}
	}
}
