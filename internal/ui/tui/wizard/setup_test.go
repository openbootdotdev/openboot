package wizard

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openbootdotdev/openboot/internal/config"
)

func TestSetupMenuVisibility(t *testing.T) {
	for _, tc := range []struct {
		name       string
		marked     int
		wantScreen screen
		quick      bool
	}{
		{"legacy", 0, scrSelect, false},
		{"subset", 1, scrBoot, true},
		{"all", 2, scrBoot, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rc := &config.RemoteConfig{Packages: config.PackageEntryList{
				{Name: "one", Essential: tc.marked > 0},
				{Name: "two", Essential: tc.marked > 1},
			}}
			m := finishProbes(sizedConfig(rc))
			require.Equal(t, tc.wantScreen, m.screen)
			frame := m.View()
			if tc.marked == 0 {
				assert.NotContains(t, frame, "Choose your setup")
				assert.Equal(t, 2, m.selCount())
				return
			}
			assert.Contains(t, frame, "Choose your setup")
			assert.Contains(t, frame, "Full Setup")
			assert.Contains(t, frame, "2 packages")
			assert.Contains(t, frame, "Custom Setup")
			assert.Contains(t, frame, "Select manually")
			if tc.quick {
				assert.Contains(t, frame, "Quick Setup")
				assert.Contains(t, frame, "1 package")
			} else {
				assert.NotContains(t, frame, "Quick Setup")
			}
			m = send(m, key("enter"))
			require.Equal(t, scrConfirm, m.screen)
			assert.Len(t, m.preview.Formulae, tc.marked)
			assert.False(t, m.confirmed)
		})
	}
}

func TestQuickSetupPreservesEnvironmentAndFullConfig(t *testing.T) {
	rc := testRemoteConfig()
	rc.Packages[0].Essential = true
	rc.Casks[0].Essential = true
	rc.Taps = []string{"acme/tap"}
	rc.MacOSPrefs = []config.RemoteMacOSPref{{Domain: "com.apple.dock", Key: "autohide", Type: "bool", Value: "true"}}
	rc.DockApps = []string{"Warp"}
	rc.LoginItems = []config.LoginItem{{Name: "Warp"}}
	m := sizedConfig(rc)
	m.opts.DryRun = true
	m = send(finishProbes(m), key("enter"))
	require.Equal(t, scrConfirm, m.screen)
	assert.Contains(t, m.View(), "Dry-run preview · Quick Setup")
	m = send(m, key("enter"))
	require.True(t, m.confirmed && m.quit)
	assert.Equal(t, m.preview, m.plan)
	assert.True(t, m.plan.DryRun)
	assert.Equal(t, []string{"cowsay"}, m.plan.Formulae)
	assert.Equal(t, []string{"warp"}, m.plan.Casks)
	assert.Empty(t, m.plan.Npm)
	assert.Equal(t, rc.Taps, m.plan.Taps)
	assert.Equal(t, rc.DotfilesRepo, m.plan.DotfilesURL)
	assert.True(t, m.plan.InstallOhMyZsh)
	assert.Equal(t, rc.Shell.Theme, m.plan.ShellTheme)
	assert.Len(t, m.plan.MacOSPrefs, 1)
	assert.Equal(t, rc.DockApps, m.plan.DockApps)
	assert.Len(t, m.plan.LoginItems, 1)
	assert.Equal(t, rc.PostInstall, m.plan.PostInstall)
	assert.Len(t, m.plan.RemoteConfig.Packages, 1)
	assert.Equal(t, []string{"cowsay", "fortune"}, rc.Packages.Names())

	// The essentials are present on the next run. Both choices must still
	// let the user apply environment settings, even with zero new packages.
	next := finishProbes(sizedConfig(rc))
	next.installed = map[string]bool{"brew:cowsay": true, "cask:warp": true}
	quick := send(next, key("enter"))
	require.Equal(t, scrConfirm, quick.screen)
	assert.Contains(t, quick.View(), "0 to install")
	assert.Contains(t, quick.View(), "2 already present")
	assert.Empty(t, quick.preview.Formulae)
	assert.Empty(t, quick.preview.Casks)
	assert.True(t, quick.preview.InstallOhMyZsh)
	full := send(send(next, key("down")), key("enter"))
	require.Equal(t, scrConfirm, full.screen)
	assert.Equal(t, []string{"fortune"}, full.preview.Formulae)
	assert.Empty(t, full.preview.Casks)
	assert.Equal(t, []string{"left-pad"}, full.preview.Npm)
}

func TestSetupCustomAndBack(t *testing.T) {
	rc := testRemoteConfig()
	rc.Packages[0].Essential = true
	m := finishProbes(sizedConfig(rc))
	m = send(m, tea.MouseMsg{X: 8, Y: 13, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	require.Equal(t, scrSelect, m.screen)
	assert.Equal(t, 4, m.selCount())
	m = send(m, key("space"))
	m = send(m, key("enter"))
	require.Equal(t, scrConfirm, m.screen)
	assert.Equal(t, []string{"fortune"}, m.preview.Formulae)
	m = send(m, key("esc"))
	require.Equal(t, scrSelect, m.screen)
	m = send(m, key("esc"))
	require.Equal(t, scrBoot, m.screen)
	m = send(m, key("2"))
	require.Equal(t, scrConfirm, m.screen)
	assert.Equal(t, []string{"cowsay", "fortune"}, m.preview.Formulae)
	m = send(m, key("esc"))
	require.Equal(t, scrBoot, m.screen)
	m = send(m, key("c"))
	require.Equal(t, scrSelect, m.screen)
	assert.Equal(t, 3, m.selCount(), "custom edits survive a visit to Full")
	m = send(m, key("esc"))
	m = send(m, key("q"))
	assert.True(t, m.quit)
	assert.False(t, m.confirmed)
}

func TestSetupSeparatesManagers(t *testing.T) {
	rc := &config.RemoteConfig{
		Packages: config.PackageEntryList{{Name: "ruff"}},
		Uv:       config.PackageEntryList{{Name: "ruff", Essential: true}},
		Npm:      config.PackageEntryList{{Name: "prettier", Essential: true}},
		Bun:      config.PackageEntryList{{Name: "prettier"}},
		Cargo:    config.PackageEntryList{{Name: "bat", Essential: true}},
		Go:       config.PackageEntryList{{Name: "example.com/tool@latest", Essential: true}},
	}
	m := finishProbes(sizedConfig(rc))
	assert.Contains(t, m.View(), "4 packages")
	assert.Contains(t, m.View(), "6 packages")
	m.installed = map[string]bool{"brew:ruff": true}
	quick := send(m, key("1"))
	assert.Empty(t, quick.preview.Formulae)
	assert.Equal(t, []string{"ruff"}, quick.preview.Uv)
	assert.Equal(t, []string{"prettier"}, quick.preview.Npm)
	assert.Empty(t, quick.preview.Bun)
	assert.Equal(t, []string{"bat"}, quick.preview.Cargo)
	assert.Equal(t, []string{"example.com/tool@latest"}, quick.preview.Go)
	full := send(m, key("2"))
	assert.Equal(t, 5, full.toInstallCount())
	assert.Equal(t, []string{"prettier"}, full.preview.Bun)
	assert.Equal(t, []string{"prettier"}, full.preview.Npm)
	custom := send(m, key("c"))
	custom = send(custom, key("left"))
	custom = send(custom, key("down"))
	custom = send(custom, key("right"))
	custom = send(custom, key("space"))
	custom = send(custom, key("enter"))
	assert.Empty(t, custom.preview.Npm)
	assert.Equal(t, []string{"prettier"}, custom.preview.Bun)
}
