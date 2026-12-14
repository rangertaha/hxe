#!/usr/bin/env lua
-- Prints a random number every second. (Plain Lua has no non-blocking
-- stdin, so this one only writes.)
math.randomseed(os.time())
while true do
  print(math.random(0, 99))
  io.stdout:flush()
  os.execute("sleep 1")
end
