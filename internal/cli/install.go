package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/openbootdotdev/openboot/internal/auth"
	"github.com/openbootdotdev/openboot/internal/config"
	"github.com/openbootdotdev/openboot/internal/installer"
	syncpkg "github.com/openbootdotdev/openboot/internal/sync"
	"github.com/openbootdotdev/openboot/internal/system"
	"github.com/openbootdotdev/openboot/internal/ui"
	"github.com/openbootdotdev/openboot/internal/ui/tui"
	"github.com/openbootdotdev/openboot/internal/ui/tui/wizard"
)

// installCfg is the config instance used by the install subcommand.
var installCfg = &config.Config{}

var installCmd = &cobra.Command{
	Use:   "install [source]",
	Short: "Set up your Mac dev environment",
	Long: `Install and configure your Mac development environment.

Source resolution (positional argument, in order):
  1. ./path, /path, or *.json  → local file
  2. user/slug                  → openboot.dev config
  3. preset name                → built-in preset (minimal, developer, full)
  4. other word                 → treated as an openboot.dev alias

With no arguments, resumes from your saved sync source (or runs the interactive
wizard if you have never synced before).

When a config marks some packages with "essential": true, the wizard offers
Quick Setup for those packages, Full Setup for all, and Custom Setup to pick
manually. Quick Setup still applies the configured environment settings.

Explicit flags (--from, --user, -p) take precedence over the positional argument.`,
	Example: `  # Interactive setup (or resume last sync)
  openboot install

  # Start with a built-in preset
  openboot install -p developer

  # Install from your cloud config
  openboot install -u githubusername

  # Install from a specific cloud config
  openboot install alice/dev-setup

  # Install from a local file or snapshot
  openboot install --from ./backup.json

  # Preview changes without installing
  openboot install --dry-run`,
	Args:         cobra.MaximumNArgs(1),
	SilenceUsage: true,
	RunE:         runInstallCmd,
}

func init() {
	installCmd.Flags().SortFlags = false

	installCmd.Flags().StringVarP(&installCfg.Preset, "preset", "p", "", "use a preset: minimal, developer, full")
	installCmd.Flags().StringVarP(&installCfg.User, "user", "u", "", "install from an alias or openboot.dev/username/slug config")
	installCmd.Flags().String("from", "", "install from a local config or snapshot JSON file")
	installCmd.Flags().BoolVarP(&installCfg.Silent, "silent", "s", false, "non-interactive mode (no TTY prompts; for scripts and e2e)")
	installCmd.Flags().BoolVar(&installCfg.DryRun, "dry-run", false, "preview changes without installing")
	installCmd.Flags().BoolVar(&installCfg.PackagesOnly, "packages-only", false, "install packages only, skip system config")
	installCmd.Flags().String("pick", "", "comma-separated list of package names to install from a remote config (silent and interactive); fails if any name is unknown")

	installCmd.Flags().StringVar(&installCfg.Shell, "shell", "", "shell setup: install, skip")
	installCmd.Flags().StringVar(&installCfg.Macos, "macos", "", "macOS preferences: configure, skip")
	installCmd.Flags().StringVar(&installCfg.Dotfiles, "dotfiles", "", "dotfiles: clone, link, skip")
	installCmd.Flags().StringVar(&installCfg.PostInstall, "post-install", "", "post-install script: skip")

	installCmd.Flags().BoolVar(&installCfg.Update, "update", false, "update Homebrew and exit")
	installCmd.Flags().BoolVar(&installCfg.AllowPostInstall, "allow-post-install", false, "allow post-install scripts in silent mode")
}

// applyEnvOverrides applies environment variable overrides to cfg.
// Called at the start of runInstallCmd so env vars are respected on both
// the `openboot` root path and the `openboot install` subcommand path.
func applyEnvOverrides(cfg *config.Config) {
	if cfg.Silent {
		if name := os.Getenv("OPENBOOT_GIT_NAME"); name != "" {
			cfg.GitName = name
		}
		if email := os.Getenv("OPENBOOT_GIT_EMAIL"); email != "" {
			cfg.GitEmail = email
		}
	}
	if preset := os.Getenv("OPENBOOT_PRESET"); preset != "" && cfg.Preset == "" {
		cfg.Preset = preset
	}
	if user := os.Getenv("OPENBOOT_USER"); user != "" && cfg.User == "" {
		cfg.User = user
	}
}

