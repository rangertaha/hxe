# hxe program create examples/python/program.hcl
# pwd is relative to this file.
program "py-random" {
  description = "Random numbers from Python; try: hxe program send py-random hi"
  exec        = "python3 random.py"
  pwd         = "."
  enabled     = true
  autostart   = true
  retries     = 3
}
