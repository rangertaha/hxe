# hxe tui: the table, live stats for one program, the logs pane, stdin,
# filtering, sorting and help.
set cols 124
set rows 34
set title "hxe tui"
output docs/_static/videos/tui.mp4
gif docs/images/tui.gif 0 22
env XDG_CONFIG_HOME=$HXE_DEMO/xdg
cleanup docs/media/demo.sh stop
sh docs/media/demo.sh stop
sh docs/media/demo.sh start
sh hxe program create docs/media/demo.hcl
sh hxe program start api loadgen worker ticker echo

# Let the charts fill up before recording.
hide
spawn hxe tui
wait "worker"
sleep 45
show

sleep 2.5
snapshot docs/images/tui.png
key j 2
sleep 1
key space
sleep 4
snapshot docs/images/tui-stats.png
key j
sleep 2.5
key k
sleep 1
key esc
sleep 1
key l
sleep 4
snapshot docs/images/tui-logs.png
key h
key j
sleep 2.5
key j
sleep 1
key i
sleep 0.5
type "hello hxe"
sleep 0.5
snapshot docs/images/tui-input.png
enter
sleep 2.5
key esc
sleep 1.5
key j
key s
sleep 6
key /
type "run"
sleep 2
key esc
sleep 1
key o 2
sleep 2.5
key o 3
sleep 1
key ?
sleep 3
snapshot docs/images/tui-help.png
key esc
sleep 1
