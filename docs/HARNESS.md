# Harness engineering for openboot

This document describes the **harness** around the openboot codebase: the
set of controls that catch drift and steer both human and AI contributors
toward correct outputs. It is based on Martin Fowler's
[Harness Engineering for Coding Agents](https://martinfowler.com/articles/harness-engineering.html).

If you're trying to add a new control or reason about why an existing one
exists, this is the right place to start.

## Mental model

> Agent = Model + Harness. The harness is everything you can change.

We can't change the underlying LLM. We can change what guidance it gets
*before* writing code (**feedforward**) and what feedback it gets *after*
(**feedback**). When an issue recurs, the right reaction is not "tell the
agent again" — it's to **encode the rule into the harness** so the next
agent (or the next refactor by a human) cannot drift the same way.

Two execution flavors:

- **Computational** — deterministic, fast, free: `go vet`, `golangci-lint`,
  `make test-unit`, `internal/archtest/*`. Run on every change.
- **Inferential** — non-deterministic, slower, paid: AI code review
  and security review. Run on integration boundaries.

Three regulation categories:

1. **Maintainability** — code style, complexity, dead code.
2. **Architecture fitness** — project-specific invariants (the "do X, not Y"
   rules in AGENTS.md).
3. **Behaviour** — does it actually do the right thing.

## Where each control lives

| Category | Control | Trigger | File |
|---|---|---|---|
| Maint. | `gofmt` / `goimports` | save / lint | `.golangci.yml` formatters |
| Maint. | `errcheck`, `staticcheck`, `gosec`, `gocyclo`, `unused`, `ineffassign`, `misspell`, `unconvert`, `exhaustive`, `govet` | `make lint` / CI `lint` job | `.golangci.yml` |
| Maint. | `govulncheck` (drift) | informational CI | `.github/workflows/harness.yml` |
| Maint. | `deadcode` (drift) | informational CI | `.github/workflows/harness.yml` |
| Maint. | `go mod tidy -diff` | informational CI | `.github/workflows/harness.yml` |
| Maint. | `required-checks alignment (drift)` — `.github/required-checks.txt` ↔ workflow job names | informational CI | `.github/workflows/harness.yml` |
| Arch. | `no-direct-exec` | L1 (`make test-unit`) | `internal/archtest/exec_test.go` |
| Arch. | `no-raw-http` | L1 | `internal/archtest/http_test.go` |
| Arch. | `no-os-getenv-home` | L1 | `internal/archtest/envhome_test.go` |
| Arch. | `dryrun` — destructive ops must check `DryRun` | L1 | `internal/archtest/dryrun_test.go` |
| Arch. | `fmtprint` — UI output via `ui.*` helpers, not raw `fmt.Print*` | L1 | `internal/archtest/fmtprint_test.go` |
| Arch. | `install.sh` must not prompt on stdin — under `curl \| bash` stdin is the script | L1 | `internal/archtest/installsh_test.go` |
| Behav. | L1 unit + integration + contract (faked runners *and* real brew/git/npm in temp dirs; the real-`brew` files carry the `homebrew` build tag) | pre-push, CI | `make test-unit` (includes `-tags=homebrew`); CI runs it on Linux without the tag and in the macOS job with it |
| Behav. | L2 contract schema (against openboot-contract repo) | every PR | `.github/workflows/test.yml` `contract` job |
| Behav. | L3 e2e binary | release | `make test-e2e` |
| Behav. | L4 VM e2e (`vm`) — required full destructive suite on a clean macOS host | PRs that can affect it, and every push to `main` | `.github/workflows/test.yml` `macOS (Homebrew + L4)` job runs `.github/actions/vm-e2e` last on macos-15 |
| Behav. | PR change classifier — skips the macOS job for docs, agent files, other workflows, repo metadata and `internal/**/*_test.go` changes; pushes to `main` and manual runs always need it | every PR | `.github/workflows/test.yml` `changes` job |
| Behav. | `install.sh` upgrade over an existing install — tap refresh, upgrade, reinstall fallback, and resolved-version reporting with fake Homebrew/OpenBoot commands | L1 | `test/integration/install_script_test.go` |
| Behav. | Install-wizard TUI on a real pty — L3: launch/quit smoke + full keyboard choreography (stops before confirm, installs nothing); L4: same key sequence through a real install via `expect(1)`, asserting brew/git system state | L3 at release; L4 in the macOS job for PRs that can affect it and every push to `main` | `test/e2e/install_wizard_e2e_test.go`, `test/e2e/install_wizard_vm_test.go` |
| Behav. | curl\|bash smoke — mock-served install script piped into `bash`, driving the built binary through a config install (**not** `scripts/install.sh`; that's the L1 row above) | every PR | `.github/workflows/test.yml` `curl-bash-smoke` job |
| Behav. | Auto-release sensor — patch fast lane (`fix:`-only) auto-tags + dispatches `release.yml`; feat threshold opens a `release-ready` issue (check L4 CI green, then tag manually) | push to `main` | `.github/workflows/auto-release.yml` |
| Behav. | Release notes — Conventional Commits since previous tag, grouped by type (Features / Bug Fixes / etc) + Full Changelog link, appended to the install-instructions template | tag push or `workflow_dispatch` | `.github/workflows/release.yml` (`Write release notes` step) |
| Behav. | Old-CLI compat (previous release × current mock server) | every PR | `.github/workflows/test.yml` `cli-compat` job |
| Feedfwd. | Shared agent conventions | every AI turn | `AGENTS.md` (canonical) |
| Feedfwd. | Shared skills | model-loaded | `.agents/skills/*` (canonical) |
| Maint. | `golangci-lint` on the staged diff | local git pre-commit | `scripts/hooks/pre-commit` |
| Drift loop | Failed harness sensor → open/update GitHub issue | on main / nightly | `.github/workflows/drift-to-issue.yml` |

Everything that can run on Linux does: `lint`, `unit (L1)`,
`curl|bash smoke`, `old-cli compat` and `contract schema (L2)` are separate
`ubuntu-latest` jobs, so a macOS runner that never gets allocated cannot turn
them red. One `macOS (Homebrew + L4)` job runs darwin `go vet`, the
`homebrew`-tagged integration tests and L4 in order, and the `changes` job
decides whether a PR needs it. The `vm-e2e` gate passes only when the macOS
job succeeded or was legitimately skipped; a cancelled or unallocated Mac
still fails it. Pushes to `main` always run the macOS job, as the backstop
for anything a PR skipped. Test and Harness cancel superseded PR runs. See
the [merge policy](MERGE_POLICY.md) for failure handling.

## The steering loop

When you observe a recurring issue, decide where to encode the fix:

| Observation | Encode it as |
|---|---|
| "Agent keeps calling `exec.Command` from a feature package." | New entry in `execAllowedPaths` *or* refactor + update baseline. The rule itself is already in `internal/archtest`. |
| "Agent doesn't know about preset X." | Update `internal/config/data/presets.yaml`. Source of truth, not docs. |
| "Agent introduced a new lint failure that golangci-lint should have caught." | Enable the relevant linter in `.golangci.yml`. |
| "Agent broke a behaviour that has no test." | Write the test at the right tier — L1 covers both faked-runner units in `internal/<pkg>/` and real-subprocess integration in `test/integration/`. |
| "A shipped release reached nobody: `install.sh`'s already-installed branch prompted on stdin, which under `curl \| bash` is the script itself, so it always took the don't-upgrade default." | The `installsh` archtest blocks stdin prompts, and `TestIntegration_InstallScript_ExistingInstallUpgrade` drives the real script through piped stdin with fake commands to pin tap refresh, upgrade, reinstall fallback, and version reporting. |
| "Agent missed an AGENTS.md rule we keep restating." | Make it a hard or soft archtest rule (a docs rule that doesn't fail is a docs rule that drifts). |
| "Agent did something safe but suboptimal." | Add to AGENTS.md "Project-specific conventions" and consider whether it's encodable. |
| "Agent guessed at an API contract." | Update `openboot-contract` repo + fixtures; CI already runs schema validation. |
| "Agent's PR description was off." | Tighten `pull_request_template.md`. |
| "Fixes and features piled up on `main` because nobody told an agent to cut a release." | Already handled: `.github/workflows/auto-release.yml` auto-tags patches and opens a `release-ready` issue for feats. Tune thresholds there. |
| "PR silently blocked because branch protection required a check the workflow no longer produces (rename / removal)." | Update `.github/required-checks.txt` in the same PR — the `required-checks alignment (drift)` sensor compares it against workflow job names. Then mirror the change to live protection via `gh api -X PUT .../protection` per `docs/MERGE_POLICY.md`. |

Rule of thumb: **if you reach for a doc edit, ask first whether a test or
analyzer would catch the same drift mechanically**. Mechanical wins because
it survives doc rot.

## What's intentionally NOT in the harness

- **No coverage gate that fails PRs.** Coverage is informational
  (`codecov.yml` `informational: true`). Hard coverage gates push toward
  test-shaped code without raising actual quality.
- **No agent-driven changes to `main` without human review.** All AI
  changes go through PR review and the existing CI matrix.
- **No retroactive refactors triggered by new archtest rules.** New rules
  baseline existing code so green builds stay green. Cleanup is a separate
  decision from rule introduction.
- **No session-start stale-branch sensor.** A previous iteration of the
  `ship-pr` skill used `gh pr merge --auto`, so the merge could happen
  asynchronously after the agent session ended — leaving a feature
  branch checked out next time. The sensor existed to nag the user to
  clean it up. Once the skill dropped `--auto` and made cleanup part of
  the in-session loop (Step 8), the sensor became dead code and was
  removed. If `--auto` ever comes back, the sensor needs to come back
  with it.
- **No terminal scroll-region rendering.** StickyProgress once reserved the
  bottom rows via a DECSTBM scroll region (`internal/ui/scrollregion.go`,
  since removed) to keep a "sticky" status bar frozen while the log scrolled.
  It rendered correctly only on terminals that fully honour scroll regions;
  on ones that report a normal `TERM` but don't (e.g. some GPU/block
  terminals), the reserved bar was dragged into the log and reprinted on
  every tick, so the install read as garbage. Runtime detection couldn't tell
  the two apart from `TERM`/TTY/height alone. It now draws a plain in-place
  `\r\033[K` status line that trails top-to-bottom output on every terminal.
  Don't reintroduce the scroll region.
- **L4 runs on GitHub Actions, not a self-hosted runner.** `macos-15`
  runners are Apple Silicon VMs — each job gets a fresh clean macOS
  environment, which is exactly what L4 needs. Tart is no longer required.
  Test runs L4 last in the `macOS (Homebrew + L4)` job — on PRs that can
  affect it and on every push to `main` — and reports the required `vm-e2e`
  check. The standalone workflow uses the same composite action for manual
  runs.

## How agents should think about this file

If you are reading this as an AI agent: this file is your guide to *where
to add a control*, not a checklist to run. The actual checks fire from
test commands and CI jobs. The most useful thing you can do is, when a
review reveals a recurring issue, propose where in this table to add a
new row — that's how the harness improves over time.
