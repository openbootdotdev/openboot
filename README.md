<h1 align="center">OpenBoot</h1>

<p align="center">
  <strong>Take your dev setup to your next Mac.</strong><br>
  Snapshot your tools, restore what you need and share your setup from the terminal.
</p>

<p align="center">
  <a href="https://github.com/openbootdotdev/openboot"><img src="https://img.shields.io/github/stars/openbootdotdev/openboot?style=social" alt="GitHub stars"></a>
  <a href="https://github.com/openbootdotdev/openboot/releases"><img src="https://img.shields.io/github/v/release/openbootdotdev/openboot" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/-macOS-555" alt="macOS">
</p>

<p align="center">
  <a href="https://openboot.dev">Website</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#snapshot-and-restore">Restore</a> ·
  <a href="https://openboot.dev/explore">Explore</a> ·
  <a href="https://openboot.dev/docs">Docs</a>
</p>

<p align="center">
  <img src="demo.gif" width="800" alt="OpenBoot previews the 8 essentials in a 36-tool setup, skips 3 already installed and shows the 5 remaining installs."><br>
  <em>8 essentials, 3 installed, 5 to go.</em> &nbsp; <a href="#quick-setup">Try it</a>
</p>

## Quick start

**On a fresh Mac**, run the [installer](scripts/install.sh) in Terminal. It sets up Xcode Command Line Tools and Homebrew if needed, installs OpenBoot and opens the wizard.

```bash
curl -fsSL https://openboot.dev/install.sh | bash
```

**Already have Homebrew?** Install the CLI and preview a developer setup.

```bash
brew install openbootdotdev/tap/openboot
openboot install -p developer --dry-run
```

Press **Space** to toggle a package and **Enter** to review your plan. Run again without `--dry-run` to make your selections and install.

## Why OpenBoot?

