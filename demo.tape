# OpenBoot Demo (~21s)
#
# Prerequisites:
#   go build -ldflags "-X github.com/openbootdotdev/openboot/internal/cli.version=1.1.0" \
#     -o /tmp/openboot-demo ./cmd/openboot
#   cp scripts/demo-wrapper.sh /tmp/openboot-demo-wrapper.sh
#   chmod +x /tmp/openboot-demo-wrapper.sh
#
# Record: vhs demo.tape

Output demo.gif
Output demo.webm

Set Shell "bash"
Set FontSize 18
Set Width 1280
Set Height 720
Set Padding 24
Set Framerate 60
Set Theme "Catppuccin Mocha"
Set TypingSpeed 45ms
Set CursorBlink false

Hide
Type "PS1='$ '"
Enter
Type "bash() { /tmp/openboot-demo-wrapper.sh; }"
Enter
Type "curl() { echo x; }"
Enter
Type "clear"
Enter
Show

# [0s] curl command
Sleep 250ms
Type "curl -fsSL openboot.dev/install.sh | bash"
Sleep 450ms
Enter

# Wait for installer intro + v5 wizard boot probes (probe, brew, scan, sync)
Sleep 5.0s

# Boot screen: select [2] Developer loadout
Down
Sleep 650ms
Enter

# Two-pane Select screen: absorb layout, browse categories on left sidebar
Sleep 1.3s
Left
Sleep 350ms
Down
Sleep 450ms
Down
Sleep 550ms

# Search for "cursor" and toggle it on (Enter while typing toggles & clears search)
Type "/"
Sleep 250ms
Type@75ms "cursor"
Sleep 1.3s
Enter
Sleep 900ms

# Advance to Review / Confirm screen
Enter

# Confirm screen: review summary, toggle dotfiles off & back on, then confirm
Sleep 1.3s
Down
Sleep 350ms
Space
Sleep 450ms
Space
Sleep 550ms
Enter

# Linear scrollback apply & completion summary — hold before loop
Sleep 4.0s
