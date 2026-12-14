# Three servers in a cluster, managed from one client and one TUI.
set cols 140
set rows 36
set title "hxe: cluster"
output docs/_static/videos/cluster.mp4
env XDG_CONFIG_HOME=$HXE_DEMO/xdg
env PS1=\[\e[38;2;122;162;247m\]~/hxe\[\e[0m\] \[\e[38;2;187;154;247m\]❯ \[\e[0m\]
cleanup docs/media/demo.sh stop
sh docs/media/demo.sh stop
sh docs/media/demo.sh cluster
sh for n in n1 n2 n3; do hxe program create --node $n docs/media/demo.hcl; done
sh hxe program start --node n1 api loadgen worker
sh hxe program start --node n2 worker ticker
sh hxe program start --node n3 ticker flaky

spawn exec bash --norc --noprofile -i
sleep 1
type "hxe nodes"
enter
sleep 2.5
snapshot docs/images/nodes.png
type "clear; hxe program list --all"
enter
sleep 4
snapshot docs/images/list-all.png
type "clear; hxe program start n3:echo"
enter
sleep 1.5
type "hxe program send n3:echo 'hi from n1'"
enter
sleep 1.5
type "hxe program logs n3:echo"
enter
sleep 3
type "hxe tui"
enter
wait "overview"
sleep 4
snapshot docs/images/tui-cluster.png
key h
sleep 1
key j
sleep 2
key j
sleep 2
snapshot docs/images/tui-cluster-node.png
key j
sleep 2
key l
key j 2
key space
sleep 4
key esc
key h
key k 3
sleep 2
key q
sleep 1
