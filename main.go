package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("archnews %s\n", version)
		return
	}
	program := tea.NewProgram(initialModel())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "archnews: %v\n", err)
		os.Exit(1)
	}
}
