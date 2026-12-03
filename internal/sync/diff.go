package sync

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/openbootdotdev/openboot/internal/config"
	"github.com/openbootdotdev/openboot/internal/diff"
	"github.com/openbootdotdev/openboot/internal/ecosystem"
	"github.com/openbootdotdev/openboot/internal/snapshot"
	"github.com/openbootdotdev/openboot/internal/system"
)

// SyncDiff holds all differences between the remote config and the local system.
type SyncDiff struct {
	// Packages
	MissingFormulae []string
	MissingCasks    []string
	MissingNpm      []string
	MissingBun      []string
	MissingUv       []string
	MissingCargo    []string
	MissingGo       []string
	MissingTaps     []string
	ExtraFormulae   []string
	ExtraCasks      []string
	ExtraNpm        []string
	ExtraBun        []string
	ExtraUv         []string
	ExtraCargo      []string
	ExtraGo         []string
	ExtraTaps       []string

	// Dotfiles
	DotfilesChanged bool
	RemoteDotfiles  string
	LocalDotfiles   string

	// macOS Preferences
	MacOSChanged []MacOSPrefDiff

	// Shell (non-nil when theme or plugins differ from remote)
	Shell *ShellDiff
}

// ShellDiff records a shell config difference between remote and local.
// RemoteTheme/RemotePlugins always reflect the remote config values.
type ShellDiff struct {
	ThemeChanged   bool
	RemoteTheme    string
	LocalTheme     string
	PluginsChanged bool
	RemotePlugins  []string
	LocalPlugins   []string
}

// MacOSPrefDiff records a single macOS preference that differs.
type MacOSPrefDiff struct {
	Domain      string
	Key         string
	Type        string
	Desc        string
	Host        string
	RemoteValue string
	LocalValue  string
}

// HasChanges reports whether the diff contains any differences at all.
func (d *SyncDiff) HasChanges() bool {
	return len(d.MissingFormulae) > 0 ||
		len(d.MissingCasks) > 0 ||
		len(d.MissingNpm) > 0 ||
		len(d.MissingBun) > 0 ||
		len(d.MissingUv) > 0 ||
		len(d.MissingCargo) > 0 ||
		len(d.MissingGo) > 0 ||
		len(d.MissingTaps) > 0 ||
		len(d.ExtraFormulae) > 0 ||
		len(d.ExtraCasks) > 0 ||
		len(d.ExtraNpm) > 0 ||
		len(d.ExtraBun) > 0 ||
		len(d.ExtraUv) > 0 ||
		len(d.ExtraCargo) > 0 ||
		len(d.ExtraGo) > 0 ||
		len(d.ExtraTaps) > 0 ||
		d.DotfilesChanged ||
		len(d.MacOSChanged) > 0 ||
		d.Shell != nil
}

// TotalMissing returns the count of items in remote but not on the local system.
func (d *SyncDiff) TotalMissing() int {
	return len(d.MissingFormulae) + len(d.MissingCasks) + len(d.MissingNpm) +
		len(d.MissingBun) + len(d.MissingUv) + len(d.MissingCargo) + len(d.MissingGo) +
		len(d.MissingTaps)
}

// TotalExtra returns the count of items on the local system but not in remote.
func (d *SyncDiff) TotalExtra() int {
	return len(d.ExtraFormulae) + len(d.ExtraCasks) + len(d.ExtraNpm) +
		len(d.ExtraBun) + len(d.ExtraUv) + len(d.ExtraCargo) + len(d.ExtraGo) +
		len(d.ExtraTaps)
}

// TotalChanged returns the count of values that differ (theme, dotfiles, macOS prefs, shell).
func (d *SyncDiff) TotalChanged() int {
	n := len(d.MacOSChanged)
	if d.DotfilesChanged {
		n++
	}
	if d.Shell != nil {
		n++
	}
	return n
}

