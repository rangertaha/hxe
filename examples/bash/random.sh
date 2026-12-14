#!/usr/bin/env bash
# Prints a random number every second and answers lines sent to stdin.
while true; do
  if read -r -t 1 line; then
    echo "received: $line"
  else
    echo $((RANDOM % 100))
  fi
done
