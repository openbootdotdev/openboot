package installer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openbootdotdev/openboot/internal/config"
)

type recordingReporter struct {
	infos []string
}

func (r *recordingReporter) Header(string)   {}
func (r *recordingReporter) Info(msg string) { r.infos = append(r.infos, msg) }
func (r *recordingReporter) Success(string)  {}
func (r *recordingReporter) Warn(string)     {}
func (r *recordingReporter) Error(string)    {}
func (r *recordingReporter) Muted(string)    {}

func TestPlanFromSnapshot_CarriesUnmanagedApps(t *testing.T) {
	opts := &config.InstallOptions{DryRun: true, Silent: true}
	st := &config.InstallState{
		SelectedPkgs: map[string]bool{},
		SnapshotUnmanagedApps: []config.UnmanagedApp{
			{Name: "Internal Tool", BundleID: "com.example.internal"},
		},
	}

	plan := PlanFromSnapshot(opts, st)
	assert.Equal(t, st.SnapshotUnmanagedApps, plan.UnmanagedApps)
}

func TestPlanFromRemoteConfig_CarriesUnmanagedApps(t *testing.T) {
	opts := &config.InstallOptions{DryRun: true, Silent: true}
	rc := &config.RemoteConfig{
		UnmanagedApps: []config.UnmanagedApp{
			{Name: "Custom App", BundleID: "com.example.custom"},
		},
	}
	st := &config.InstallState{RemoteConfig: rc}

	plan, err := Plan(opts, st)
	require.NoError(t, err)
	assert.Equal(t, rc.UnmanagedApps, plan.UnmanagedApps)
}

func TestShowUnmanagedAppsChecklist(t *testing.T) {
	rec := &recordingReporter{}
	plan := InstallPlan{
		DryRun: true,
		UnmanagedApps: []config.UnmanagedApp{
			{Name: "Internal Tool", BundleID: "com.example.internal"},
			{Name: "Standalone App"},
		},
	}

	showCompletionFromPlan(plan, rec, 0)
	assert.Contains(t, rec.infos, "Apps not in Homebrew (install manually):")
	assert.Contains(t, rec.infos, "  - Internal Tool (com.example.internal)")
	assert.Contains(t, rec.infos, "  - Standalone App")
}
