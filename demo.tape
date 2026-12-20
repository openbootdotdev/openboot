# Record both demos with bash scripts/demo-wrapper.sh after building OpenBoot.
Output demo.gif
Output demo.webm

Set Shell "bash"
Set FontSize 23
Set Width 1280
Set Height 720
Set Padding 28
Set WindowBar Colorful
Set Framerate 25
Set LoopOffset 20%
Set Theme "Catppuccin Mocha"
Set TypingSpeed 32ms
Set CursorBlink false

Hide
Type@1ms "source ./session.sh new-mac || exit 1"
Enter
Sleep 400ms
Type "openboot install --from setup.json --dry-run"
Show
Sleep 1.5s
Enter
Wait+Screen /Quick Setup/
Sleep 2s
Down
Sleep 1s
Up
Sleep 1.2s
Enter
Wait+Screen /Dry-run preview/
Sleep 1.4s
Space
Sleep 1.8s
Enter
Wait+Screen /Dry run complete/
Sleep 3.3s