func runInstallCmd(cmd *cobra.Command, args []string) error { //nolint:gocyclo // top-level install dispatch: routes source (sync / wizard / RemoteConfig) × mode (pick / silent / dry-run / update / linear); splitting the branch table scatters the flow
	applyEnvOverrides(installCfg)

	// --update is a standalone Homebrew maintenance mode. It does not consume
	// an install source or make package-selection decisions, so keep it out of
	// every wizard/customizer branch (including a saved sync source).
	if installCfg.Update {
		return installer.RunContext(cmd.Context(), installCfg)
	}

	if installCfg.RemoteConfig == nil {
		src, err := resolveInstallSource(cmd, args)
		if err != nil {
			return fmt.Errorf("resolve install source: %w", err)
		}

		if src.kind == sourceSyncSource {
			pickRaw, _ := cmd.Flags().GetString("pick")
			return runSyncInstall(cmd.Context(), src.syncSource, pickRaw)
		}

		if err := applyInstallSource(src); err != nil {
			return fmt.Errorf("apply install source: %w", err)
		}

		// --pick has no meaning in the wizard (it filters remote configs);
		// let it fall through to the existing "--pick requires a remote
		// config" error instead of silently dropping it.
		if pickRaw, _ := cmd.Flags().GetString("pick"); pickRaw == "" && shouldLaunchWizard(src) {
			return runInstallWizard(cmd.Context())
		}
	}

	pickRaw, _ := cmd.Flags().GetString("pick")
	if installCfg.RemoteConfig != nil {
		if pickRaw != "" {
			rc, perr := applyPickFlagToRemoteConfig(installCfg.RemoteConfig, pickRaw)
			if perr != nil {
				return perr
			}
			installCfg.RemoteConfig = rc
		} else if wizardMode(installCfg, system.HasTTY()) {
			// The full-screen config wizard owns the whole interactive flow
			// (select the config's packages → review → linear apply) —
			// replacing the linear 3-way prompt + customizer that used to
			// handle slug / -u / --from / alias, including dry-run previews.
			return runConfigWizard(cmd.Context(), installCfg.RemoteConfig)
		} else if !installCfg.Silent && (!installCfg.DryRun || system.HasTTY()) {
			rc, proceed, err := promptCustomizeAndApply(installCfg.RemoteConfig)
			if err != nil {
				return fmt.Errorf("customize config: %w", err)
			}
			if !proceed {
				ui.Info("Cancelled.")
				return nil
			}
			installCfg.RemoteConfig = rc
		}
	} else if pickRaw != "" {
		return fmt.Errorf("--pick requires a remote config; use the interactive wizard instead")
	}

	err := installer.RunContext(cmd.Context(), installCfg)
	if err == nil && !installCfg.DryRun {
		saveSyncSourceIfRemote(installCfg)
	}
	return err
}

// shouldLaunchWizard reports whether this run gets the full-screen wizard
// (boot probe → select → git → review) on a TTY: a bare `openboot install`,
// or a valid preset (-p / OPENBOOT_PRESET / positional), which enters the
// wizard with that loadout preselected on the select screen. Remote sources
// (--from, -u, slug, sync), --silent, --update, and non-TTY runs keep their
// dedicated flows. Dry-run is still interactive on a TTY; the returned plan
// carries DryRun through the normal preview-only apply.
func shouldLaunchWizard(src *installSource) bool {
	return wizardSource(src) && wizardMode(installCfg, system.HasTTY())
}

// wizardMode is the mode half of wizard routing. DryRun is intentionally not
// checked: previewing changes changes apply semantics, not the planning UI.
func wizardMode(cfg *config.Config, hasTTY bool) bool {
	return !cfg.Silent && !cfg.Update && hasTTY
}

