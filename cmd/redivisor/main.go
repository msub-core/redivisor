// Package main is the entry point for the redivisor binary.
//
// The CLI, TUI, and HTTP server are all served from this single binary; the
// concrete subcommands live in internal/cli.
package main

import (
	"fmt"
	"os"

	"github.com/lee101570/redivisor/internal/cli"
)

func main() {
	if err := cli.NewRootCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "redivisor:", err)
		os.Exit(1)
	}
}
