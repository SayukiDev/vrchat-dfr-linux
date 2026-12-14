// Package gui is the desktop window: what is installed, whether gaze is
// arriving, and the settings DXVK follows while the game runs.
package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"dfrmanager/internal/overlay"
	"dfrmanager/internal/state"
	"dfrmanager/options"
	"dfrmanager/pkg/bridge"
	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/dxvkembed"
	"dfrmanager/pkg/gazeshm"
	"dfrmanager/pkg/proton"
	"dfrmanager/pkg/qvfrconfig"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu"
	"github.com/harukizmoe/mayu/components"
	"github.com/harukizmoe/mayu/theme"
)

type page int

const (
	pageStatus page = iota
	pageInstall
	pageDFR
	pageBridge
	pageOverlay
	pageSettings
)

type navEntry struct {
	page  page
	icon  *ui.SVG
	label string
}

var navMain = []navEntry{
	{pageStatus, iconStatus, "ステータス"},
	{pageInstall, iconDownload, "パッチ"},
	{pageDFR, iconTune, "DFR 設定"},
	{pageBridge, iconEye, "視線ブリッジ"},
	{pageOverlay, iconHeadset, "オーバーレイ"},
}

var navFoot = navEntry{pageSettings, iconSettings, "設定"}

func (p page) title() string {
	if p == pageSettings {
		return navFoot.label
	}
	for _, n := range navMain {
		if n.page == p {
			return n.label
		}
	}
	return ""
}

// saveDelay is how long a slider rests before its value is written to disk.
const saveDelay = 400 * time.Millisecond

// found is one Proton and what its DXVK is.
type found struct {
	proton.Install
	status proton.Status
	// patch is the id of the built-in patch whose DLLs the Proton holds,
	// empty when it holds none of them.
	patch string
}

// App is the window's state.
type App struct {
	opt *options.Options
	st  *state.Store
	// Bridge runs the gaze bridge. Nil, as in a test, the page shows it
	// stopped.
	Bridge *bridge.Runner

	// win is the window showing the app, nil while there is none. It is
	// the main thread's; live is the same window for the goroutines that
	// have it redrawn.
	win        *mygo.Window
	live       atomic.Pointer[mygo.Window]
	subscribed bool

	// WindowButtons has the title bar draw the minimize, maximize and close
	// buttons: the window is frameless, and the system draws none.
	WindowButtons bool
	// SystemDark reports whether the desktop is in its dark appearance, and
	// ThemeChanged is told the theme chosen, to have the window's frame
	// follow. Both are the host's; without them the window is dark.
	SystemDark   func() bool
	ThemeChanged func(theme string)
	// Pick asks the user for a path, starting from current, and reports
	// the one chosen, or false when none was. It is the system's file
	// dialog unless a test sets another.
	Pick func(kind PickKind, current string) (string, bool)
	// Copy puts text on the clipboard.
	Copy func(text string) error
	// Find lists the Protons on the machine, and CacheDir is where an
	// archive of the patched DLLs is unpacked.
	Find     func() []proton.Install
	CacheDir string
	// Patches lists the patches built into the manager, and Embedded
	// unpacks the DLLs of one and reports their folder, or
	// dxvkembed.ErrNone. Clone copies a Proton and patches the copy. All
	// are the real ones unless a test sets others.
	Patches  func() []dxvkembed.Patch
	Embedded func(id, cacheDir string) (string, error)
	Clone    func(in proton.Install, name, srcDir string) (proton.Install, error)
	// StartBridge and StopBridge run the bridge with the settings.
	StartBridge func() error
	StopBridge  func()

	page      page
	collapsed bool

	// The Protons found, the folder of the patched DLLs to install, and
	// why there is none.
	protons []found
	// patches is the built-in patches as listed, and patchDirs where the
	// DLLs of each were unpacked, by id; one that could not be is missing.
	patches   []dxvkembed.Patch
	patchDirs map[string]string
	// menus is the open state of each card's list of patches, by key.
	menus    map[string]*bool
	scanned  bool
	scanning bool
	// working is the Proton being installed to or restored, "" for none.
	working string

	// Drafts of the settings that apply on a button, not as they are
	// typed: a half-typed path must not be acted on.
	customProton         string
	bridgePath           string
	configPath, gazePath string
	qvfrPath             string
	// The size of one eye's image, as typed.
	eyeWidth, eyeHeight string

	// Sliders work in the units they show.
	fullArea, midArea, frame, dotRadius, gainY float64
	idleDelay                                  float64
	fixation                                   float64
	themeIdx                                   int
	// panelWidth is the dashboard panel's width shown, in meters.
	panelWidth float64
	// sourceIdx is the gaze source shown as chosen, an index of sources,
	// and variantIdx the way of drawing, an index of variants.
	sourceIdx  int
	variantIdx int
	// The quad views' sliders, in percent and pixels.
	quadScale, quadFocus, quadFocusScale, quadFade float64
	// lastQVFR is the settings those drafts were filled from.
	lastQVFR qvfrconfig.Settings
	frameOn  bool
	// lastDFR is the settings the drafts were filled from: changed in VR,
	// they are filled again.
	lastDFR dfrconfig.Settings

	saveAt  time.Time
	picking bool
}

