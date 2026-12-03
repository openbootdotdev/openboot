package ecosystem

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type uvManager struct{}

// Uv returns the Manager for `uv tool` packages.
func Uv() Manager { return uvManager{} }

func (uvManager) Name() string { return "uv" }

func (uvManager) IsAvailable() bool {
	_, err := currentRunner().LookPath("uv")
	return err == nil
}

// ParseUvToolList extracts tool names from `uv tool list` stdout.
// Format:
//
//	ruff v0.8.0
//	- ruff
func ParseUvToolList(output string) []string {
	tools := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "-") {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(strings.ToLower(trimmed), "no tools") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}
		ver := fields[1]
		if !strings.HasPrefix(ver, "v") && (len(ver) == 0 || ver[0] < '0' || ver[0] > '9') {
			continue
		}
		name := fields[0]
		if !seen[name] {
			seen[name] = true
			tools = append(tools, name)
		}
	}
	return tools
}

func (m uvManager) List(ctx context.Context) ([]string, error) {
	if !m.IsAvailable() {
		return []string{}, nil
	}
	out, err := currentRunner().OutputContext(ctx, "uv", "tool", "list")
	if err != nil {
		return []string{}, fmt.Errorf("uv tool list: %w", err)
	}
	return ParseUvToolList(out), nil
}

func (uvManager) Install(ctx context.Context, pkgs []string, dryRun bool) ([]string, error) {
	if len(pkgs) == 0 {
		return nil, nil
	}
	if dryRun {
		return pkgs, nil
	}
	var installed []string
	var errs []error
	for _, pkg := range pkgs {
		if _, err := currentRunner().CombinedOutputContext(ctx, "uv", "tool", "install", pkg); err != nil {
			errs = append(errs, fmt.Errorf("uv tool install %s: %w", pkg, err))
			continue
		}
		installed = append(installed, pkg)
	}
	return installed, errors.Join(errs...)
}

func (uvManager) Uninstall(ctx context.Context, pkgs []string, dryRun bool) error {
	if len(pkgs) == 0 || dryRun {
		return nil
	}
	var errs []error
	for _, pkg := range pkgs {
		if _, err := currentRunner().CombinedOutputContext(ctx, "uv", "tool", "uninstall", pkg); err != nil {
			errs = append(errs, fmt.Errorf("uv tool uninstall %s: %w", pkg, err))
		}
	}
	return errors.Join(errs...)
}