// ComputeDiff compares a remote config against the local system state.
func ComputeDiff(rc *config.RemoteConfig) (*SyncDiff, error) {
	d := &SyncDiff{}

	if err := diffPackages(rc, d); err != nil {
		return nil, fmt.Errorf("diff packages: %w", err)
	}

	diffDotfiles(rc, d)

	if err := diffShell(rc, d); err != nil {
		return nil, fmt.Errorf("diff shell: %w", err)
	}

	if err := diffMacOSPrefs(rc, d); err != nil {
		return nil, fmt.Errorf("diff macos prefs: %w", err)
	}

	return d, nil
}

// diffPackages computes missing/extra differences for all package types
// (formulae, casks, taps, npm) between the remote config and the local system.
func diffPackages(rc *config.RemoteConfig, d *SyncDiff) error {
	// Capture local package state — fail fast on errors to prevent
	// false positives (showing everything as "missing" if brew is down).
	localFormulae, err := snapshot.CaptureFormulae()
	if err != nil {
		return fmt.Errorf("capture local formulae: %w", err)
	}
	localCasks, err := snapshot.CaptureCasks()
	if err != nil {
		return fmt.Errorf("capture local casks: %w", err)
	}
	localTaps, err := snapshot.CaptureTaps()
	if err != nil {
		return fmt.Errorf("capture local taps: %w", err)
	}
	localNpm, err := snapshot.CaptureNpm()
	if err != nil {
		return fmt.Errorf("capture local npm: %w", err)
	}

	// Package diffs — exclude cask names from formulae comparison
	casksSet := diff.ToSet(rc.Casks.Names())
	remoteFormulae := make([]string, 0, len(rc.Packages))
	for _, p := range rc.Packages {
		if !casksSet[p.Name] {
			remoteFormulae = append(remoteFormulae, p.Name)
		}
	}
	d.MissingFormulae, d.ExtraFormulae = diffLists(remoteFormulae, localFormulae)
	d.MissingCasks, d.ExtraCasks = diffLists(rc.Casks.Names(), localCasks)
	d.MissingTaps, d.ExtraTaps = diffLists(rc.Taps, localTaps)
	d.MissingNpm, d.ExtraNpm = diffLists(rc.Npm.Names(), localNpm)

	if len(rc.Bun) > 0 {
		localBun, _ := snapshot.CaptureBun()
		d.MissingBun, d.ExtraBun = diffLists(rc.Bun.Names(), localBun)
	}
	if len(rc.Uv) > 0 {
		localUv, _ := snapshot.CaptureUv()
		d.MissingUv, d.ExtraUv = diffLists(rc.Uv.Names(), localUv)
	}
	if len(rc.Cargo) > 0 {
		localCargo, _ := snapshot.CaptureCargo()
		d.MissingCargo, d.ExtraCargo = diffLists(rc.Cargo.Names(), localCargo)
	}
	if len(rc.Go) > 0 {
		localGo, _ := snapshot.CaptureGo()
		remoteGo := make([]string, len(rc.Go))
		for i, g := range rc.Go {
			remoteGo[i] = ecosystem.NormalizePackage("go", g.Name)
		}
		d.MissingGo, d.ExtraGo = diffLists(remoteGo, localGo)
	}
	return nil
}

// diffDotfiles checks whether the remote dotfiles URL differs from the local one.
func diffDotfiles(rc *config.RemoteConfig, d *SyncDiff) {
	if rc.DotfilesRepo == "" {
		return
	}
	localURL := getLocalDotfilesURL()
	if localURL != rc.DotfilesRepo {
		d.DotfilesChanged = true
		d.RemoteDotfiles = rc.DotfilesRepo
		d.LocalDotfiles = localURL
	}
}

