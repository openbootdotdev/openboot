package ecosystem

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type goManager struct{}

// Go returns the Manager for `go install` binaries.
func Go() Manager { return goManager{} }

func (goManager) Name() string { return "go" }

func (goManager) IsAvailable() bool {
	_, err := currentRunner().LookPath("go")
	return err == nil
}

// ParseGoVersionM parses `go version -m <bin>` output and returns the remote
// installable package path (e.g. "github.com/air-verse/air"), or "" if the
// binary is a local/devel build or not a remote domain module.
func ParseGoVersionM(output string) string {
	var pkgPath, modVer string
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "path":
			pkgPath = fields[1]
		case "mod":
			if len(fields) >= 3 {
				modVer = fields[2]
			}
		}
	}

	if pkgPath == "" || pkgPath == "command-line-arguments" {
		return ""
	}
	if modVer == "" || modVer == "(devel)" {
		return ""
	}
	firstSeg, _, hasSlash := strings.Cut(pkgPath, "/")
	if !hasSlash || !strings.Contains(firstSeg, ".") {
		return ""
	}
	return pkgPath
}

func goBinDir(ctx context.Context) string {
	if out, err := currentRunner().OutputContext(ctx, "go", "env", "GOBIN"); err == nil && strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out)
	}
	if out, err := currentRunner().OutputContext(ctx, "go", "env", "GOPATH"); err == nil && strings.TrimSpace(out) != "" {
		first := filepath.SplitList(strings.TrimSpace(out))[0]
		if first != "" {
			return filepath.Join(first, "bin")
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "go", "bin")
	}
	return ""
}

func (m goManager) List(ctx context.Context) ([]string, error) {
	if !m.IsAvailable() {
		return []string{}, nil
	}
	binDir := goBinDir(ctx)
	if binDir == "" {
		return []string{}, nil
	}
	entries, err := os.ReadDir(binDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return []string{}, fmt.Errorf("read go bin dir: %w", err)
	}

	seen := make(map[string]bool)
	var pkgs []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		fullPath := filepath.Join(binDir, e.Name())
		fi, err := os.Stat(fullPath)
		if err != nil || !fi.Mode().IsRegular() || fi.Mode()&0111 == 0 {
			continue
		}
		out, err := currentRunner().OutputContext(ctx, "go", "version", "-m", fullPath)
		if err != nil {
			continue
		}
		pkg := ParseGoVersionM(out)
		if pkg != "" && !seen[pkg] {
			seen[pkg] = true
			pkgs = append(pkgs, pkg)
		}
	}
	sort.Strings(pkgs)
	return pkgs, nil
}

func (goManager) Install(ctx context.Context, pkgs []string, dryRun bool) ([]string, error) {
	if len(pkgs) == 0 {
		return nil, nil
	}
	if dryRun {
		return pkgs, nil
	}
	var installed []string
	var errs []error
	for _, pkg := range pkgs {
		target := pkg
		if !strings.Contains(target, "@") {
			target += "@latest"
		}
		if _, err := currentRunner().CombinedOutputContext(ctx, "go", "install", target); err != nil {
			errs = append(errs, fmt.Errorf("go install %s: %w", target, err))
			continue
		}
		installed = append(installed, pkg)
	}
	return installed, errors.Join(errs...)
}

func (m goManager) Uninstall(ctx context.Context, pkgs []string, dryRun bool) error {
	if len(pkgs) == 0 || dryRun {
		return nil
	}
	binDir := goBinDir(ctx)
	if binDir == "" {
		return nil
	}
	want := make(map[string]bool, len(pkgs))
	for _, p := range pkgs {
		want[NormalizePackage("go", p)] = true
	}
	entries, err := os.ReadDir(binDir)
	if err != nil {
		return nil
	}
	var errs []error
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		fullPath := filepath.Join(binDir, e.Name())
		out, err := currentRunner().OutputContext(ctx, "go", "version", "-m", fullPath)
		if err != nil {
			continue
		}
		if want[ParseGoVersionM(out)] {
			if rmErr := os.Remove(fullPath); rmErr != nil {
				errs = append(errs, fmt.Errorf("remove go binary %s: %w", fullPath, rmErr))
			}
		}
	}
	return errors.Join(errs...)
}
