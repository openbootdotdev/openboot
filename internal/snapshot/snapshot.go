package snapshot

import (
	"encoding/json"
	"fmt"
	"time"
)

type CaptureHealth struct {
	FailedSteps []string `json:"failed_steps"`
	Partial     bool     `json:"partial"`
}

type Snapshot struct {
	Version       int              `json:"version"`
	CapturedAt    time.Time        `json:"captured_at"`
	Hostname      string           `json:"hostname"`
	Packages      PackageSnapshot  `json:"packages"`
	MacOSPrefs    []MacOSPref      `json:"macos_prefs"`
	Shell         ShellSnapshot    `json:"shell"`
	Git           GitSnapshot      `json:"git"`
	Dotfiles      DotfilesSnapshot `json:"dotfiles"`
	DevTools      []DevTool        `json:"dev_tools"`
	MatchedPreset string           `json:"matched_preset"`
	CatalogMatch  CatalogMatch     `json:"catalog_match"`
	DockApps      []string         `json:"dock_apps,omitempty"`
	LoginItems    []LoginItem      `json:"login_items,omitempty"`
	UnmanagedApps []UnmanagedApp   `json:"unmanaged_apps,omitempty"`
	DetectedCasks []DetectedCask   `json:"detected_casks,omitempty"`
	Health        CaptureHealth    `json:"health"`
}

// LoginItem represents one entry under System Events → Login Items.
// Name is the System Events identifier (used for delete + recreate);
// it is preserved verbatim from capture rather than derived from Path,
// because users may rename items.
type LoginItem struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Hidden bool   `json:"hidden,omitempty"`
}

type DotfilesSnapshot struct {
	RepoURL string `json:"repo_url,omitempty"`
}

type PackageSnapshot struct {
	Formulae     []string          `json:"formulae"`
	Casks        []string          `json:"casks"`
	Taps         []string          `json:"taps"`
	Npm          []string          `json:"npm"`
	Bun          []string          `json:"bun,omitempty"`
	Uv           []string          `json:"uv,omitempty"`
	Cargo        []string          `json:"cargo,omitempty"`
	Go           []string          `json:"go,omitempty"`
	Descriptions map[string]string `json:"-"` // populated during unmarshal, not serialised
}

// UnmarshalJSON accepts three formats:
//   - Structured object: {"formulae":[],"casks":[],"taps":[],"npm":[],"bun":[]}
//   - Typed object array: [{"name":"git","type":"formula"},{"name":"docker","type":"cask"}]
//   - Flat string array:  ["git","curl"] (all treated as formulae)
func (ps *PackageSnapshot) UnmarshalJSON(data []byte) error { //nolint:gocyclo // parses multiple legacy JSON shapes; each branch is a distinct schema variant
	// Try structured object first (plain string arrays).
	type alias PackageSnapshot
	var obj alias
	if err := json.Unmarshal(data, &obj); err == nil {
		*ps = PackageSnapshot(obj)
		return nil
	}

	// Try structured object with entry objects: {"formulae":[{"name":"x","desc":"y"}],...}
	var richObj struct {
		Formulae []struct {
			Name string `json:"name"`
			Desc string `json:"desc"`
		} `json:"formulae"`
		Casks []struct {
			Name string `json:"name"`
			Desc string `json:"desc"`
		} `json:"casks"`
		Taps []string `json:"taps"`
		Npm  []struct {
			Name string `json:"name"`
			Desc string `json:"desc"`
		} `json:"npm"`
		Bun []struct {
			Name string `json:"name"`
			Desc string `json:"desc"`
		} `json:"bun"`
		Uv []struct {
			Name string `json:"name"`
			Desc string `json:"desc"`
		} `json:"uv"`
		Cargo []struct {
			Name string `json:"name"`
			Desc string `json:"desc"`
		} `json:"cargo"`
		Go []struct {
			Name string `json:"name"`
			Desc string `json:"desc"`
		} `json:"go"`
	}
	if err := json.Unmarshal(data, &richObj); err == nil &&
		(len(richObj.Formulae) > 0 || len(richObj.Casks) > 0 || len(richObj.Npm) > 0 || len(richObj.Bun) > 0 || len(richObj.Uv) > 0 || len(richObj.Cargo) > 0 || len(richObj.Go) > 0) {
		ps.Descriptions = make(map[string]string)
		for _, p := range richObj.Formulae {
			ps.Formulae = append(ps.Formulae, p.Name)
			if p.Desc != "" {
				ps.Descriptions[p.Name] = p.Desc
			}
		}
		for _, p := range richObj.Casks {
			ps.Casks = append(ps.Casks, p.Name)
			if p.Desc != "" {
				ps.Descriptions[p.Name] = p.Desc
			}
		}
		ps.Taps = richObj.Taps
		for _, p := range richObj.Npm {
			ps.Npm = append(ps.Npm, p.Name)
			if p.Desc != "" {
				ps.Descriptions[p.Name] = p.Desc
			}
		}
		for _, p := range richObj.Bun {
			ps.Bun = append(ps.Bun, p.Name)
			if p.Desc != "" {
				ps.Descriptions[p.Name] = p.Desc
			}
		}
		for _, p := range richObj.Uv {
			ps.Uv = append(ps.Uv, p.Name)
			if p.Desc != "" {
				ps.Descriptions[p.Name] = p.Desc
			}
		}
		for _, p := range richObj.Cargo {
			ps.Cargo = append(ps.Cargo, p.Name)
			if p.Desc != "" {
				ps.Descriptions[p.Name] = p.Desc
			}
		}
		for _, p := range richObj.Go {
			ps.Go = append(ps.Go, p.Name)
			if p.Desc != "" {
				ps.Descriptions[p.Name] = p.Desc
			}
		}
		return nil
	}

	// Try typed object array: [{"name":"x","type":"formula|cask|tap|npm|bun","desc":"..."}]
	var typed []struct {
		Name string `json:"name"`
		Type string `json:"type"`
		Desc string `json:"desc"`
	}
	if err := json.Unmarshal(data, &typed); err == nil && len(typed) > 0 && typed[0].Name != "" {
		ps.Descriptions = make(map[string]string)
		for _, p := range typed {
			switch p.Type {
			case "cask":
				ps.Casks = append(ps.Casks, p.Name)
			case "tap":
				ps.Taps = append(ps.Taps, p.Name)
			case "npm":
				ps.Npm = append(ps.Npm, p.Name)
			case "bun":
				ps.Bun = append(ps.Bun, p.Name)
			case "uv":
				ps.Uv = append(ps.Uv, p.Name)
			case "cargo":
				ps.Cargo = append(ps.Cargo, p.Name)
			case "go":
				ps.Go = append(ps.Go, p.Name)
			default:
				ps.Formulae = append(ps.Formulae, p.Name)
			}
			if p.Desc != "" {
				ps.Descriptions[p.Name] = p.Desc
			}
		}
		return nil
	}

	// Try flat string array.
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		ps.Formulae = arr
		return nil
	}

	return fmt.Errorf("packages must be an object {formulae,casks,taps,npm,bun} or an array")
}

