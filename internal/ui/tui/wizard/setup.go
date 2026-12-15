package wizard

import (
	"fmt"
	"maps"
	"slices"

	"github.com/openbootdotdev/openboot/internal/config"
)

// configChoices builds the package picker and, only for marked configs, the
// shortcuts to review. Keep the Custom selection independent of both shortcuts.
func configChoices(rc *config.RemoteConfig) ([]config.Category, map[string]bool, []loadout) {
	groups := []struct {
		manager, label string
		entries        config.PackageEntryList
	}{
		{"brew", "cli tools", rc.Packages},
		{"cask", "apps", rc.Casks},
		{"npm", "npm", rc.Npm},
		{"bun", "bun", rc.Bun},
		{"uv", "uv", rc.Uv},
		{"cargo", "cargo", rc.Cargo},
		{"go", "go", rc.Go},
	}
	marked := false
	for _, g := range groups {
		if slices.ContainsFunc(g.entries, func(e config.PackageEntry) bool { return e.Essential }) {
			marked = true
			break
		}
	}

	var cats []config.Category
	full, quick := map[string]bool{}, map[string]bool{}
	for _, g := range groups {
		if len(g.entries) == 0 {
			continue
		}
		// Unmarked configs retain the original brew/cask/npm picker.
		if !marked && g.manager != "brew" && g.manager != "cask" && g.manager != "npm" {
			continue
		}
		cat := config.Category{Name: g.label}
		for _, e := range g.entries {
			p := config.Package{Name: e.Name, Description: e.Desc, IsCask: g.manager == "cask", IsNpm: g.manager == "npm"}
			if marked {
				p.Manager = g.manager
			}
			cat.Packages = append(cat.Packages, p)
			full[p.SelectionKey()] = true
			if e.Essential {
				quick[p.SelectionKey()] = true
			}
		}
		cats = append(cats, cat)
	}
	if !marked {
		return cats, full, nil
	}
	var choices []loadout
	if len(quick) < len(full) {
		choices = append(choices, loadout{name: "Quick Setup", selection: quick})
	}
	choices = append(choices, loadout{name: "Full Setup", selection: full}, loadout{name: "Custom Setup"})
	return cats, maps.Clone(full), choices
}

func (m Model) hasSetupChoices() bool {
	return m.rc != nil && len(m.loadouts) > 0
}

// Use the same row positions as the preset picker for keyboard and mouse.
func (m Model) setupMenu(pad string) []string {
	lines := []string{pad + fg(cTextHi).Bold(true).Render("Choose your setup"), ""}
	for i, choice := range m.loadouts {
		cursor, style := "  ", fg(cText)
		if i == m.loadCur {
			cursor, style = fg(cAccent).Render("❯ "), fg(cTextHi).Bold(true)
		}
		detail := "Select manually"
		if n := len(choice.selection); n == 1 {
			detail = "1 package"
		} else if n > 1 {
			detail = fmt.Sprintf("%d packages", n)
		}
		present := 0
		for key := range choice.selection {
			if m.installed[key] {
				present++
			}
		}
		if present > 0 {
			detail += fmt.Sprintf(" · %d already present", present)
		}
		line := cursor + style.Render(padTo(choice.name, 16)) + fg(cMuted).Render(detail)
		if i == m.hoverRow {
			line = hoverBg(line)
		}
		lines = append(lines, pad+line)
	}
	if len(m.loadouts) == 3 && !m.opts.PackagesOnly {
		lines = append(lines, "", pad+fg(cDim2).Render("Quick Setup also applies your environment settings."))
	}
	return lines
}
