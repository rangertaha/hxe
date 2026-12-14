# Programs that run anywhere, for trying hxe locally:
#   hxe program create examples/configs/demo.hcl
#   hxe program start ticker echo
#   hxe program logs -f ticker
#   hxe program send echo hello

program "ticker" {
  description = "Prints a counter, and a warning to stderr every 5th tick"
  exec        = "i=0; while true; do i=$((i+1)); echo tick $i; [ $((i % 5)) -eq 0 ] && echo warn $i >&2; sleep 1; done"
  enabled     = true
}

program "echo" {
  description = "Answers lines sent to its stdin"
  exec        = "while read -r line; do echo \"you said: $line\"; done"
  enabled     = true
}

program "flaky" {
  description = "Fails after 3 seconds; restarted up to 3 times"
  exec        = "echo starting; sleep 3; echo failing >&2; exit 1"
  enabled     = true
  retries     = 3
}

program "hooks" {
  description = "Shows preExec/postExec and environment"
  preExec     = "echo preparing"
  exec        = "echo \"hello $GREETING\"; sleep 2"
  postExec    = "echo cleaned up"
  env         = { GREETING = "from hxe" }
  enabled     = true
}
