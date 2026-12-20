# README demo recording.
# Build first: go build -o .\tmp\app.exe .
# Run from the project root: vhs .\tmp\readme-demo.tape

Set Shell "powershell"
Set Theme "Catppuccin Mocha"
Set FontSize 14
Set Width 1000
Set Height 600
Set Padding 16
Set CursorBlink false
Set TypingSpeed 60ms
Env TERM xterm-256color

Output assets/demo.gif

Hide
Type "clear"
Enter
Show

Type ".\tmp\app.exe"
Enter
Sleep 2s

# Guest login
Down
Down
Enter
Sleep 1200ms

# Timer test
Enter
Sleep 800ms
Type "the quick brown fox jumps over"
Sleep 900ms
Escape
Sleep 800ms

# Daily challenge hub
Down
Down
Down
Enter
Sleep 1200ms
Escape
Sleep 500ms
