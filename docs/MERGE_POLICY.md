# Merge policy

This document codifies which CI checks must be green before a PR can be
merged into `main`. It is the human-readable counterpart to the GitHub
branch protection rules configured at:

> Settings → Branches → Branch protection rules → `main`

If the two ever drift, **GitHub is authoritative** — file a PR against
this doc to bring it back in sync.

## Required checks (block merge)

Everything that can run on Linux does. `lint`, `unit (L1)`,
`curl|bash smoke`, `old-cli compat` and `contract schema (L2)` are separate
`ubuntu-latest` jobs in `test.yml`, so a scarce macOS runner can no longer
turn them red.

One `macOS (Homebrew + L4)` job on a fresh Apple Silicon Mac runs `go vet`
for the darwin-only files, the real-Homebrew integration tests
(`-tags=homebrew`) and finally the destructive L4 suite. The required
`vm-e2e` gate reports its result. A `changes` job decides whether a PR needs
it: PRs that only touch Markdown, `docs/`, `.agents/`, workflows other than
`test.yml`, repository metadata or `internal/**/*_test.go` skip it, and
`vm-e2e` passes on the skip. `contract-updated` dispatches skip it too.
Pushes to `main` and manual runs always run it, L4 included, as the
backstop for anything a PR run skipped. A cancelled or unallocated macOS
job never satisfies `vm-e2e`; if GitHub fails to allocate the Mac, rerun
the failed jobs in Test.

`unit (L1)` saves the Go build and test cache for each commit and restores
the closest one, so packages whose inputs did not change report `(cached)`
instead of rerunning.

Test and Harness cancel superseded runs of the same PR. Push, dispatch
and scheduled runs remain independent. The standalone
`vm-e2e-spike.yml` workflow remains available for manual runs and pushes
to `test/vm-e2e-speed`.

| Check | Workflow | Why required |
|---|---|---|
| `lint` | Test | Catches gofmt / gosec / staticcheck issues that block release builds. |
| `unit (L1)` | Test | Unit + integration + contract on Linux: faked-runner Go tests *and* real `git` / `npm` against temp dirs. Includes `internal/archtest` fitness rules. The real-`brew` integration tests run in the macOS job (see `vm-e2e`). |
| `contract schema (L2)` | Test | Validates remote-config / snapshot JSON against the `openboot-contract` schemas, and asserts the CLI decoders consume the canonical fixtures losslessly. |
| `curl\|bash smoke` | Test | Builds the binary, starts `scripts/mock-server.py`, and pipes a served install script into `bash`, driving `openboot install -s -u <slug> --dry-run` end to end against a mock API on Linux. Despite the name it does **not** exercise `scripts/install.sh` — that is covered in L1 by `test/integration/install_script_test.go`. |
| `old-cli compat` | Test | Builds the previous stable release from source on Linux and runs it in dry-run mode against the current mock server. Catches server-side changes that would break already-shipped CLIs. |
| `vm-e2e` | Test | Gate for the `macOS (Homebrew + L4)` job: real-Homebrew integration tests, then the destructive install paths and TUI choreography on a fresh Apple Silicon macOS VM. Passes on a skip only when `changes` decided the PR cannot affect them. |

### Not required (and why)

| Check | Status | Reason |
|---|---|---|
| Harness drift sensors (`govulncheck`, `deadcode`, `mod-tidy diff`, `archtest stale baseline`) | `continue-on-error: true` | Informational by design. Failures surface as annotations and, on `main`, open tracking issues via `drift-to-issue.yml`. |
| `codecov/patch` | informational | Coverage threshold is a guideline, not a gate. Hard coverage gates push toward test-shaped code without raising actual quality. |

## Operating principles

- **Floor, not ceiling.** Branch protection enforces the floor every PR
  must clear. Human review still raises the ceiling — *form*-level checks
  cannot replace a reviewer reading the diff for behaviour or design.
- **No admin bypass for routine work.** Admins can override in genuine
  emergencies but should not make a habit of it. Bypass usage is visible
  in the GitHub audit log.
- **Required ≠ blocking forever.** If a check is broken upstream (e.g.
  GitHub Actions outage), document the bypass in the merge PR description.
- **New checks are NOT auto-required.** Adding a workflow job does not
  add it to this list. Promote a check to required by editing this doc
  and updating branch protection in the same PR.

## Why these six

Each required check covers a class of regression that has shipped to
users in past commits:

- `lint` blocks PRs that fail `golangci-lint` (would block release build).
- `unit (L1)` is the broadest behaviour check — covers faked-runner
  unit logic and real-subprocess integration drift (`git` / `npm`
  behaviour changes).
- `contract schema (L2)` catches CLI ↔ server wire drift. Tolerant
  decoders like `UnmarshalRemoteConfigFlexible` will silently repair,
  move, or drop fields; only a canonical-fixture comparison notices.
- `curl|bash smoke` is the only check that drives a real built binary
  through a config install against a live HTTP API, catching wiring
  breakage that faked-runner tests structurally cannot reach.
- `old-cli compat` catches server-side changes that break CLIs already
  on users' machines — the one regression class the current binary's
  own tests structurally cannot see.
- `vm-e2e` gates the macOS job: real-Homebrew integration drift (brew
  flag and output-format changes) plus L4, the destructive and
  terminal-dependent paths that cannot safely run inside L1, including
  real Homebrew installs and the install-wizard choreography on a fresh
  macOS VM.

### The two network-dependent checks

Both checks depend on resources outside the repository. A missing contract
checkout or invalid fixture fails L2. The compatibility job retries the
release lookup, fails if it cannot find a stable release, and builds that
tag from source. Inspect the release lookup, build and mock server steps
before attributing a failure to a CLI regression.

## How to change this policy

The required-checks list has an in-repo source of truth:
[`.github/required-checks.txt`](../.github/required-checks.txt). The
`required-checks alignment (drift)` sensor in
[`.github/workflows/harness.yml`](../.github/workflows/harness.yml)
flags PRs that desync it from the workflow `name:` values. It is
`continue-on-error: true`, so it annotates rather than blocks.

It also has two blind spots. It never reads live branch protection, so a
context added or removed in the GitHub UI alone drifts silently; and it
only checks one direction — every line in the file must map to a job,
but a required context missing from the file is not flagged. Step 3
below is the only thing that catches either.

1. Open a PR that edits this file **and** `.github/required-checks.txt`
   with the proposed change.
2. In the same PR, update live branch protection via the GitHub UI **or**
   include the `gh api` command in the PR description so the reviewer can
   reproduce it. Example:

   ```bash
   gh api -X PUT repos/openbootdotdev/openboot/branches/main/protection \
     --input docs/_protection.json
   ```

3. After merge, verify with `gh api repos/openbootdotdev/openboot/branches/main/protection`.
