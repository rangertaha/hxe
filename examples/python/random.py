#!/usr/bin/env python3
"""Prints a random number every second and answers lines sent to stdin."""
import random
import sys
import threading
import time


def answer():
    for line in sys.stdin:
        print(f"received: {line.rstrip()}", flush=True)


threading.Thread(target=answer, daemon=True).start()
while True:
    print(random.randint(0, 99), flush=True)
    time.sleep(1)