// wizardSource is the source-kind half of the wizard-routing decision, split
// from the TTY/mode checks so it's testable without a terminal.
func wizardSource(src *installSource) bool {
	switch src.kind {
	case sourceNone:
		return true
	case sourcePreset:
		// Keep this check defensive even though applyInstallSource validates the
		// flag before routing.
		_, ok := config.GetPreset(installCfg.Preset)
		return ok
	default:
		return false
	}
}

// applyReviewedPlan applies a plan the wizard resolved, on the normal
// terminal. The alt-screen is torn down by the time we get here, which is the
// whole point: brew/npm results stream into the scrollback, so after a
// twenty-minute install the user can still scroll back, copy a failure, or
// pipe the output — none of which survived a full-screen install.
func applyReviewedPlan(ctx context.Context, plan installer.InstallPlan) error {
	err := installer.ApplyReviewedPlan(ctx, plan)
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("installation aborted — partially applied changes are logged in ~/.openboot/logs")
	}
	return err
}

// runInstallWizard runs the planning wizard for a bare or preset install, then
// applies what the user reviewed.
func runInstallWizard(ctx context.Context) error {
	plan, confirmed, err := wizard.Run(installCfg.Version, installCfg.ToInstallOptions())
	if err != nil {
		return fmt.Errorf("install wizard: %w", err)
	}
	if !confirmed {
		ui.Info("Cancelled.")
		return nil
	}
	return applyReviewedPlan(ctx, plan)
}

// runConfigWizard runs the planning wizard in config mode for a fetched remote
// config, then applies what the user reviewed. The plan carries the config's
// post-install script through to applyPostInstall's own preview + confirm,
// which now works because we're on a normal terminal.
func runConfigWizard(ctx context.Context, rc *config.RemoteConfig) error {
	plan, confirmed, err := wizard.RunForConfig(installCfg.Version, installCfg.ToInstallOptions(), rc)
	if err != nil {
		return fmt.Errorf("install wizard: %w", err)
	}
	if !confirmed {
		ui.Info("Cancelled.")
		return nil
	}
	if err := applyReviewedPlan(ctx, plan); err != nil {
		return err
	}
	if !installCfg.DryRun {
		saveSyncSourceIfRemote(installCfg)
	}
	return nil
}

// ── Source resolution ─────────────────────────────────────────────────────────

type sourceKind int

const (
	sourceNone sourceKind = iota // no args, no sync source → interactive wizard
	sourceSyncSource
	sourceCloud
	sourceFile
	sourcePreset
)

type installSource struct {
	kind       sourceKind
	userSlug   string
	path       string
	syncSource *syncpkg.SyncSource
}

// resolveInstallSource inspects flags and args to determine where to install from.
// Precedence: --from > --user > -p > positional arg > saved sync source > interactive.
func resolveInstallSource(cmd *cobra.Command, args []string) (*installSource, error) {
	if fromFile, _ := cmd.Flags().GetString("from"); fromFile != "" {
		return &installSource{kind: sourceFile, path: fromFile}, nil
	}
	if installCfg.User != "" {
		return &installSource{kind: sourceCloud, userSlug: installCfg.User}, nil
	}
	if installCfg.Preset != "" {
		return &installSource{kind: sourcePreset}, nil
	}

	if len(args) > 0 {
		return resolvePositionalArg(args[0])
	}

	if source, _ := syncpkg.LoadSource(); source != nil {
		return &installSource{kind: sourceSyncSource, syncSource: source}, nil
	}

	return &installSource{kind: sourceNone}, nil
}

// resolvePositionalArg interprets a position argument by pattern:
//  1. file-like (./, /, ../, or ends in .json) → local file
//  2. user/slug format → cloud config
//  3. plain word → preset if matches built-in, else cloud alias
func resolvePositionalArg(arg string) (*installSource, error) {
	if looksLikeFilePath(arg) {
		return &installSource{kind: sourceFile, path: arg}, nil
	}
	if looksLikeUserSlug(arg) {
		return &installSource{kind: sourceCloud, userSlug: arg}, nil
	}
	if _, ok := config.GetPreset(arg); ok {
		installCfg.Preset = arg
		return &installSource{kind: sourcePreset}, nil
	}
	// Fall through: treat as a cloud alias — FetchRemoteConfig's alias
	// resolver will handle it or return a clear error.
	return &installSource{kind: sourceCloud, userSlug: arg}, nil
}