// MarshalJSON always outputs the canonical format: plain string arrays.
// This is the format the server expects for snapshot uploads.
// Descriptions are not serialised (they are runtime-only, populated during unmarshal).
func (ps PackageSnapshot) MarshalJSON() ([]byte, error) {
	type alias PackageSnapshot
	return json.Marshal(alias(ps))
}

type MacOSPref struct {
	Domain string `json:"domain"`
	Key    string `json:"key"`
	Type   string `json:"type"`
	Value  string `json:"value"`
	Desc   string `json:"desc"`
	// Host selects the defaults scope. "" = main domain (default),
	// "currentHost" = -currentHost / ByHost. Some macOS prefs (notably the
	// com.apple.controlcenter menu bar dropdown mode on Sequoia) live
	// per-host; writing to the main domain is a silent no-op for those.
	Host string `json:"host,omitempty"`
	// Unset is true when `defaults read` had no value for this key on the
	// source machine — Value then holds the catalog's default for display
	// only. Unset prefs are informational: restore skips them, diff ignores
	// them on either side, and publish filters them out.
	Unset bool `json:"unset,omitempty"`
}

type GitSnapshot struct {
	UserName  string `json:"user_name"`
	UserEmail string `json:"user_email"`
}

type DevTool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type ShellSnapshot struct {
	OhMyZsh bool     `json:"oh_my_zsh"`
	Theme   string   `json:"theme"`
	Plugins []string `json:"plugins"`
}

type CatalogMatch struct {
	Matched   []string `json:"matched"`
	Unmatched []string `json:"unmatched"`
	MatchRate float64  `json:"match_rate"`
}

// UnmanagedApp represents a macOS .app found in /Applications (or ~/Applications)
// that is not managed by Homebrew, is not a Mac App Store or Apple system app,
// and has no matching Homebrew Cask.
type UnmanagedApp struct {
	Name     string `json:"name"`
	BundleID string `json:"bundle_id,omitempty"`
}

// DetectedCask records an app or binary found outside Homebrew that matched a
// Homebrew Cask in the index. Unambiguous app matches are auto-merged into
// Packages.Casks; ambiguous matches are kept here for informational review only.
type DetectedCask struct {
	Token      string   `json:"token"`
	SourcePath string   `json:"source_path"`
	SourceKind string   `json:"source_kind"` // "app" | "bin"
	Ambiguous  bool     `json:"ambiguous,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
}
