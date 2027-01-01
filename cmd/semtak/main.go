// Command semtak is a TAK-compatible server built on SemEngine.
package main

import (
	"fmt"
	"os"
)

// version is set at build time with -ldflags "-X main.version=<tag>".
var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println("semtak", version)
		return
	}
	fmt.Fprintln(os.Stderr, "semtak: the server is not implemented yet; run 'semtak version'")
	os.Exit(2)
}
