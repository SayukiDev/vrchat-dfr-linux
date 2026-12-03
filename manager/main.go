package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"

	"dfrmanager/internal/app"
	"dfrmanager/pkg/proton"
)

// icon is the icon in the notification area and in SteamVR's dashboard.
//
//go:embed assets/icon.png
var icon []byte

func main() {
	// Run as an administrator to change a Proton the user cannot write to:
	// one operation, no window.
	if len(os.Args) > 1 && os.Args[1] == proton.Helper {
		if err := proton.RunHelper(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	cfg := app.Config{Icon: icon}
	flag.BoolVar(&cfg.OverlayPreview, "overlay-preview", false, "show the SteamVR panel in a desktop window")
	flag.BoolVar(&cfg.Quit, "quit", false, "quit the running instance")
	flag.Parse()

	app.Run(cfg)
}
