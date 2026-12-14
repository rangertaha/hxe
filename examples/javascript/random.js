#!/usr/bin/env node
// Prints a random number every second and answers lines sent to stdin.
const readline = require("readline");

readline.createInterface({ input: process.stdin }).on("line", (line) => {
  console.log(`received: ${line}`);
});
setInterval(() => console.log(Math.floor(Math.random() * 100)), 1000);
