package ecosystem

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type bunManager struct{}

// Bun returns the Manager for global bun packages.
func Bun() Manager { return bunManager{} }

func (bunManager) Name() string { return "bun" }

func (bunManager) IsAvailable() bool {
	_, err := currentRunner().LookPath("bun")
	return err == nil
}

// bunListEntryRe matches a single `bun pm ls -g` entry line after tree-drawing
// characters are stripped: `<name>@<version>` where version starts with a digit or `v`.
var bunListEntryRe = regexp.MustCompile(`^([@a-zA-Z0-9._/-]+)@[0-9vV]`)

// ParseBunList extracts global package names from `bun pm ls -g` stdout.
func ParseBunList(output string) []string {
	packages := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "├└│─ \t")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := bunListEntryRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := m[1]
		if name == "" || name == "bun" || seen[name] {
			continue
		}
		seen[name] = true
		packages = append(packages, name)
	}
	return packages
}

func (m bunManager) List(ctx context.Context) ([]string, error) {
	if !m.IsAvailable() {
		return []string{}, nil
	}
	out, err := currentRunner().OutputContext(ctx, "bun", "pm", "ls", "-g")
	if err != nil {
		return []string{}, fmt.Errorf("bun pm ls -g: %w", err)
	}
	return ParseBunList(out), nil
}

func (bunManager) Install(ctx context.Context, pkgs []string, dryRun bool) ([]string, error) {
	if len(pkgs) == 0 {
		return nil, nil
	}
	if dryRun {
		return pkgs, nil
	}
	var installed []string
	var errs []error
	for _, pkg := range pkgs {
		if _, err := currentRunner().CombinedOutputContext(ctx, "bun", "add", "-g", pkg); err != nil {
			errs = append(errs, fmt.Errorf("bun add -g %s: %w", pkg, err))
			continue
		}
		installed = append(installed, pkg)
	}
	return installed, errors.Join(errs...)
}

func (bunManager) Uninstall(ctx context.Context, pkgs []string, dryRun bool) error {
	if len(pkgs) == 0 || dryRun {
		return nil
	}
	var errs []error
	for _, pkg := range pkgs {
		if _, err := currentRunner().CombinedOutputContext(ctx, "bun", "remove", "-g", pkg); err != nil {
			errs = append(errs, fmt.Errorf("bun remove -g %s: %w", pkg, err))
		}
	}
	return errors.Join(errs...)
}
