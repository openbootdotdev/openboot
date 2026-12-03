package installer

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/openbootdotdev/openboot/internal/config"
	"github.com/openbootdotdev/openboot/internal/system"
	"github.com/openbootdotdev/openboot/internal/ui"
)

var (
	lookPathFn       = exec.LookPath
	runScriptInDirFn = system.RunCommandInDir
)

// applyScripts executes declarative ScriptInstall entries behind the same RCE
// gate as applyPostInstall. Entries whose CheckBin is already on PATH are
// skipped via exec.LookPath (never via shell execution).
func applyScripts(plan InstallPlan, r Reporter) error {
	if len(plan.Scripts) == 0 {
		return nil
	}

	var pending []config.ScriptInstall
	skipped := 0
	for _, s := range plan.Scripts {
		if s.CheckBin != "" {
			if _, err := lookPathFn(s.CheckBin); err == nil {
				skipped++
				continue
			}
		}
		pending = append(pending, s)
	}

	if len(pending) == 0 {
		r.Success(fmt.Sprintf("All custom scripts already satisfied (%d skipped)", skipped))
		ui.Println()
		return nil
	}

	if !plan.DryRun && (plan.Silent || !system.HasTTY()) && !plan.AllowPostInstall {
		r.Warn("Skipping custom install scripts in silent mode (use --allow-post-install to enable)")
		ui.Println()
		return nil
	}

	var previewParts []string
	for _, s := range pending {
		previewParts = append(previewParts, fmt.Sprintf("# %s\n%s", s.Name, s.Cmd))
	}
	preview := strings.Join(previewParts, "\n\n")

	r.Info(fmt.Sprintf("Custom install scripts (%d pending, %d already installed):", len(pending), skipped))
	ui.Println()
	ui.PrintScriptPreview(preview)
	ui.Println()

	if !plan.DryRun && !plan.Silent && system.HasTTY() {
		run, err := ui.Confirm("Run custom install script(s)?", false)
		if err != nil {
			return fmt.Errorf("confirm custom scripts: %w", err)
		}
		if !run {
			r.Muted("Skipping custom install scripts")
			ui.Println()
			return nil
		}
	}

	if plan.DryRun {
		ui.DryRunMsg("Would run %d custom install script(s)", len(pending))
		ui.Println()
		return nil
	}

	home, err := system.HomeDir()
	if err != nil {
		return fmt.Errorf("home dir: %w", err)
	}

	for _, s := range pending {
		r.Info(fmt.Sprintf("Running %s...", s.Name))
		if err := runScriptInDirFn(home, "/bin/zsh", "-c", s.Cmd); err != nil {
			ui.Println()
			return fmt.Errorf("custom script %s: %w", s.Name, err)
		}
	}
	r.Success("Custom install scripts complete")
	ui.Println()
	return nil
}