// diffShell checks theme and plugin differences when the remote config enables Oh My Zsh.
func diffShell(rc *config.RemoteConfig, d *SyncDiff) error {
	if rc.Shell == nil || !rc.Shell.OhMyZsh {
		return nil
	}
	localShell, err := snapshot.CaptureShell()
	if err != nil {
		return fmt.Errorf("capture local shell: %w", err)
	}
	var sd *ShellDiff
	if rc.Shell.Theme != "" && rc.Shell.Theme != localShell.Theme {
		if sd == nil {
			sd = &ShellDiff{RemoteTheme: rc.Shell.Theme, LocalTheme: localShell.Theme, RemotePlugins: rc.Shell.Plugins, LocalPlugins: localShell.Plugins}
		}
		sd.ThemeChanged = true
	}
	if len(rc.Shell.Plugins) > 0 && !diff.PluginsEqual(rc.Shell.Plugins, localShell.Plugins) {
		if sd == nil {
			sd = &ShellDiff{RemoteTheme: rc.Shell.Theme, LocalTheme: localShell.Theme, RemotePlugins: rc.Shell.Plugins, LocalPlugins: localShell.Plugins}
		}
		sd.PluginsChanged = true
	}
	d.Shell = sd
	return nil
}

// diffMacOSPrefs compares each remote macOS preference against the locally
// applied value, collecting differences into d.MacOSChanged.
func diffMacOSPrefs(rc *config.RemoteConfig, d *SyncDiff) error {
	if len(rc.MacOSPrefs) == 0 {
		return nil
	}
	localPrefs, err := snapshot.CaptureMacOSPrefs()
	if err != nil {
		return fmt.Errorf("capture local macos prefs: %w", err)
	}
	d.MacOSChanged = computeMacOSPrefDiff(rc.MacOSPrefs, localPrefs)
	return nil
}

// computeMacOSPrefDiff is the pure-logic core of diffMacOSPrefs: given the
// remote prefs and a captured local pref list, return the prefs that need
// writing on the local machine.
//
// Local prefs marked Unset carry the catalog's default value as a placeholder,
// not what `defaults read` actually returned. Including them in the lookup
// makes the diff falsely match a remote pref of the same value, suppressing
// the write needed to make the key actually exist on disk.
func computeMacOSPrefDiff(remote []config.RemoteMacOSPref, local []snapshot.MacOSPref) []MacOSPrefDiff {
	// Host is part of identity: macOS treats `com.apple.controlcenter Sound`
	// in the main domain and in -currentHost as two independent prefs, so the
	// same (Domain, Key) can legitimately appear in both scopes.
	type prefKey struct {
		Domain string
		Key    string
		Host   string
	}
	localMap := make(map[prefKey]string, len(local))
	for _, p := range local {
		if p.Unset {
			continue
		}
		localMap[prefKey{p.Domain, p.Key, p.Host}] = p.Value
	}

	var changed []MacOSPrefDiff
	for _, rp := range remote {
		localVal, exists := localMap[prefKey{rp.Domain, rp.Key, rp.Host}]
		if !exists || localVal != rp.Value {
			changed = append(changed, MacOSPrefDiff{
				Domain:      rp.Domain,
				Key:         rp.Key,
				Type:        rp.Type,
				Desc:        rp.Desc,
				Host:        rp.Host,
				RemoteValue: rp.Value,
				LocalValue:  localVal,
			})
		}
	}
	return changed
}

// diffLists returns (missing, extra) where missing = in remote but not local,
// extra = in local but not remote. Thin wrapper around diff.DiffLists that
// preserves the (missing, extra) tuple shape used throughout this package.
func diffLists(remote, local []string) (missing, extra []string) {
	ld := diff.DiffLists(local, remote)
	return ld.Missing, ld.Extra
}

// ToSet converts a string slice to a set (map[string]bool). Preserved as a
// public API; delegates to internal/diff.ToSet.
func ToSet(items []string) map[string]bool {
	return diff.ToSet(items)
}

// getLocalDotfilesURL reads the git remote URL from ~/.dotfiles if it exists.
func getLocalDotfilesURL() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	dotfilesPath := filepath.Join(home, ".dotfiles")
	if _, err := os.Stat(filepath.Join(dotfilesPath, ".git")); err != nil {
		return ""
	}
	out, err := system.RunCommandOutput("git", "-C", dotfilesPath, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return out
}
