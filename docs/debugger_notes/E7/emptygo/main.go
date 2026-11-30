// Command emptygo prints 1 and exits: the cost of starting a Go process, as a
// floor for the start-up measurements of the bag3l CLI (scratch code for E1).
package main

import "os"

func main() {
	os.Stdout.WriteString("1\n")
}
