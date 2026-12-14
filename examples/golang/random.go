// Prints a random number every second and answers lines sent to stdin
// (hxe program send <name> hello).
package main

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"time"
)

func main() {
	go func() {
		in := bufio.NewScanner(os.Stdin)
		for in.Scan() {
			fmt.Printf("received: %s\n", in.Text())
		}
	}()
	for range time.Tick(time.Second) {
		fmt.Println(rand.Intn(100))
	}
}
