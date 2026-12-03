package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRemoteConfig_Validate_EcosystemsAndScripts(t *testing.T) {
	t.Run("valid ecosystems and scripts pass", func(t *testing.T) {
		rc := &RemoteConfig{
			Bun:   PackageEntryList{{Name: "@openai/codex"}},
			Uv:    PackageEntryList{{Name: "ruff"}},
			Cargo: PackageEntryList{{Name: "ripgrep"}},
			Go:    PackageEntryList{{Name: "github.com/air-verse/air"}},
			Scripts: []ScriptInstall{
				{Name: "claude-code", CheckBin: "claude", Cmd: "curl -fsSL https://claude.ai/install.sh | bash"},
			},
		}
		assert.NoError(t, rc.Validate())
	})

	t.Run("flag injection rejected in bun/uv/cargo/go", func(t *testing.T) {
		assert.Error(t, (&RemoteConfig{Uv: PackageEntryList{{Name: "--evil"}}}).Validate())
		assert.Error(t, (&RemoteConfig{Cargo: PackageEntryList{{Name: "-f"}}}).Validate())
		assert.Error(t, (&RemoteConfig{Bun: PackageEntryList{{Name: "--global"}}}).Validate())
		assert.Error(t, (&RemoteConfig{Go: PackageEntryList{{Name: "github.com/a/../b"}}}).Validate())
		assert.Error(t, (&RemoteConfig{Go: PackageEntryList{{Name: "localonly/pkg"}}}).Validate())
	})

	t.Run("shell injection in check_bin rejected", func(t *testing.T) {
		for _, bad := range []string{"claude; rm -rf /", "/usr/bin/claude", "-v", "a b", "$(whoami)"} {
			rc := &RemoteConfig{
				Scripts: []ScriptInstall{{Name: "x", CheckBin: bad, Cmd: "echo hi"}},
			}
			assert.Error(t, rc.Validate(), "check_bin %q must be rejected", bad)
		}
	})

	t.Run("empty script name or cmd rejected", func(t *testing.T) {
		assert.Error(t, (&RemoteConfig{Scripts: []ScriptInstall{{Name: "", Cmd: "echo hi"}}}).Validate())
		assert.Error(t, (&RemoteConfig{Scripts: []ScriptInstall{{Name: "x", Cmd: "   "}}}).Validate())
	})
}
