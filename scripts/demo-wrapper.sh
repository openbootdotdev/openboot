#!/bin/bash
# From the repository root: make build VERSION=1.2.0 && bash scripts/demo-wrapper.sh
# Requires VHS 2, FFmpeg and jq. Only the CLI's own output appears in the demos.
set -euo pipefail

root=$PWD
command -v jq >/dev/null || { echo "Install jq to sanitize the demo snapshot" >&2; exit 1; }
if [[ ! -x "$root/openboot" ]]; then
  echo "Build OpenBoot first with make build VERSION=1.2.0" >&2
  exit 1
fi
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
mkdir "$work/bin" "$work/old-mac" "$work/new-mac"
ln -s "$root/openboot" "$work/bin/openboot"
ln -s "$(command -v jq)" "$work/bin/jq"
cp examples/setup.json "$work/new-mac/"
cp demo.tape demo.snapshot.tape "$work/"
cd "$work"

# Provide a small, repeatable inventory. Keep personal dotfiles, login items
# and preferences off screen. The wizard and both dry runs use the real CLI.
cat > bin/brew <<'BREW'
#!/bin/bash
case "$*" in
  --version) echo "Homebrew" ;;
  leaves) printf '%s\n' git gh node pnpm ripgrep jq bat fzf tmux ;;
  "list --formula -1") printf '%s\n' git jq ;;
  "list --cask") printf '%s\n' visual-studio-code iterm2 figma rectangle ;;
  "list --cask -1") echo iterm2 ;;
  "info --cask"*) echo '{"casks":[]}' ;;
  tap) ;;
  *) exit 1 ;;
esac
BREW
chmod +x bin/brew
ln -s /usr/bin/false bin/defaults
ln -s /usr/bin/false bin/osascript
now=$(date -u +%FT%TZ)
for home in old-mac new-mac; do
  mkdir -p "$home/.openboot"
  printf '[user]\n  name = Alex Chen\n  email = alex@example.com\n' > "$home/.gitconfig"
  printf '{"fetched_at":"%s","entries":[]}' "$now" > "$home/.openboot/cask-index.json"
  printf '{"fetched_at":"%s","packages":[]}' "$now" > "$home/.openboot/packages-cache.json"
done

cat > session.sh <<'SESSION'
export PATH="$PWD/bin:/usr/bin:/bin:/usr/sbin:/sbin" OPENBOOT_DISABLE_AUTOUPDATE=1
export HOME="$PWD/$1" TERM=xterm-256color COLORTERM=truecolor
unset NO_COLOR GIT_CONFIG_GLOBAL GIT_CONFIG_COUNT OPENBOOT_PRESET OPENBOOT_USER
unset OPENBOOT_DOTFILES OPENBOOT_GIT_NAME OPENBOOT_GIT_EMAIL
export GIT_CONFIG_NOSYSTEM=1 XDG_CONFIG_HOME="$HOME/.config"
cd "$HOME" || exit 1
PS1='\[\e[1;36m\]'$1' \[\e[32m\]❯\[\e[0m\] '
# Capture scans /Applications and reads the host name even with an isolated HOME.
sanitize_snapshot() {
  jq -e '{version, captured_at, packages, git, shell, macos_prefs}' snapshot.json > safe.json &&
    mv safe.json snapshot.json
}
clear
SESSION

vhs demo.tape
vhs demo.snapshot.tape
cp demo.gif demo.webm demo.snapshot.gif demo.snapshot.webm "$root/"
