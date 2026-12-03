package app

import (
	"log/slog"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// windowBackground shows until the window's view is first drawn.
	windowBackground = "#111318"
	// frameless has the window made without any frame, where hiding the
	// title bar is not enough: a Wayland compositor that decorates windows
	// itself (KWin) keeps its title bar over a hidden one. The view draws
	// the window buttons (gui.App.WindowButtons).
	frameless = runtime.GOOS == "linux"
)

// openMain opens the window. Closed, the window is let go with all it held,
// and showMain opens another: the app goes on without one.
func (a *App) openMain() {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "DFR Manager",
		Width:           920,
		Height:          680,
		MinWidth:        640,
		MinHeight:       440,
		StateKey:        "main",
		TitleBarStyle:   mygo.TitleBarHidden,
		Frameless:       frameless,
		BackgroundColor: windowBackground,
		Content:         ui.View(a.ui.View),
	})
	a.win = win
	a.ui.Attach(win)
	win.OnClosed(func() {
		a.ui.Detach(win)
		if a.win == win {
			a.win = nil
		}
		if !a.quitting && a.tray {
			slog.Info("ウィンドウを閉じました。通知領域で動作を続けます")
		}
	})
}

// showMain brings the window to the front, opening it again if it was
// closed.
func (a *App) showMain() {
	if a.win == nil || a.win.IsDestroyed() {
		a.openMain()
		return
	}
	a.win.Show()
	a.win.Focus()
}

// keepInTray leaves the app running as its window is closed, so that the
// bridge and the panel in SteamVR go on: it stays as an icon in the
// notification area, whose menu opens the window again and quits.
func (a *App) keepInTray() {
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      Name,
		Icon:    a.cfg.Icon,
		ToolTip: "DFR Manager",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "ウィンドウを表示", Click: func(*mygo.MenuItem, *mygo.Window) { a.showMain() }},
			{Type: mygo.MenuItemSeparator},
			{Label: "終了", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		}),
	})
	if err != nil {
		// Without an icon there is no way back to a closed window: the close
		// button quits, as the last window closing does.
		slog.Warn("通知領域にアイコンを置けません。ウィンドウを閉じると終了します", "err", err)
	} else {
		a.tray = true
		mygo.App.OnWindowAllClosed(func() {})
		mygo.App.OnQuit(tray.Destroy)
	}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		for _, arg := range args {
			if arg == "-quit" || arg == "--quit" {
				mygo.App.Quit()
				return
			}
		}
		a.showMain()
	})
}