| What you want to do | Where to start |
| --- | --- |
| Add AI tools to your current Mac | [Build an AI coding setup](https://openboot.dev/ai-coding-setup) with Claude Code, Codex CLI or OpenCode. Preview a packages-only install that keeps your shell and macOS settings. |
| Move to a new Mac | [Capture a snapshot](#snapshot-and-restore) of your packages, Git identity, shell and supported macOS preferences. |
| Start coding before you install every app | [Mark the essentials](#quick-setup) and install the rest later. |
| Set up your first Mac | [Pick a preset](#presets), search the catalog and adjust the selection in your terminal. |
| Onboard a teammate | [Share one config](#share-a-setup) with your tools, a dotfiles repository and shell settings. |

**Planning a Mac upgrade?** Star this repo so you can find it on setup day.

## Snapshot and restore

On your **old Mac**, save a snapshot to a file.

```bash
openboot snapshot --json > snapshot.json
```

Copy `snapshot.json` privately to your **new Mac**. With OpenBoot installed, run this in the folder containing the file.

```bash
openboot snapshot --import snapshot.json --dry-run
```

Switch tabs with **Tab**, deselect items with **Space** and press **Enter** to preview the restore. When you're ready, run `openboot snapshot --import snapshot.json` and review your choices again. The preview leaves the file unchanged.

<p align="center">
  <img src="demo.snapshot.gif" width="800" alt="Saving a snapshot, copying it between two example home directories and reviewing command-line tools and apps on the new Mac.">
</p>

A snapshot records how to set up your tools. Keep a separate backup of your documents, app data and secrets. Package versions can change between capture and restore. [What a snapshot includes](https://openboot.dev/docs/snapshot)

## Quick Setup

[Open the demo config](examples/setup.json) and save it as `setup.json`, then run this in a terminal from the same directory.

```bash
openboot install --from setup.json --dry-run
```

The sample marks 8 of 36 tools as essential. **Quick Setup** selects those 8, **Full Setup** selects all 36, and **Custom Setup** opens the package picker. OpenBoot skips tools it finds installed on your Mac.

Press **Space** on the review screen to skip Oh My Zsh, as shown in the demo. Quick Setup includes environment settings by default. To install only the tools, remove `--dry-run` and add `--packages-only`.

<details>
<summary>Mark essentials in your own config</summary>

Mix entries with `"essential": true` and plain package names. Here Quick Setup selects Git and VS Code. Full Setup adds FFmpeg and Figma.

```json
{
  "packages": [{ "name": "git", "essential": true }, "ffmpeg"],
  "casks": [{ "name": "visual-studio-code", "essential": true }, "figma"]
}
```

The wizard offers Quick Setup when a local or cloud config mixes essential and optional tools. With no essentials you go straight to the picker. If every package is essential, choose Full or Custom. Silent installs, non-interactive runs, `--pick` and saved sync sources skip this menu.

To finish a partial setup, run the same config again and select Full Setup. Use the explicit file path or cloud config name to reopen the wizard.

</details>

## Share a setup

Create a config in the [dashboard](https://openboot.dev/dashboard) or run `openboot snapshot` to review and publish a snapshot. Share the config link with your team. For example, teammates can preview a config at `openboot.dev/alice/frontend` with this command.

```bash
openboot install alice/frontend --dry-run
```

Update the config as your tools change. The command in your onboarding guide stays the same. [Team guide](https://openboot.dev/docs/teams) · [Browse community configs](https://openboot.dev/explore)

## Presets

Start with `openboot install -p developer` or choose another [preset](https://openboot.dev/docs/presets). You can adjust the selection before installing.

| Preset | Examples |
| --- | --- |
| `minimal` | ripgrep, fd, fzf, lazygit, Raycast, Rectangle |
| `developer` | Node.js, Go, Docker CLI, VS Code, OrbStack, TablePlus |
| `full` | Python, Rust, kubectl, Terraform, Ollama, Cursor, Figma |

## Already using a Brewfile?

Keep it. [Homebrew Bundle](https://docs.brew.sh/Brew-Bundle-and-Brewfile) can save your packages with `brew bundle dump` and reinstall them with `brew bundle`.

If you also want to choose tools interactively, link dotfiles with GNU Stow or configure your shell and macOS preferences, use **Import Brewfile** in the [dashboard](https://openboot.dev/dashboard). Review the imported packages and add the settings you want to share.

## Privacy and safety

- Local setups and snapshots work without an account. The CLI has no usage telemetry. Installation can check for OpenBoot updates and refresh the package catalog, even during a preview.
- Review snapshots before sharing. They can include your Git name, email, hostname and installed apps.
- Inspect unfamiliar configs and dotfiles repositories before applying them. Post-install scripts require explicit approval. [Read the threat model](THREAT_MODEL.md)

<details>
<summary>Inspect the installer before running it</summary>

```bash
curl -fsSL https://openboot.dev/install.sh -o install.sh
less install.sh
```

After reviewing the script, run `bash install.sh` to start setup.

</details>

## FAQ

**Which Macs can run OpenBoot?**

The [release downloads](https://github.com/openbootdotdev/openboot/releases) include binaries for Apple Silicon and Intel. Check the [Homebrew requirements](https://docs.brew.sh/Installation) for your version of macOS.

**Do I need to set up a new Mac to try it?**

No. With the CLI installed, run `openboot install -p minimal --dry-run` in a terminal to explore the wizard on your current Mac.

**Where does OpenBoot save local snapshots?**

`openboot snapshot --local` writes to `~/.openboot/snapshot.json`. Use `--json` with shell redirection to choose a different filename.

**What happens if I run OpenBoot again?**

`openboot install` resumes a saved sync source if you have one. Otherwise it opens the wizard. Pass a preset, file or cloud config explicitly to start from that source.

## Advanced usage

<details>
<summary>CI and automation</summary>

With OpenBoot installed, use `--silent` to run without prompts. Preview first and remove `--dry-run` to apply.

```bash
OPENBOOT_GIT_NAME="Your Name" \
OPENBOOT_GIT_EMAIL="you@example.com" \
openboot install --preset developer --silent --dry-run
```

</details>

<details>
<summary><strong>Commands</strong></summary>

```bash
openboot --help                     # Browse commands
openboot install                    # Resume the last sync or open the wizard
openboot install alice/dev-setup    # Install from a cloud config
openboot install ./backup.json      # Install from a local file
openboot install -p developer       # Install a built-in preset
openboot install --dry-run          # Preview without installing

openboot snapshot                   # Capture (interactive menu in terminal)
openboot snapshot --local           # Save to ~/.openboot/snapshot.json
openboot snapshot --publish         # Upload to openboot.dev
openboot snapshot --import FILE     # Restore from a snapshot file

openboot login                      # Sign in to openboot.dev
openboot logout                     # Sign out
openboot doctor                     # Check system health and diagnose issues
openboot update                     # Update, pin, or roll back OpenBoot
openboot version                    # Print version
```

OpenBoot v1.0 removed `pull`, `push`, `diff`, `clean`, `log`, `restore`, `init`, `setup-agent`. See [CHANGELOG.md](CHANGELOG.md) for migration.

</details>

<details>
<summary><strong>Install options</strong></summary>

```
-p, --preset NAME      Set preset (minimal, developer, full)
-u, --user NAME        Use alias or openboot.dev username/slug config
    --from FILE        Install from a local config or snapshot JSON file
-s, --silent           Non-interactive mode
    --dry-run          Preview what would be installed
    --pick NAMES       Comma-separated packages to install from a remote config
    --packages-only    Install packages only, skip system config
    --update           Update Homebrew and exit
    --shell MODE       Shell setup: install, skip
    --macos MODE       macOS prefs: configure, skip
    --dotfiles MODE    Dotfiles: clone, link, skip
    --post-install MODE  Post-install script: skip
    --allow-post-install Allow post-install scripts in silent mode
```

</details>

<details>
<summary><strong>Environment variables</strong></summary>

| Variable | Description |
|----------|-------------|
| `OPENBOOT_GIT_NAME` | Git user name for silent mode |
| `OPENBOOT_GIT_EMAIL` | Git user email for silent mode |
| `OPENBOOT_PRESET` | Default preset |
| `OPENBOOT_USER` | Config alias or username/slug |
| `OPENBOOT_DISABLE_AUTOUPDATE` | Set to `1` to skip the CLI update check |

</details>

## Documentation and contributing

[Quick start](https://openboot.dev/docs/quick-start) · [Custom configs](https://openboot.dev/docs/custom-configs) · [CLI reference](https://openboot.dev/docs/cli-reference) · [Dotfiles template](https://github.com/openbootdotdev/dotfiles)

[Report a bug](https://github.com/openbootdotdev/openboot/issues/new?template=bug_report.yml), [find a starter issue](https://github.com/openbootdotdev/openboot/issues?q=is%3Aopen+label%3A%22good+first+issue%22) or read the [contributing guide](CONTRIBUTING.md).

<details>
<summary>Build locally and record the demos</summary>

```bash
git clone https://github.com/openbootdotdev/openboot.git
cd openboot
make build
./openboot install --dry-run
```

To regenerate both GIF and WebM pairs, install VHS 2, FFmpeg and jq. Run `make build VERSION=1.2.0` from the corresponding source revision, then `bash scripts/demo-wrapper.sh`. The recordings use simulated Homebrew inventories, separate temporary homes and the real CLI in preview mode for both installs.

</details>

[MIT license](LICENSE)