func looksLikeFilePath(s string) bool {
	if strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "/") {
		return true
	}
	return strings.HasSuffix(s, ".json")
}

var slugPartRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func looksLikeUserSlug(s string) bool {
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return false
	}
	return slugPartRe.MatchString(parts[0]) && slugPartRe.MatchString(parts[1])
}

// applyInstallSource loads the chosen source into cfg so installer.Run can use it.
// Not used for sourceSyncSource (that path has its own flow).
func applyInstallSource(src *installSource) error {
	switch src.kind {
	case sourceNone:
		return nil

	case sourceCloud:
		installCfg.User = src.userSlug
		var token string
		if stored, _ := auth.LoadToken(); stored != nil {
			token = stored.Token
		}
		rc, err := config.FetchRemoteConfig(src.userSlug, token)
		if err != nil {
			return fmt.Errorf("fetch remote config: %w", err)
		}
		installCfg.RemoteConfig = rc
		if installCfg.Preset == "" {
			installCfg.Preset = rc.Preset
		}
		return nil

	case sourceFile:
		rc, err := config.LoadRemoteConfigFromFile(src.path)
		if err != nil {
			return fmt.Errorf("load config from file: %w", err)
		}
		installCfg.RemoteConfig = rc
		if installCfg.Preset == "" {
			installCfg.Preset = rc.Preset
		}
		return nil

	case sourcePreset:
		// installCfg.Preset is already set (by flag or resolvePositionalArg).
		if _, ok := config.GetPreset(installCfg.Preset); !ok {
			return fmt.Errorf("unknown preset %q (available: %s)", installCfg.Preset, strings.Join(config.GetPresetNames(), ", "))
		}
		return nil

	case sourceSyncSource:
		// sourceSyncSource is handled by runSyncInstall, not this function.
		return nil
	}
	return nil
}

// ── Sync-source install flow ──────────────────────────────────────────────────

