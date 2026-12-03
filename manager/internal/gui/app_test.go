package gui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dfrmanager/internal/state"
	"dfrmanager/options"
	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/proton"

	"github.com/egoist/mygo/ui"
)

// fixture is an app over a made-up machine: one Proton the user owns, and a
// folder of patched DLLs.
func fixture(t *testing.T) (*App, *ui.Tester, string) {
	t.Helper()
	root := t.TempDir()
	write := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(root, "GE-Proton", "files/lib/wine/dxvk/x86_64-windows")
	write(filepath.Join(target, "d3d11.dll"), "original")
	write(filepath.Join(target, "dxgi.dll"), "original")
	src := filepath.Join(root, "dist/dxvk")
	write(filepath.Join(src, "d3d11.dll"), "GazeVRS: init")
	write(filepath.Join(src, "dxgi.dll"), "dxgi")

	opt := options.NewOptions(filepath.Join(root, "settings.json"))
	opt.DLLSource = src
	opt.ConfigPath = filepath.Join(root, "config")
	opt.AddHook(func(o *options.Options) error { return dfrconfig.Write(o.ConfigPath, o.DFR) })
	a := New(opt, state.New())
	a.Find = func() []proton.Install {
		in, _ := proton.At(filepath.Join(root, "GE-Proton"))
		return []proton.Install{in}
	}
	tt := ui.NewTesterWith(a.View, 1000, 1500, ui.TesterOptions{Dark: true})
	tt.Frame()
	return a, tt, target
}

func snapshot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("GUI_SNAPSHOT_DIR")
	if dir == "" {
		return
	}
	tt.Advance(time.Second)
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v\n%s", label, err, strings.Join(tt.Texts(), " | "))
	}
	tt.Advance(time.Second)
	tt.Frame()
}

func TestInstallAndRestore(t *testing.T) {
	a, tt, target := fixture(t)
	if !tt.HasText("パッチ版 DXVK が入っていません") {
		t.Fatalf("status: %v", tt.Texts())
	}
	snapshot(t, tt, "status")
	click(t, tt, "インストール")
	if !tt.HasText("GE-Proton") || !tt.HasText("状態: 未インストール (Proton 標準の DXVK)") {
		t.Fatalf("install page: %v", tt.Texts())
	}
	click(t, tt, "GE-Proton にインストール")
	data, _ := os.ReadFile(filepath.Join(target, "d3d11.dll"))
	if string(data) != "GazeVRS: init" {
		t.Fatalf("d3d11.dll = %q", data)
	}
	if !tt.HasText("状態: パッチ版をインストール済み (最新)") || a.patchedCount() != 1 {
		t.Fatalf("after install: %v", tt.Texts())
	}
	snapshot(t, tt, "install")
	click(t, tt, "GE-Proton を元に戻す")
	data, _ = os.ReadFile(filepath.Join(target, "d3d11.dll"))
	if string(data) != "original" {
		t.Fatalf("restored d3d11.dll = %q", data)
	}
}

func TestDFRSettingsWriteTheLiveFile(t *testing.T) {
	a, tt, _ := fixture(t)
	click(t, tt, "DFR 設定")
	snapshot(t, tt, "dfr")
	// Changed elsewhere, as by the panel in VR, the page follows.
	a.opt.DFR.FullArea, a.opt.DFR.Frame = 30, 4
	tt.Frame()
	if a.fullArea != 30 || !a.frameOn {
		t.Fatalf("drafts not refreshed: %v %v", a.fullArea, a.frameOn)
	}
	click(t, tt, "初期値に戻す")
	data, err := os.ReadFile(a.opt.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := dfrconfig.Parse(dfrconfig.Settings{}, string(data)); got != dfrconfig.New() {
		t.Fatalf("live file: %+v", got)
	}
}

func TestPages(t *testing.T) {
	a, tt, _ := fixture(t)
	a.st.Update(func(s *state.Snapshot) {
		s.Gaze, s.GazeU, s.GazeV = state.GazeTracking, [2]float32{0.4, 0.6}, [2]float32{0.5, 0.5}
		s.VR = state.VRConnected
	})
	for _, p := range []struct{ nav, want, file string }{
		{"視線ブリッジ", "視線が届いています", "bridge"},
		{"オーバーレイ", "パネルを有効にする", "overlay"},
		{"設定", "ダイナミックカラー", "settings"},
	} {
		click(t, tt, p.nav)
		if !tt.HasText(p.want) {
			t.Fatalf("%s: %v", p.nav, tt.Texts())
		}
		snapshot(t, tt, p.file)
	}

	// Gaze from SteamVR: the bridge is stopped and its settings go away.
	stopped := false
	a.StopBridge = func() { stopped = true }
	click(t, tt, "視線ブリッジ")
	click(t, tt, "SteamVR")
	if a.opt.GazeSource != options.SourceSteamVR || !stopped {
		t.Fatalf("source = %q, bridge stopped = %v", a.opt.GazeSource, stopped)
	}
	if tt.HasText("ブリッジの場所") || !tt.HasText("SteamVR から視線が届いていません") {
		t.Fatalf("steamvr source: %v", tt.Texts())
	}
	a.st.Update(func(s *state.Snapshot) { s.Direct = state.DirectTracking })
	tt.Frame()
	if !tt.HasText("視線が届いています") {
		t.Fatalf("steamvr tracking: %v", tt.Texts())
	}
	snapshot(t, tt, "bridge-steamvr")
	a.st.Update(func(s *state.Snapshot) { s.Direct, s.DirectErr = state.DirectError, "locked" })
	tt.Frame()
	if !tt.HasText("視線ファイルに書き込めません") {
		t.Fatalf("steamvr error: %v", tt.Texts())
	}

	if !strings.Contains(a.launchOptions(), "DXVK_GAZE_CONFIG=") {
		t.Fatalf("launch options lack the config path: %s", a.launchOptions())
	}
}
