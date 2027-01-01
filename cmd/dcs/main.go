package main

import (
	"os"

	"github.com/dilmune/dcs-cli/internal/commands"
)

func main() {
	cmd := commands.NewRootCmd()
	if err := commands.Execute(cmd, os.Args[1:]); err != nil {
		commands.PrintFailure(err)
		os.Exit(1)
	}
}
