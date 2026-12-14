# Programs keep running when the server dies, and the next server picks
# them up again.
set cols 124
set rows 32
set title "hxe: programs outlive the server"
output docs/_static/videos/survive.mp4
env XDG_CONFIG_HOME=$HXE_DEMO/xdg
env DEMO_STOP_ON_EXIT=false
env PS1=\[\e[38;2;122;162;247m\]~/demo\[\e[0m\] \[\e[38;2;187;154;247m\]❯ \[\e[0m\]
cleanup hxe program stop api loadgen worker ticker echo
cleanup docs/media/demo.sh stop
sh docs/media/demo.sh stop
sh docs/media/demo.sh start
sh hxe program create docs/media/demo.hcl
sh hxe program start api loadgen worker ticker echo
sh sleep 3

cd $HXE_DEMO/demo
spawn exec bash --norc --noprofile -i
sleep 1
type "hxe program list"
enter
sleep 3.5
type "clear; pkill -9 -f 'hxe server'"
enter
sleep 1.5
type "hxe program list"
enter
sleep 3
type "ps -o pid,etime,args -p $(pgrep -d, -f 'http.server|tick')"
enter
sleep 3.5
type "hxe server --config agent.hcl >>server.log 2>&1 &"
enter
sleep 2.5
type "clear; hxe program list"
enter
sleep 4
snapshot docs/images/survive.png
