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
	"dfrmanager/pkg/dxvkembed"
	"dfrmanager/pkg/proton"
	"dfrmanager/pkg/qvfrconfig"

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
	quad := filepath.Join(root, "dist/dxvk-qvfr")
	write(filepath.Join(quad, "d3d11.dll"), "GazeVRS: init QVFR rendering enabled")
	write(filepath.Join(quad, "dxgi.dll"), "dxgi")

	opt := options.NewOptions(filepath.Join(root, "settings.json"))
	opt.ConfigPath = filepath.Join(root, "config")
	opt.QVFRPath = filepath.Join(root, "qvfr")
	opt.AddHook(func(o *options.Options) error { return dfrconfig.Write(o.ConfigPath, o.DFR) })
	opt.AddHook(func(o *options.Options) error {
		if !o.QuadView() {
			return nil
		}
		return qvfrconfig.Write(o.QVFRPath, o.QVFR, o.GazePath)
	})
	a := New(opt, state.New())
	// The patches built in.
	a.Patches = func() []dxvkembed.Patch {
		return []dxvkembed.Patch{{ID: "vrs", Name: "VRS"}, {ID: "qvfr", Name: "VRS + Quad View"}}
	}
	a.Embedded = func(id, _ string) (string, error) {
		switch id {
		case "vrs":
			return src, nil
		case "qvfr":
			return quad, nil
		}
		return "", dxvkembed.ErrNone
	}
	a.Clone = func(in proton.Install, name, srcDir string) (proton.Install, error) {
		return in.CloneTo(filepath.Join(root, "compatibilitytools.d"), name, srcDir)
	}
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
	click(t, tt, "パッチ")
	if !tt.HasText("GE-Proton") || !tt.HasText("状態: パッチなし (Proton 標準の DXVK)") {
		t.Fatalf("patch page: %v", tt.Texts())
	}
	click(t, tt, "GE-Proton: パッチを当てる")
	data, _ := os.ReadFile(filepath.Join(target, "d3d11.dll"))
	if string(data) != "GazeVRS: init" {
		t.Fatalf("d3d11.dll = %q", data)
	}
	if !tt.HasText("状態: パッチ済み (VRS、最新)") || a.patchedCount() != 1 {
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

func TestQuadViewMode(t *testing.T) {
	a, tt, target := fixture(t)
	vrs := a.launchOptions()
	if strings.Contains(vrs, "QVFR") {
		t.Fatalf("VRS launch options: %s", vrs)
	}
	click(t, tt, "パッチ")
	click(t, tt, "GE-Proton: パッチを当てる")

	// The way of drawing is chosen with its settings, not with the patch.
	click(t, tt, "DFR 設定")
	if !tt.HasText("解像度の範囲") || tt.HasText("ゲームの描画先") {
		t.Fatalf("VRS settings: %v", tt.Texts())
	}
	click(t, tt, "Quad View (実験的)")
	// The way chosen leaves the patch chosen alone, and says it does not fit.
	if !a.opt.QuadView() || a.srcVariant != proton.VariantVRS {
		t.Fatalf("variant = %q, patch = %q", a.opt.Variant, a.srcVariant)
	}
	if !tt.HasText("いま選んでいるパッチは Quad View に対応していません。「パッチ」で対応したパッチを選んで当ててください。") {
		t.Fatalf("patch without quad views: %v", tt.Texts())
	}
	if tt.HasText("解像度の範囲") || !tt.HasText("ゲームの描画先") || !tt.HasText("実験的な機能です") {
		t.Fatalf("quad-view settings: %v", tt.Texts())
	}
	snapshot(t, tt, "dfr-qvfr")
	want := "DXVK_QVFR=1 DXVK_QVFR_CONTROL_FILE='" + qvfrconfig.WinePath(a.opt.QVFRPath) + "' %command%"
	if got := a.launchOptions(); got != want {
		t.Fatalf("launch options:\n got %s\nwant %s", got, want)
	}
	a.opt.QVFR.Scale = 0.25
	tt.Frame()
	if a.quadScale != 25 {
		t.Fatalf("drafts not refreshed: %v", a.quadScale)
	}
	// Reset is of the way shown, and leaves the other's settings.
	a.opt.DFR.FullArea = 30
	click(t, tt, "初期値に戻す")
	data, err := os.ReadFile(a.opt.QVFRPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != qvfrconfig.New().Text(qvfrconfig.WinePath(a.opt.GazePath)) {
		t.Fatalf("control file:\n%s", got)
	}
	if a.opt.DFR.FullArea != 30 {
		t.Fatalf("VRS settings reset too: %+v", a.opt.DFR)
	}

	// The patch is chosen on its own page, from those built in.
	click(t, tt, "パッチ")
	if !tt.HasText("このパッチは Quad View に対応していません") || !tt.HasText("状態: パッチ済み (VRS、最新)") {
		t.Fatalf("VRS patch for quad views: %v", tt.Texts())
	}
	click(t, tt, "VRS (埋め込み)")
	click(t, tt, "VRS + Quad View (埋め込み)")
	if a.opt.Patch != "qvfr" || a.srcVariant != proton.VariantQVFR || a.opt.PatchSource != options.PatchEmbedded {
		t.Fatalf("patch = %q (%q)", a.opt.Patch, a.srcVariant)
	}
	if tt.HasText("このパッチは Quad View に対応していません") || !tt.HasText("状態: パッチ済み (VRS。選んだパッチとは別です)") {
		t.Fatalf("other patch installed: %v", tt.Texts())
	}
	snapshot(t, tt, "install-qvfr")
	click(t, tt, "GE-Proton: 入れ替える")
	data, _ = os.ReadFile(filepath.Join(target, "d3d11.dll"))
	if !strings.Contains(string(data), "QVFR rendering enabled") {
		t.Fatalf("d3d11.dll = %q", data)
	}
	if !tt.HasText("状態: パッチ済み (VRS + Quad View、最新)") {
		t.Fatalf("after change: %v", tt.Texts())
	}
}

func TestPatchSources(t *testing.T) {
	a, tt, target := fixture(t)
	root := filepath.Dir(filepath.Dir(a.opt.ConfigPath + "/x"))
	click(t, tt, "パッチ")
	if a.srcDir != filepath.Join(root, "dist/dxvk") || tt.HasText("DLL の場所") {
		t.Fatalf("embedded: %q: %v", a.srcDir, tt.Texts())
	}

	// A patch this manager does not hold is not asked for: its first is.
	a.opt.Patch = "gone"
	if a.patchID() != "vrs" {
		t.Fatalf("patch = %q", a.patchID())
	}
	a.opt.Patch = ""

	// A patch that cannot be unpacked says so, and one is chosen by hand.
	a.Embedded = func(string, string) (string, error) { return "", dxvkembed.ErrNone }
	click(t, tt, "再スキャン")
	if !tt.HasText("埋め込まれたパッチを使えません") || a.srcDir != "" {
		t.Fatalf("no DLLs built in: %v", tt.Texts())
	}
	click(t, tt, "VRS (埋め込み)")
	click(t, tt, "手動で選ぶ (フォルダ / zip)")
	if a.opt.PatchSource != options.PatchManual || !tt.HasText("DLL の場所") || !tt.HasText("パッチ版 DXVK が見つかりません") {
		t.Fatalf("manual, nothing chosen: %v", tt.Texts())
	}
	// By hand, either build is taken as it is.
	a.dllSource = filepath.Join(root, "dist/dxvk-qvfr")
	tt.Frame()
	click(t, tt, "適用")
	if a.srcDir != a.dllSource || a.srcVariant != proton.VariantQVFR {
		t.Fatalf("manual: %q %q", a.srcDir, a.srcVariant)
	}
	click(t, tt, "GE-Proton: パッチを当てる")
	data, _ := os.ReadFile(filepath.Join(target, "d3d11.dll"))
	if !strings.Contains(string(data), "QVFR rendering enabled") {
		t.Fatalf("d3d11.dll = %q", data)
	}
	// A build that cannot draw the way chosen is warned about.
	a.opt.Variant = proton.VariantQVFR
	a.dllSource = filepath.Join(root, "dist/dxvk")
	tt.Frame()
	click(t, tt, "適用")
	if !tt.HasText("このパッチは Quad View に対応していません") {
		t.Fatalf("VRS build for quad views: %v", tt.Texts())
	}
}

func TestCopyAndPatch(t *testing.T) {
	a, tt, target := fixture(t)
	root := filepath.Dir(filepath.Dir(a.opt.ConfigPath + "/x"))
	click(t, tt, "パッチ")
	click(t, tt, "GE-Proton: コピーしてパッチ")
	copied := filepath.Join(root, "compatibilitytools.d", "GE-Proton-DFR")
	data, _ := os.ReadFile(filepath.Join(copied, "files/lib/wine/dxvk/x86_64-windows", "d3d11.dll"))
	if string(data) != "GazeVRS: init" {
		t.Fatalf("copy's d3d11.dll = %q", data)
	}
	vdf, _ := os.ReadFile(filepath.Join(copied, "compatibilitytool.vdf"))
	if !strings.Contains(string(vdf), `"display_name" "GE-Proton-DFR"`) {
		t.Fatalf("manifest: %s", vdf)
	}
	// The Proton copied is as it was.
	data, _ = os.ReadFile(filepath.Join(target, "d3d11.dll"))
	if string(data) != "original" {
		t.Fatalf("source's d3d11.dll = %q", data)
	}
	if !tt.HasText("GE-Proton-DFR を作りました") {
		t.Fatalf("after copy: %v", tt.Texts())
	}
	// A second copy under the same name is refused, and says so.
	click(t, tt, "GE-Proton: コピーしてパッチ")
	if !tt.HasText("GE-Proton をコピーできませんでした") {
		t.Fatalf("second copy: %v", tt.Texts())
	}
}
