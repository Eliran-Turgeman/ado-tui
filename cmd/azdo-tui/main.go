package main

import (
	"fmt"
	"os"

	"azdo-tui/internal/azdo"
	"azdo-tui/internal/config"
	"azdo-tui/internal/ui"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(1)
	}

	client := azdo.NewClient(cfg)
	app := ui.NewApp(client)
	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "application error: %v\n", err)
		os.Exit(1)
	}
}