func New(opt *options.Options, st *state.Store) *App {
	a := &App{opt: opt, st: st, Find: proton.Find, Patches: dxvkembed.List, Embedded: dxvkembed.Extract,
		Clone: func(in proton.Install, name, srcDir string) (proton.Install, error) { return in.Clone(name, srcDir) }}
	a.loadDrafts()
	return a
}

// Attach gives the app its window, and has the window follow the shared
// state as the services change it.
func (a *App) Attach(win *mygo.Window) {
	a.win = win
	a.live.Store(win)
	if a.subscribed {
		return
	}
	a.subscribed = true
	a.st.Subscribe(a.Invalidate)
}

// Detach takes win back once it is closed, so that nothing of it is kept.
func (a *App) Detach(win *mygo.Window) {
	if a.win == win {
		a.win = nil
		a.live.Store(nil)
	}
}

// Invalidate has the window drawn again, if there is one. It is safe from
// any goroutine.
func (a *App) Invalidate() {
	if win := a.live.Load(); win != nil {
		win.Invalidate()
	}
}

var themes = []string{options.ThemeSystem, options.ThemeLight, options.ThemeDark}

var sources = []string{options.SourceBridge, options.SourceSteamVR}

var variants = []string{proton.VariantVRS, proton.VariantQVFR}

