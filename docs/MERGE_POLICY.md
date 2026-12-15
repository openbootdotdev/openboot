# Merge policy

This document codifies which CI checks must be green before a PR can be
merged into `main`. It is the human-readable counterpart to the GitHub
branch protection rules configured at:

> Settings → Branches → Branch protection rules → `main`

If the two ever drift, **GitHub is authoritative** — file a PR against
this doc to bring it back in sync.

## Required checks (block merge)

Every PR requests one fresh Apple Silicon Mac. The `unit (L1)` job in
`test.yml` runs lint, vet, L1, the install smoke test, previous CLI
compatibility and finally the destructive L4 suite. The two mock installs
use separate temporary home directories to keep their state out of L4.
The contract check runs independently on Linux.

Four Linux jobs preserve the protected names `lint`, `curl|bash smoke`,
`old-cli compat` and `vm-e2e`. Each requires both a successful macOS job
and a successful outcome for its own step. A failure in any stage can
therefore turn several checks red. Start diagnosis with the first failing
step in `unit (L1)`. If GitHub fails to allocate the Mac, rerun the failed
jobs in Test.

Test and Harness cancel superseded runs of the same PR. Push, dispatch
and scheduled runs remain independent. Only PRs run L4 in Test. The
standalone `vm-e2e-spike.yml` workflow remains available for manual runs
and pushes to `test/vm-e2e-speed`.

| Check | Workflow | Why required |
|---|---|---|
| `lint` | Test | Catches gofmt / gosec / staticcheck issues that block release builds. |
| `unit (L1)` | Test | Unit + integration + contract: faked-runner Go tests *and* real `brew` / `git` / `npm` against temp dirs. Includes `internal/archtest` fitness rules. |
| `contract schema (L2)` | Test | Validates remote-config / snapshot JSON against the `openboot-contract` schemas, and asserts the CLI decoders consume the canonical fixtures losslessly. |
| `curl\|bash smoke` | Test | Builds the binary, starts `scripts/mock-server.py`, and pipes a served install script into `bash`, driving `openboot install -s -u <slug>` end to end against a mock API. Despite the name it does **not** exercise `scripts/install.sh` — that is covered in L1 by `test/integration/install_script_test.go`. |
| `old-cli compat` | Test | Runs the previous release binary against the current mock server. Catches server-side changes that would break already-shipped CLIs. |
| `vm-e2e` | Test | Exercises the destructive install paths and TUI choreography on a fresh Apple Silicon macOS VM. |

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
- `unit (L1)` is the broadest behaviour check — covers both faked-runner
  unit logic and real-subprocess integration drift (brew flag changes,
  `git` exit-code shifts between macOS versions).
- `contract schema (L2)` catches CLI ↔ server wire drift. Tolerant
  decoders like `UnmarshalRemoteConfigFlexible` will silently repair,
  move, or drop fields; only a canonical-fixture comparison notices.
- `curl|bash smoke` is the only check that drives a real built binary
  through a config install against a live HTTP API, catching wiring
  breakage that faked-runner tests structurally cannot reach.
- `old-cli compat` catches server-side changes that break CLIs already
  on users' machines — the one regression class the current binary's
  own tests structurally cannot see.
- `vm-e2e` (L4) covers the destructive and terminal-dependent paths that
  cannot safely run inside L1, including real Homebrew installs and the
  install-wizard choreography on a fresh macOS VM.

### The two network-dependent checks

Both checks depend on resources outside the repository. A missing contract
checkout or invalid fixture fails L2. The compatibility step retries the
release lookup and fails if it cannot find a stable macOS binary for the
runner architecture. Inspect the release lookup, download and mock server
steps before attributing a failure to a CLI regression.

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