// runSyncInstall is the flow when `openboot install` is called without args
// and a sync source exists. It fetches the remote config, shows a diff, and
// applies only the additions (install is add-only).
func runSyncInstall(ctx context.Context, source *syncpkg.SyncSource, pickRaw string) error { //nolint:gocyclo // orchestrates --pick filter, dry-run, 3-way prompt, and customize TUI for the sync-source path; splitting would scatter the flow
	printSyncSourceHeader(source)

	var token string
	if stored, _ := auth.LoadToken(); stored != nil {
		token = stored.Token
	}
	rc, err := config.FetchRemoteConfig(source.UserSlug, token)
	if err != nil {
		return fmt.Errorf("fetch remote config: %w", err)
	}

	diff, err := syncpkg.ComputeDiff(rc)
	if err != nil {
		return fmt.Errorf("compute diff: %w", err)
	}

	label := sourceLabel(source)
	if label == "" {
		label = sourceLabelForConfig(rc)
	}

	// Only consider "missing" items — install never uninstalls.
	missingCount := diff.TotalMissing() + diff.TotalChanged()
	if missingCount == 0 {
		ui.Success(fmt.Sprintf("Already up to date with %s.", label))
		if !installCfg.DryRun {
			updateSyncedAt(source, "", rc)
		}
		return nil
	}

	if pickRaw != "" {
		picks := ParsePicks(pickRaw)
		additionsRC := remoteConfigFromSyncDiffAdditions(rc, diff)
		_, unknown := ApplyPicks(additionsRC, picks)
		if len(unknown) > 0 {
			return fmt.Errorf("unknown package(s) in --pick (not in diff additions): %s", strings.Join(unknown, ", "))
		}
		diff = filterSyncDiffByPicks(diff, picks)
		missingCount = diff.TotalMissing() + diff.TotalChanged()
		if missingCount == 0 {
			ui.Info("Nothing matched --pick — exiting.")
			return nil
		}
	}

	printInstallDiff(diff)

	if installCfg.DryRun {
		ui.Muted(fmt.Sprintf("Dry run: would apply %d change(s) from %s.", missingCount, label))
		return nil
	}

	if !installCfg.Silent {
		choice, err := ui.SelectOption(
			fmt.Sprintf("Apply %d change(s) from %s?", missingCount, label),
			[]string{customizeChoiceAll, customizeChoiceCustomize, customizeChoiceCancel},
		)
		if err != nil {
			return fmt.Errorf("prompt: %w", err)
		}
		switch choice {
		case customizeChoiceAll:
			// No filtering — the unmodified diff is used below.
		case customizeChoiceCustomize:
			additionsRC := remoteConfigFromSyncDiffAdditions(rc, diff)
			picks, confirmed, err := tui.RunConfigCustomizer(additionsRC)
			if err != nil {
				return fmt.Errorf("customizer: %w", err)
			}
			if !confirmed {
				ui.Info("Cancelled.")
				return nil
			}
			diff = filterSyncDiffByPicks(diff, picks)
			missingCount = diff.TotalMissing() + diff.TotalChanged()
			if missingCount == 0 {
				ui.Info("Nothing selected — exiting.")
				return nil
			}
		case customizeChoiceCancel:
			ui.Info("Cancelled.")
			return nil
		}
	}

	plan := buildInstallPlan(diff, rc)

	// Sync applies linearly on every path: the results belong in the scrollback,
	// not in an alt-screen that discards them when it exits.
	ui.Println()
	result, execErr := syncpkg.ExecuteContext(ctx, plan, false)
	ui.Println()
	if result.Installed > 0 {
		ui.Success(fmt.Sprintf("Installed %d package(s)", result.Installed))
	}
	if result.Updated > 0 {
		ui.Success(fmt.Sprintf("Updated %d setting(s)", result.Updated))
	}
	for _, e := range result.Errors {
		ui.Error(fmt.Sprintf("Failed: %s", e))
	}
	if errors.Is(execErr, context.Canceled) {
		return fmt.Errorf("installation aborted — partially applied changes are logged in ~/.openboot/logs")
	}
	if execErr == nil || result.Installed > 0 || result.Updated > 0 {
		updateSyncedAt(source, "", rc)
	}
	return execErr
}

// printSyncSourceHeader shows the "→ Syncing with X (last synced Y)" line at
// the top of a sync-source install. Warns in yellow if > 90 days stale.
func printSyncSourceHeader(source *syncpkg.SyncSource) {
	label := sourceLabel(source)
	ui.Println()
	if source.SyncedAt.IsZero() {
		ui.Info(fmt.Sprintf("→ Syncing with %s", label))
	} else {
		d := time.Since(source.SyncedAt)
		rel := relativeTime(d)
		if d > 90*24*time.Hour {
			ui.Warn(fmt.Sprintf("→ Syncing with %s  last synced %s", label, rel))
		} else {
			ui.Info(fmt.Sprintf("→ Syncing with %s (last synced %s)", label, rel))
		}
	}
	ui.Println()
}

// applyPickFlagToRemoteConfig filters rc to the packages named in pickRaw.
// Empty pickRaw is a no-op. Unknown names return an error listing them.
func applyPickFlagToRemoteConfig(rc *config.RemoteConfig, pickRaw string) (*config.RemoteConfig, error) {
	if pickRaw == "" {
		return rc, nil
	}
	picks := ParsePicks(pickRaw)
	filtered, unknown := ApplyPicks(rc, picks)
	if len(unknown) > 0 {
		return nil, fmt.Errorf("unknown package(s) in --pick: %s. Run with --dry-run to see available names", strings.Join(unknown, ", "))
	}
	return filtered, nil
}

const (
	customizeChoiceAll       = "Install all"
	customizeChoiceCustomize = "Customize (pick packages)"
	customizeChoiceCancel    = "Cancel"
)