// patchName is what the built-in patch with this id is called.
func (a *App) patchName(id string) string {
	for _, p := range a.patches {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

// menu is the open state of the list of patches with this key.
func (a *App) menu(key string) *bool {
	if a.menus == nil {
		a.menus = map[string]*bool{}
	}
	if a.menus[key] == nil {
		a.menus[key] = new(bool)
	}
	return a.menus[key]
}

// quadReady says a Proton holds a patch that can draw in quad views, or that
// none is patched yet, which the status says on its own.
func (a *App) quadReady() bool {
	patched := false
	for _, p := range a.protons {
		if p.status.Patched {
			patched = true
			if p.status.Variant == proton.VariantQVFR {
				return true
			}
		}
	}
	return !patched
}

// variantLabel names a build of the patched DXVK.
func variantLabel(v string) string {
	if v == proton.VariantQVFR {
		return "VRS + Quad View"
	}
	return "VRS"
}

func indexOf(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return 0
}

// loadDFR fills the drafts of the live settings.
func (a *App) loadDFR() {
	d := a.opt.DFR
	a.lastDFR = d
	a.fullArea, a.midArea, a.gainY = d.FullArea, d.MidArea, d.GainY
	a.idleDelay = d.IdleDelay
	a.dotRadius = float64(d.DotRadius)
	a.frameOn = d.Frame > 0
	if a.frameOn {
		a.frame = float64(d.Frame)
	} else if a.frame < 2 {
		a.frame = 3
	}
}

// loadQVFR fills the drafts of the quad views' settings.
func (a *App) loadQVFR() {
	q := a.opt.QVFR
	a.lastQVFR = q
	a.quadScale, a.quadFocus, a.quadFocusScale = q.Scale*100, q.Focus*100, q.FocusScale*100
	a.quadFade = float64(q.Fade)
	a.eyeWidth, a.eyeHeight = strconv.Itoa(q.EyeWidth), strconv.Itoa(q.EyeHeight)
}

// loadDrafts fills the drafts from the settings.
func (a *App) loadDrafts() {
	o := a.opt
	a.loadDFR()
	a.loadQVFR()
	a.bridgePath = o.Bridge.Path
	a.qvfrPath = o.QVFRPath
	a.variantIdx = indexOf(variants, o.Variant)
	a.configPath, a.gazePath = o.ConfigPath, o.GazePath
	a.fixation = o.Bridge.Distance
	a.panelWidth = o.Overlay.Width
	a.themeIdx = indexOf(themes, o.Appearance.Theme)
	a.sourceIdx = indexOf(sources, o.GazeSource)
}

// Dark reports whether the window shows in its dark appearance.
func (a *App) Dark() bool {
	switch a.opt.Appearance.Theme {
	case options.ThemeLight:
		return false
	case options.ThemeSystem:
		if a.SystemDark != nil {
			return a.SystemDark()
		}
	}
	return true
}

// async runs work off the main thread and done on it, with the window
// redrawn after. Without a window, as in a test, both run at once.
func (a *App) async(work func() func()) {
	if a.win == nil {
		work()()
		return
	}
	// The window as it is now: closed meanwhile, done still runs.
	win := a.win
	go func() {
		done := work()
		win.Update(done)
	}()
}

// apply saves the settings and has everything follow them now.
func (a *App) apply(c *ui.Context) {
	a.saveAt = time.Time{}
	a.lastDFR, a.lastQVFR = a.opt.DFR, a.opt.QVFR
	if err := a.opt.Apply(); err != nil {
		a.toastError(c, "設定を適用できませんでした", err)
	}
}

// applySoon has everything follow the settings now and writes them to disk
// once the control rests: a slider being dragged changes every frame.
func (a *App) applySoon(c *ui.Context) {
	a.lastDFR, a.lastQVFR = a.opt.DFR, a.opt.QVFR
	if err := a.opt.Updated(); err != nil {
		a.toastError(c, "設定を適用できませんでした", err)
	}
	a.saveAt = time.Now().Add(saveDelay)
}

func (a *App) toastError(c *ui.Context, title string, err error) {
	mayu.ShowToast(c, mayu.ToastOptions{Title: title, Description: err.Error(), Kind: mayu.ToastError, Close: true})
}

func (a *App) toastOK(c *ui.Context, title string) {
	mayu.ShowToast(c, mayu.ToastOptions{Title: title, Kind: mayu.ToastSuccess})
}

// scan looks the machine over: the patches built in, the Protons, and what
// each holds. It reads every Proton's DXVK, so it runs aside.
func (a *App) scan() {
	if a.scanning {
		return
	}
	a.scanning = true
	cache, custom, find := a.CacheDir, a.customProton, a.Find
	patches, unpack := a.Patches(), a.Embedded
	a.async(func() func() {
		dirs := map[string]string{}
		for _, p := range patches {
			if dir, err := unpack(p.ID, cache); err == nil {
				dirs[p.ID] = dir
			}
		}
		var list []found
		seen := map[string]bool{}
		installs := find()
		// One chosen by hand joins those found.
		if in, ok := proton.At(custom); ok {
			installs = append([]proton.Install{in}, installs...)
		}
		for _, in := range installs {
			if seen[in.Target] {
				continue
			}
			seen[in.Target] = true
			f := found{Install: in, status: proton.Check(in.Target, "")}
			if f.status.Patched {
				// Which of the patches built in it holds, if any.
				for _, p := range patches {
					if dir := dirs[p.ID]; dir != "" && proton.Check(in.Target, dir).Current {
						f.patch = p.ID
						break
					}
				}
			}
			list = append(list, f)
		}
		return func() {
			a.scanning, a.scanned = false, true
			a.protons, a.patches, a.patchDirs = list, patches, dirs
		}
	})
}

// patch puts patched DLLs in the Proton, or in a copy of it when copy is
// set, leaving the Proton as it is. source gives the folder of the DLLs:
// unpacking an archive, asking for an administrator and copying a Proton
// all take a while, so everything runs aside.
func (a *App) patch(c *ui.Context, in proton.Install, copy bool, source func() (string, error)) {
	if a.working != "" {
		return
	}
	a.working = in.Target
	name, clone := proton.CloneName(in.Name), a.Clone
	a.async(func() func() {
		src, err := source()
		if err == nil && copy {
			_, err = clone(in, name, src)
		} else if err == nil {
			err = in.Install(src)
		}
		return func() {
			a.working = ""
			switch {
			case err != nil && copy:
				a.toastError(c, in.Name+" をコピーできませんでした", err)
			case err != nil:
				a.toastError(c, in.Name+" を変更できませんでした", err)
			case copy:
				mayu.ShowToast(c, mayu.ToastOptions{Title: name + " を作りました",
					Description: "Steam を再起動すると、互換ツールの一覧に出ます。", Kind: mayu.ToastSuccess, Close: true})
			default:
				a.toastOK(c, in.Name+" にパッチを当てました")
			}
			a.scan()
		}
	})
}

// patchFrom asks for a folder or .zip of patched DLLs and patches with it.
func (a *App) patchFrom(c *ui.Context, in proton.Install, copy bool, kind PickKind) {
	if a.picking || a.working != "" {
		return
	}
	a.picking = true
	current, cache := a.opt.DLLSource, a.CacheDir
	ask := a.Pick
	if ask == nil {
		ask = a.systemPick
	}
	a.async(func() func() {
		path, ok := ask(kind, current)
		return func() {
			a.picking = false
			if !ok {
				return
			}
			// Where choosing starts next time.
			a.opt.DLLSource = path
			a.apply(c)
			a.patch(c, in, copy, func() (string, error) {
				// Whichever patch it is: the DLLs say so themselves.
				src, err := proton.Source(path, filepath.Join(cache, "manual"), "")
				if os.IsNotExist(err) {
					err = errors.New("指定した場所がありません")
				}
				return src, err
			})
		}
	})
}

// change installs to the Proton or restores it, whichever work does, and
// looks the machine over again. Asking for an administrator takes as long
// as the user does, so it runs aside.
func (a *App) change(c *ui.Context, in proton.Install, done string, work func() error) {
	if a.working != "" {
		return
	}
	a.working = in.Target
	a.async(func() func() {
		err := work()
		return func() {
			a.working = ""
			if err != nil {
				a.toastError(c, in.Name+" を変更できませんでした", err)
			} else {
				a.toastOK(c, in.Name+done)
			}
			a.scan()
		}
	})
}

// patchedCount is how many of the Protons found hold the patched DXVK.
func (a *App) patchedCount() int {
	n := 0
	for _, p := range a.protons {
		if p.status.Patched {
			n++
		}
	}
	return n
}

// ModeChanged takes the way of drawing as it was chosen elsewhere: the panel
// in VR. It is the main thread's.
func (a *App) ModeChanged() {
	a.variantIdx = indexOf(variants, a.opt.Variant)
	a.scan()
}

// launchOptions is what the game's launch options should be, for the way
// chosen.
func (a *App) launchOptions() string {
	o := a.opt
	vrs := dfrconfig.LaunchOptions(o.DFR, o.ConfigPath, o.GazePath, gazeshm.DefaultPath)
	if !o.QuadView() {
		return vrs
	}
	// Both ways are turned on, and the files the game reads say which one
	// draws: the way can then be changed as the game runs. The quad views
	// have their cost with VRS chosen too, so they are not in its options.
	const command = " %command%"
	return strings.TrimSuffix(vrs, command) + " " + strings.Join(qvfrconfig.Env(o.QVFRPath), " ") + command
}

func (a *App) bridgeRunning() bool { return a.Bridge != nil && a.Bridge.Running() }

func (a *App) show(p page) {
	if a.page == p {
		return
	}
	a.page = p
	if p == pageInstall || p == pageStatus {
		a.scan()
	}
}

// View is the window's view.
func (a *App) View(c *ui.Context) {
	t := mayu.Use(c, mayu.ThemeOptions{SeedColor: overlay.Seed(), Dark: a.Dark(), Density: mayu.DensityCompact})
	snap := a.st.Get()

	if !a.scanned && !a.scanning {
		a.scan()
	}
	// The settings changed elsewhere: the panel in VR.
	if a.opt.DFR != a.lastDFR {
		a.loadDFR()
	}
	if a.opt.QVFR != a.lastQVFR {
		a.loadQVFR()
	}
	if !a.saveAt.IsZero() {
		if wait := time.Until(a.saveAt); wait <= 0 {
			a.saveAt = time.Time{}
			if err := a.opt.Save(); err != nil {
				a.toastError(c, "設定を保存できませんでした", err)
			}
		} else {
			c.After(wait)
		}
	}

	mayu.ToastHostWith(c, mayu.ToastHostOptions{Placement: mayu.ToastBottomEnd})

	ui.Column(c).Fill().Background(t.Scheme.SurfaceContainerLow).Children(func() {
		a.titleBar(c, t)

		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			a.sidebar(c, t)

			ui.Box(c).Grow(1).FillHeight().Background(t.Scheme.Surface).
				Border(1, t.Scheme.OutlineVariant).Radius(theme.CornerMedium, 0, 0, 0).Children(func() {
				ui.Scroll(c).Fill().Key(int(a.page)).Transition(pageMotion).Children(func() {
					ui.Column(c).FillWidth().Padding(20, 24, 24, 28).Gap(12).Children(func() {
						switch a.page {
						case pageInstall:
							a.installPage(c, t)
						case pageDFR:
							a.dfrPage(c, t, snap)
						case pageBridge:
							a.bridgePage(c, t, snap)
						case pageOverlay:
							a.overlayPage(c, t, snap)
						case pageSettings:
							a.settingsPage(c, t)
						default:
							a.statusPage(c, t, snap)
						}
					})
				})
			})
		})
	})
}

