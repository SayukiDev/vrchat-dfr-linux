package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"time"

	"dfrmanager/internal/app"
	"dfrmanager/pkg/openvr"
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

	// Ask SteamVR for gaze for a few seconds and print what it gives: to
	// check a headset's eye tracking without the window.
	if len(os.Args) > 1 && os.Args[1] == "-gaze-probe" {
		if err := probeGaze(3 * time.Second); err != nil {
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

func probeGaze(d time.Duration) error {
	vr, err := openvr.Init()
	if err != nil {
		return err
	}
	defer vr.Close()
	got := 0
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		left, right, ok := vr.FoveationCenter()
		if ok {
			got++
		}
		fmt.Printf("ok=%v left=(%.3f, %.3f) right=(%.3f, %.3f)\n", ok, left[0], left[1], right[0], right[1])
	}
	fmt.Printf("%d readings with gaze\n", got)
	return nil
}
