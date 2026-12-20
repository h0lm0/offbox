# Reproducible terminal demo rendered to docs/assets/demo.gif:
#   vhs docs/demo.tape
#
# Requires a host with offbox prerequisites, a built golden image and the
# one-time `./offbox setup` completed. It only creates and removes its own
# demo VMs and named volume (demo, demo-clone, demo-loot).
Output docs/assets/demo.gif

Set Shell "bash"
Set FontFamily "FiraMono Nerd Font Mono"
Set FontSize 14
Set Width 1320
Set Height 720
Set Padding 16
Set Theme "Catppuccin Mocha"
Set TypingSpeed 25ms
Set PlaybackSpeed 2.0
Set WaitTimeout 60s
Set CursorBlink false

Hide
Type "cd $(git rev-parse --show-toplevel)"
Enter
Sleep 300ms
Type "export PS1='offbox ❯ '; ./offbox destroy demo -y >/dev/null 2>&1; ./offbox destroy demo-clone -y >/dev/null 2>&1; ./offbox volume rm demo-loot -y >/dev/null 2>&1; clear"
Enter
Wait+Line /❯/
Show

Type "./offbox version"
Enter
Wait+Line /❯/
Sleep 800ms

Type "./offbox new demo --net restricted --domain example.com --ip 10.10.10.0/24 -v demo-loot:/loot"
Enter
Wait+Line /❯/
Sleep 900ms

Type "./offbox ssh demo -- 'hostname; nmap --version | head -n1; sqlmap --version; hashcat --version; docker --version'"
Enter
Wait+Line /❯/
Sleep 900ms

Type "./offbox stop demo"
Enter
Wait+Line /❯/
Sleep 400ms

Type "./offbox snapshot demo create clean"
Enter
Wait+Line /❯/
Sleep 500ms

Type "./offbox snapshot demo ls"
Enter
Wait+Line /❯/
Sleep 1000ms

Type "./offbox clone demo demo-clone --fresh"
Enter
Wait+Line /❯/
Sleep 600ms

Type "./offbox up demo"
Enter
Wait+Line /❯/
Sleep 600ms

Type "./offbox list"
Enter
Wait+Line /❯/
Sleep 1000ms

Type "./offbox tui"
Enter
Sleep 2400ms
Type "4"
Sleep 2600ms
Type "2"
Sleep 1400ms
Type "3"
Sleep 1400ms
Type "1"
Sleep 1500ms

Hide
Type "q"
Wait+Line /❯/
Type "./offbox destroy demo -y >/dev/null 2>&1; ./offbox destroy demo-clone -y >/dev/null 2>&1; ./offbox volume rm demo-loot -y >/dev/null 2>&1; clear"
Enter
Wait+Line /❯/
Sleep 300ms