// titleBar is the window's own title bar: the window has no system one. It
// moves the window, and keeps clear of the buttons the system still draws
// at the corner, or draws them itself where the window is frameless.
func (a *App) titleBar(c *ui.Context, t *theme.Theme) {
	bar := c.TitleBar()
	ui.Row(c).FillWidth().Height(max(bar.Height, 32)).Shrink(0).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).FillHeight().
			Padding(0, bar.Right+12, 0, bar.Left+14).Gap(8).AlignItems(ui.Center).
			DragWindow().Children(func() {
			ui.Icon(c, iconTune).Size(14, 14).TextColor(t.Scheme.OnSurfaceVariant)
			ui.Text(c, "DFR Manager").FontSize(sizeSmall).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
		})
		if win := a.win; a.WindowButtons && win != nil {
			if windowButton(c, t, iconMinimize, "最小化", false) {
				win.Minimize()
			}
			icon, label := iconMaximize, "最大化"
			if win.IsMaximized() {
				icon, label = iconRestore, "元に戻す"
			}
			if windowButton(c, t, icon, label, false) {
				win.ToggleMaximize()
			}
			if windowButton(c, t, iconClose, "閉じる", true) {
				win.Close()
			}
		}
	})
}

// windowButton is one of the title bar's buttons, as tall as the bar. The
// one that closes the window turns red under the pointer.
func windowButton(c *ui.Context, t *theme.Theme, icon *ui.SVG, label string, closes bool) bool {
	b := ui.ButtonBase(c).Width(44).FillHeight().Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Label(label)
	bg, fg := ui.Transparent, t.Scheme.OnSurfaceVariant
	if closes && (b.Hovered() || b.Pressed()) {
		bg, fg = t.Scheme.Error, t.Scheme.OnError
	} else {
		bg = components.ApplyStateLayer(bg, fg, b.Hovered(), false, b.Pressed())
	}
	b.Background(b.AnimateColor("bg", bg, motionColor)).TextColor(b.AnimateColor("fg", fg, motionColor))
	b.Children(func() {
		ui.Icon(c, icon).Size(14, 14)
	})
	return b.Clicked()
}

