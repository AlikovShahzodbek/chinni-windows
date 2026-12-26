// A version that tells its number and then does not open: the renewal has to go back from it.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println("99.0.0")
		return
	}
	os.Exit(1)
}
