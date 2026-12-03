package ecosystem

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Manager is the uniform batch interface implemented by non-Homebrew toolchains
// (bun, uv, cargo, go).
type Manager interface {
	Name() string
	IsAvailable() bool
	List(ctx context.Context) ([]string, error)
	Install(ctx context.Context, pkgs []string, dryRun bool) (installed []string, err error)
	Uninstall(ctx context.Context, pkgs []string, dryRun bool) error
}

// All returns all supported ecosystem managers in deterministic execution order.
func All() []Manager {
	return []Manager{Bun(), Uv(), Cargo(), Go()}
}

// NormalizePackage returns the canonical identity for comparing a requested
// package entry against an installed package list. For Go packages, any
// "@version" suffix (e.g. "@latest" or "@v1.61.5") is stripped because
// `go version -m` reports the bare package path.
func NormalizePackage(eco, pkg string) string {
	if eco == "go" {
		base, _, _ := strings.Cut(pkg, "@")
		return base
	}
	return pkg
}

// ByName returns the Manager for name, or nil if unknown.
func ByName(name string) Manager {
	switch name {
	case "bun":
		return Bun()
	case "uv":
		return Uv()
	case "cargo":
		return Cargo()
	case "go":
		return Go()
	default:
		return nil
	}
}

// RefreshPATH appends any existing standard developer bin directories that are
// not yet in the process PATH, so runtimes installed during Stage 1 (Homebrew)
// are immediately discoverable via LookPath in Stage 2.
func RefreshPATH() {
	candidates := []string{
		"/opt/homebrew/bin",
		"/opt/homebrew/sbin",
		"/usr/local/bin",
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates,
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(home, "go", "bin"),
		)
	}

	current := os.Getenv("PATH")
	parts := filepath.SplitList(current)
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		if p != "" {
			seen[filepath.Clean(p)] = true
		}
	}

	added := false
	for _, dir := range candidates {
		clean := filepath.Clean(dir)
		if seen[clean] {
			continue
		}
		if fi, err := os.Stat(clean); err == nil && fi.IsDir() {
			parts = append(parts, clean)
			seen[clean] = true
			added = true
		}
	}
	if added {
		_ = os.Setenv("PATH", strings.Join(parts, string(os.PathListSeparator)))
	}
}