func (a *App) sidebar(c *ui.Context, t *theme.Theme) {
	target := float32(1)
	if a.collapsed {
		target = 0
	}
	// The sidebar folds and unfolds with a spring; open is how far it is.
	col := ui.Column(c).Shrink(0).FillHeight().Padding(8, sidebarPad, 12, sidebarPad).Gap(4).Clip()
	open := min(max(col.AnimateTo("open", target, ui.Smooth), 0), 1)
	col.Width(sidebarNarrow + (sidebarWide-sidebarNarrow)*open).Children(func() {
		for _, n := range navMain {
			if navItem(c, t, n.icon, n.label, a.page == n.page, open) {
				a.show(n.page)
			}
		}

		ui.Spacer(c)
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			icon, tip := iconLeft, "サイドバーをたたむ"
			if a.collapsed {
				icon, tip = iconRight, "サイドバーをひらく"
			}
			btn := outlinedIconButton(c, icon).OnClick(func() { a.collapsed = !a.collapsed })
			btn.Element.Label(tip)
			mayu.Tooltip(c, btn.Element, tip)
		})
		ui.Spacer(c)

		if navItem(c, t, navFoot.icon, navFoot.label, a.page == navFoot.page, open) {
			a.show(navFoot.page)
		}
	})
}

// header is the top of a page: its title, and its actions on the right.
func (a *App) header(c *ui.Context, t *theme.Theme, actions func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, a.page.title()).FontSize(sizePageTitle).FontWeight(500).
			TextColor(t.Scheme.OnSurface).SingleLine()
		ui.Spacer(c)
		if actions != nil {
			actions()
		}
	})
}

