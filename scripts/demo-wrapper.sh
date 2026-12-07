#!/bin/bash
set -euo pipefail

GREEN='\033[0;32m'
DIM='\033[2m'
RESET='\033[0m'

echo ""
echo "OpenBoot Installer"
echo "=================="
echo ""

sleep 0.2
echo -e "${GREEN}✓${RESET} Xcode Command Line Tools ready"

sleep 0.2
echo -e "${GREEN}✓${RESET} Homebrew ready"

sleep 0.15
echo ""
echo -e "${DIM}Detected: darwin/arm64${RESET}"
sleep 0.15
echo "Downloading OpenBoot v1.1.0..."
sleep 0.4
echo -e "${GREEN}✓${RESET} Downloaded to ~/.openboot/bin/openboot"
sleep 0.15
echo -e "${GREEN}✓${RESET} Checksum verified"
sleep 0.15
echo -e "${GREEN}✓${RESET} Added to PATH"
echo ""

sleep 0.3

# Use a fake HOME so the real git identity is not shown in the public demo
DEMO_HOME=$(mktemp -d)
trap 'rm -rf "$DEMO_HOME"' EXIT
export HOME="$DEMO_HOME"
export OPENBOOT_DISABLE_AUTOUPDATE=1
git config --global user.name "Alex Chen"
git config --global user.email "alex@example.com"

/tmp/openboot-demo install --dry-run </dev/tty
