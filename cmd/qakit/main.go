package main

import (
	"os"

	"github.com/marekbrtkwcz/qakit/internal/cli"
)

func main() {
	if err := cli.NewRootCmd().Execute(); err != nil {
		os.Exit(cli.ExitCodeOf(err))
	}
}
