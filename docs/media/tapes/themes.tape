# Every theme, with the logs pane open.
set cols 124
set rows 34
set title "hxe tui --theme"
output docs/_static/videos/themes.mp4
gif docs/images/themes.gif 0 30
env XDG_CONFIG_HOME=$HXE_DEMO/xdg
cleanup docs/media/demo.sh stop
sh docs/media/demo.sh stop
sh docs/media/demo.sh start
sh hxe program create docs/media/demo.hcl
sh hxe program start api loadgen worker ticker echo flaky

hide
spawn hxe tui
wait "worker"
sleep 20
key j 2
key l
sleep 2
key h
show

sleep 2.5
snapshot docs/images/themes/tokyonight.png
key t
sleep 3
snapshot docs/images/themes/catppuccin-mocha.png
key t
sleep 3
snapshot docs/images/themes/catppuccin-latte.png
key t
sleep 3
snapshot docs/images/themes/gruvbox.png
key t
sleep 3
snapshot docs/images/themes/kanagawa.png
key t
sleep 3
snapshot docs/images/themes/rose-pine.png
key t
sleep 3
snapshot docs/images/themes/nord.png
key t
sleep 3
snapshot docs/images/themes/onedark.png
key t
sleep 3
snapshot docs/images/themes/terminal.png
key t
sleep 1.5