// remoteConfigFromSyncDiffAdditions returns a copy of rc trimmed to only the
// items present in the diff's "missing" sets — i.e. what would be newly added
// by this sync. Used to scope the customize TUI to the diff, not the whole
// subscribed config.
func remoteConfigFromSyncDiffAdditions(rc *config.RemoteConfig, diff *syncpkg.SyncDiff) *config.RemoteConfig {
	pickSet := map[string]bool{}
	for _, n := range diff.MissingFormulae {
		pickSet[n] = true
	}
	for _, n := range diff.MissingCasks {
		pickSet[n] = true
	}
	for _, n := range diff.MissingNpm {
		pickSet[n] = true
	}
	for _, n := range diff.MissingBun {
		pickSet[n] = true
	}
	for _, n := range diff.MissingUv {
		pickSet[n] = true
	}
	for _, n := range diff.MissingCargo {
		pickSet[n] = true
	}
	for _, n := range diff.MissingGo {
		pickSet[n] = true
	}
	filtered, _ := ApplyPicks(rc, pickSet)
	return filtered
}

// filterSyncDiffByPicks returns a SyncDiff whose Missing* lists are restricted
// to entries whose name is in picks. Non-package "Changed" categories (theme,
// dotfiles, macOS prefs, shell) are preserved unchanged — picks are
// package-only per the spec. MissingTaps is also preserved unchanged: taps
// are dependencies of casks, not user-selectable items, so they ride along
// with whatever picks the user makes. This means the post-filter
// TotalMissing() count includes taps even when no picked package depends
// on them — acceptable because Homebrew skips already-tapped repos quickly.
func filterSyncDiffByPicks(diff *syncpkg.SyncDiff, picks map[string]bool) *syncpkg.SyncDiff {
	out := *diff
	out.MissingFormulae = filterStrings(diff.MissingFormulae, picks)
	out.MissingCasks = filterStrings(diff.MissingCasks, picks)
	out.MissingNpm = filterStrings(diff.MissingNpm, picks)
	out.MissingBun = filterStrings(diff.MissingBun, picks)
	out.MissingUv = filterStrings(diff.MissingUv, picks)
	out.MissingCargo = filterStrings(diff.MissingCargo, picks)
	out.MissingGo = filterStrings(diff.MissingGo, picks)
	return &out
}

func filterStrings(in []string, keep map[string]bool) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if keep[s] {
			out = append(out, s)
		}
	}
	return out
}

// promptCustomizeAndApply shows a 3-way prompt before installing from a remote
// config. Returns the rc to install (possibly filtered by user's picks) and
// whether the user wants to continue. When cancelled, returns (nil, false, nil).
func promptCustomizeAndApply(rc *config.RemoteConfig) (*config.RemoteConfig, bool, error) {
	ui.Println()
	ui.Info(fmt.Sprintf("→ %s/%s", rc.Username, rc.Slug))
	ui.Muted(fmt.Sprintf("  CLI tools: %d", len(rc.Packages)))
	ui.Muted(fmt.Sprintf("  Apps: %d", len(rc.Casks)))
	if len(rc.Npm) > 0 {
		ui.Muted(fmt.Sprintf("  npm: %d", len(rc.Npm)))
	}
	ui.Println()

	choice, err := ui.SelectOption(
		fmt.Sprintf("Install %d packages?", len(rc.Packages)+len(rc.Casks)+len(rc.Npm)),
		[]string{customizeChoiceAll, customizeChoiceCustomize, customizeChoiceCancel},
	)
	if err != nil {
		return nil, false, fmt.Errorf("prompt: %w", err)
	}

	switch choice {
	case customizeChoiceAll:
		return rc, true, nil
	case customizeChoiceCustomize:
		picks, confirmed, err := tui.RunConfigCustomizer(rc)
		if err != nil {
			return nil, false, fmt.Errorf("customizer: %w", err)
		}
		if !confirmed {
			return nil, false, nil
		}
		// Picks come from rc itself, so ApplyPicks's unknown list is always empty.
		filtered, _ := ApplyPicks(rc, picks)
		return filtered, true, nil
	default: // Cancel
		return nil, false, nil
	}
}