// slider is a slider on a draft: set writes the draft to the settings, which
// are followed at once and saved when the slider rests.
func (a *App) slider(c *ui.Context, v *float64, lo, hi float64, label, format string, set func()) {
	before := *v
	mayu.LabeledSlider(c, v, lo, hi, mayu.LabeledSliderOptions{
		Label:       label,
		FormatValue: func(v float64) string { return fmt.Sprintf(format, v) },
	})
	if *v != before {
		set()
		a.applySoon(c)
	}
}

// PickKind is what a path setting holds, which decides the dialog that
// chooses it.
type PickKind int

const (
	// PickFile is an existing file, PickFolder a folder.
	PickFile PickKind = iota
	PickFolder
)

// startDir is where a dialog opens for a setting holding current.
func startDir(current string) string {
	for dir := current; dir != "" && dir != "/" && dir != "."; dir = filepath.Dir(dir) {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// systemPick asks with the system's file dialog, over the window.
func (a *App) systemPick(kind PickKind, current string) (string, bool) {
	opts := mygo.OpenDialogOptions{Parent: a.win, Title: "ファイルを選択", DefaultPath: startDir(current)}
	if kind == PickFolder {
		opts.Title, opts.Directory = "フォルダを選択", true
	}
	got, err := mygo.Dialog.Open(opts)
	if err != nil || len(got) == 0 {
		return "", false
	}
	return got[0], true
}

// pathField is a text field holding a path, with a button that chooses it
// in the system's file dialog. The path can still be typed.
func (a *App) pathField(c *ui.Context, t *theme.Theme, value *string, label string, kind PickKind) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).Children(func() {
			textField(c, t, value, label, "")
		})
		b := outlinedButton(c, "参照…").Icon(iconFolder).Disabled(a.picking).OnClick(func() {
			a.pick(kind, value)
		})
		b.Element.Label(label + "を参照")
	})
}

// pick shows the dialog without holding the window up, and puts what it
// chose in value.
func (a *App) pick(kind PickKind, value *string) {
	if a.picking {
		return
	}
	a.picking = true
	current := *value
	ask := a.Pick
	if ask == nil {
		ask = a.systemPick
	}
	a.async(func() func() {
		path, ok := ask(kind, current)
		return func() {
			a.picking = false
			if ok {
				*value = path
			}
		}
	})
}
