#!/usr/bin/env nu
# Prints a random number every second.
loop {
  print (random int 0..99)
  sleep 1sec
}
