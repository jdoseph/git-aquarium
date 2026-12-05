# Regenerate with: vhs docs/demo.tape   (needs vhs, ttyd, ffmpeg, and git-aquarium on PATH)
# Expects a clone of github.com/charmbracelet/bubbletea at /tmp/bubbletea.
Output "demo.gif"
Set Shell bash
Set FontSize 14
Set Width 1000
Set Height 620
Set Padding 10
Set Framerate 25
Set Theme "Dracula"

Hide
Type "cd /tmp/bubbletea && clear"
Enter
Show

Type "git-aquarium --seed 42"
Sleep 400ms
Enter
Sleep 14s
Type "q"
Sleep 300ms
