package ecosystem

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type cargoManager struct{}

// Cargo returns the Manager for `cargo install` crates.
func Cargo() Manager { return cargoManager{} }

func (cargoManager) Name() string { return "cargo" }

func (cargoManager) IsAvailable() bool {
	_, err := currentRunner().LookPath("cargo")
	return err == nil
}

// ParseCargoList extracts crates.io crate names from `cargo install --list` stdout,
// naturally excluding rustup proxy binaries and skipping local path installs.
// Format:
//
//	ripgrep v14.1.0:
//	    rg
//	local-tool v0.1.0 (/path/to/local):
//	    local-tool
func ParseCargoList(output string) []string {
	crates := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if !strings.HasSuffix(trimmed, ":") || strings.Contains(trimmed, "(") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}
		name := fields[0]
		if !seen[name] {
			seen[name] = true
			crates = append(crates, name)
		}
	}
	return crates
}

func (m cargoManager) List(ctx context.Context) ([]string, error) {
	if !m.IsAvailable() {
		return []string{}, nil
	}
	out, err := currentRunner().OutputContext(ctx, "cargo", "install", "--list")
	if err != nil {
		return []string{}, fmt.Errorf("cargo install --list: %w", err)
	}
	return ParseCargoList(out), nil
}

func (cargoManager) Install(ctx context.Context, pkgs []string, dryRun bool) ([]string, error) {
	if len(pkgs) == 0 {
		return nil, nil
	}
	if dryRun {
		return pkgs, nil
	}
	var installed []string
	var errs []error
	for _, pkg := range pkgs {
		if _, err := currentRunner().CombinedOutputContext(ctx, "cargo", "install", pkg); err != nil {
			errs = append(errs, fmt.Errorf("cargo install %s: %w", pkg, err))
			continue
		}
		installed = append(installed, pkg)
	}
	return installed, errors.Join(errs...)
}

func (cargoManager) Uninstall(ctx context.Context, pkgs []string, dryRun bool) error {
	if len(pkgs) == 0 || dryRun {
		return nil
	}
	var errs []error
	for _, pkg := range pkgs {
		if _, err := currentRunner().CombinedOutputContext(ctx, "cargo", "uninstall", pkg); err != nil {
			errs = append(errs, fmt.Errorf("cargo uninstall %s: %w", pkg, err))
		}
	}
	return errors.Join(errs...)
}
