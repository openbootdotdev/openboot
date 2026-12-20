# Record both demos with bash scripts/demo-wrapper.sh after building OpenBoot.
Output demo.snapshot.gif
Output demo.snapshot.webm

Set Shell "bash"
Set FontSize 18
Set Width 1280
Set Height 720
Set Padding 18
Set WindowBar Colorful
Set Framerate 25
Set Theme "Catppuccin Mocha"
Set TypingSpeed 32ms
Set CursorBlink false

Hide
Type@1ms "source ./session.sh old-mac || exit 1"
Enter
Sleep 400ms
Type "openboot snapshot --json > snapshot.json"
Show
Sleep 1.1s
Enter
Wait+Screen /Snapshot complete/
Sleep 1.4s
Hide
Type@1ms "sanitize_snapshot || exit 1"
Enter
Sleep 350ms
Ctrl+L
Sleep 150ms
Show
Type "cp snapshot.json ../new-mac/"
Enter
Sleep 1.4s
Hide
Type@1ms "cd .. && source ./session.sh new-mac || exit 1"
Enter
Sleep 400ms
Show
Type "openboot snapshot --import snapshot.json --dry-run"
Sleep 650ms
Enter
Wait+Screen /Space: toggle/
Sleep 1.6s
Tab
Sleep 850ms
Down 2
Sleep 450ms
Space
Sleep 1s
Enter
Wait+Screen /Dry run complete/
Sleep 3s
