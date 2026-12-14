# Quick start: create programs from a file, start them, read their output,
# send them input and stop them.
set cols 124
set rows 32
set title "hxe: quick start"
output docs/_static/videos/quickstart.mp4
env XDG_CONFIG_HOME=$HXE_DEMO/xdg
env PS1=\[\e[38;2;122;162;247m\]~/hxe\[\e[0m\] \[\e[38;2;187;154;247m\]❯ \[\e[0m\]
cleanup docs/media/demo.sh stop
sh docs/media/demo.sh stop
sh docs/media/demo.sh start

spawn exec bash --norc --noprofile -i
sleep 1
type "hxe program create examples/configs/demo.hcl"
enter
sleep 1.5
type "hxe program start ticker echo"
enter
sleep 2
type "hxe program list"
enter
sleep 3
snapshot docs/images/list.png
type "hxe program logs -f ticker"
enter
sleep 6
key ctrl+c
sleep 0.5
type "hxe program send echo 'hello from the shell'"
enter
sleep 1.5
type "hxe program logs echo"
enter
sleep 2.5
snapshot docs/images/logs.png
type "hxe program stop ticker echo"
enter
sleep 3
