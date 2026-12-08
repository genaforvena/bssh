// Command bssh is SSH to a network rather than a machine. See docs/design.md.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "bssh: not implemented yet; see docs/design.md")
	os.Exit(2)
}
