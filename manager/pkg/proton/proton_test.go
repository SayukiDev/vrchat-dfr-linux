package proton

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestApplyAndRestore(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "Proton", targets[0])
	write(t, filepath.Join(target, "d3d11.dll"), "original d3d11")
	write(t, filepath.Join(target, "dxgi.dll"), "original dxgi")
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "d3d11.dll"), "v1 GazeVRS: init")
	write(t, filepath.Join(src, "dxgi.dll"), "v1 dxgi")

	in, ok := At(filepath.Join(root, "Proton"))
	if !ok || in.Target != target || !in.Writable {
		t.Fatalf("At = %+v, %v", in, ok)
	}
	if st := Check(target, src); st.Patched || st.Backup || st.Err != "" {
		t.Fatalf("fresh: %+v", st)
	}
	if err := in.Install(src); err != nil {
		t.Fatal(err)
	}
	if st := Check(target, src); !st.Patched || !st.Current || !st.Backup {
		t.Fatalf("installed: %+v", st)
	}

	// A newer build goes over the old one, and the originals stay kept.
	write(t, filepath.Join(src, "d3d11.dll"), "v2 GazeVRS: init")
	if st := Check(target, src); !st.Patched || st.Current {
		t.Fatalf("outdated: %+v", st)
	}
	if err := in.Install(src); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(target, backupName, "d3d11.dll")); got != "original d3d11" {
		t.Fatalf("backup = %q", got)
	}

	if err := in.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(target, "d3d11.dll")); got != "original d3d11" {
		t.Fatalf("restored = %q", got)
	}
	if st := Check(target, src); st.Patched || st.Backup {
		t.Fatalf("restored: %+v", st)
	}
}

func TestProtonUpdateBetween(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "Proton", targets[0])
	write(t, filepath.Join(target, "d3d11.dll"), "old d3d11")
	write(t, filepath.Join(target, "dxgi.dll"), "old dxgi")
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "d3d11.dll"), "GazeVRS: init")
	write(t, filepath.Join(src, "dxgi.dll"), "dxgi")
	if err := Apply(src, target); err != nil {
		t.Fatal(err)
	}
	// Proton updates: its new DLLs replace the patched ones.
	write(t, filepath.Join(target, "d3d11.dll"), "new d3d11")
	write(t, filepath.Join(target, "dxgi.dll"), "new dxgi")
	if st := Check(target, src); st.Patched || !st.Backup {
		t.Fatalf("updated: %+v", st)
	}
	// The stale copies must not come back over the new DLLs.
	if err := Restore(target); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(target, "d3d11.dll")); got != "new d3d11" {
		t.Fatalf("after restore = %q", got)
	}
	// Installing again keeps the new originals.
	if err := Apply(src, target); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(target, backupName, "d3d11.dll")); got != "new d3d11" {
		t.Fatalf("backup = %q", got)
	}
}

func TestRefusals(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "Proton", targets[0])
	write(t, filepath.Join(target, "d3d11.dll"), "original")
	write(t, filepath.Join(target, "dxgi.dll"), "original")
	plain := filepath.Join(root, "plain")
	write(t, filepath.Join(plain, "d3d11.dll"), "stock dxvk")
	write(t, filepath.Join(plain, "dxgi.dll"), "stock dxvk")
	if err := Apply(plain, target); !errors.Is(err, ErrNotPatched) {
		t.Fatalf("unpatched source: %v", err)
	}
	if err := Apply(filepath.Join(root, "none"), target); !errors.Is(err, ErrNoSource) {
		t.Fatalf("missing source: %v", err)
	}
	// Not a Proton's DXVK folder: nothing is written there, even with DLLs.
	other := filepath.Join(root, "other")
	write(t, filepath.Join(other, "d3d11.dll"), "x")
	write(t, filepath.Join(other, "dxgi.dll"), "x")
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "d3d11.dll"), "GazeVRS: init")
	write(t, filepath.Join(src, "dxgi.dll"), "dxgi")
	if err := Apply(src, other); err == nil {
		t.Fatal("wrote outside a Proton")
	}
	if err := Restore(other); err == nil {
		t.Fatal("restored outside a Proton")
	}
	if err := RunHelper([]string{"install", src}); err == nil {
		t.Fatal("helper took too few arguments")
	}
	// A patched Proton with no originals kept cannot be put back.
	write(t, filepath.Join(target, "d3d11.dll"), "GazeVRS: init")
	if err := Restore(target); !errors.Is(err, ErrNoBackup) {
		t.Fatalf("no backup: %v", err)
	}
}

func TestSourceZip(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "dxvk-gaze-vrs.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, text := range map[string]string{
		"dxvk-gaze-vrs/d3d11.dll": "GazeVRS: init", "dxvk-gaze-vrs/dxgi.dll": "dxgi", "dxvk-gaze-vrs/README": "x",
	} {
		w, _ := zw.Create(name)
		w.Write([]byte(text))
	}
	zw.Close()
	f.Close()
	dir, err := Source(archive, filepath.Join(root, "cache"), VariantVRS)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "d3d11.dll")); got != "GazeVRS: init" {
		t.Fatalf("unzipped = %q", got)
	}
	if _, err := Source(filepath.Join(root, "missing"), root, ""); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestVariants(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "Proton", targets[0])
	write(t, filepath.Join(target, "d3d11.dll"), "original")
	write(t, filepath.Join(target, "dxgi.dll"), "original")
	vrs := filepath.Join(root, "dxvk")
	write(t, filepath.Join(vrs, "d3d11.dll"), "GazeVRS: init")
	write(t, filepath.Join(vrs, "dxgi.dll"), "dxgi")
	// The quad-view build holds the gaze-VRS messages too.
	quad := filepath.Join(root, "dxvk-qvfr")
	write(t, filepath.Join(quad, "d3d11.dll"), "GazeVRS: init QVFR rendering enabled size=")
	write(t, filepath.Join(quad, "dxgi.dll"), "dxgi")

	if _, err := Source(vrs, root, VariantQVFR); !errors.Is(err, ErrVariant) {
		t.Fatalf("VRS build taken as quad view: %v", err)
	}
	if _, err := Source(quad, root, VariantVRS); !errors.Is(err, ErrVariant) {
		t.Fatalf("quad-view build taken as VRS: %v", err)
	}
	for _, c := range []struct{ dir, variant string }{{vrs, VariantVRS}, {quad, VariantQVFR}} {
		if dir, err := Source(c.dir, root, c.variant); err != nil || dir != c.dir {
			t.Fatalf("%s: %q, %v", c.variant, dir, err)
		}
		if _, err := Source(c.dir, root, ""); err != nil {
			t.Fatalf("%s, any build: %v", c.variant, err)
		}
	}

	if err := Apply(vrs, target); err != nil {
		t.Fatal(err)
	}
	if st := Check(target, vrs); st.Variant != VariantVRS || !st.Current {
		t.Fatalf("VRS installed: %+v", st)
	}
	// Changing builds goes over the patched one and keeps Proton's own.
	if err := Apply(quad, target); err != nil {
		t.Fatal(err)
	}
	if st := Check(target, quad); st.Variant != VariantQVFR || !st.Current || !st.Backup {
		t.Fatalf("quad view installed: %+v", st)
	}
	if st := Check(target, vrs); st.Variant != VariantQVFR || st.Current {
		t.Fatalf("against the other build: %+v", st)
	}
	if got := read(t, filepath.Join(target, backupName, "d3d11.dll")); got != "original" {
		t.Fatalf("backup = %q", got)
	}
	if err := Restore(target); err != nil {
		t.Fatal(err)
	}
	if st := Check(target, ""); st.Patched || st.Variant != "" {
		t.Fatalf("restored: %+v", st)
	}
}

func TestClone(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "system", "GE-Proton")
	target := filepath.Join(dir, targets[0])
	write(t, filepath.Join(target, "d3d11.dll"), "original d3d11")
	write(t, filepath.Join(target, "dxgi.dll"), "original dxgi")
	write(t, filepath.Join(dir, "proton"), "#!/bin/sh")
	write(t, filepath.Join(dir, "compatibilitytool.vdf"), `"compatibilitytools" { "compat_tools" { "GE-Proton" { "display_name" "GE-Proton" } } }`)
	if err := os.Symlink("proton", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "d3d11.dll"), "GazeVRS: init")
	write(t, filepath.Join(src, "dxgi.dll"), "patched dxgi")
	in, _ := At(dir)
	tools := filepath.Join(root, "steam", "compatibilitytools.d")

	if CloneName("GE-Proton") != "GE-Proton-DFR" || CloneName("GE-Proton-DFR") != "GE-Proton-DFR" {
		t.Fatal(CloneName("GE-Proton"), CloneName("GE-Proton-DFR"))
	}
	for _, bad := range []string{"", "a/b", "..", ".hidden"} {
		if _, err := in.CloneTo(tools, bad, src); err == nil {
			t.Fatalf("name %q accepted", bad)
		}
	}
	if _, err := in.CloneTo(tools, "GE-Proton-DFR", filepath.Join(root, "none")); !errors.Is(err, ErrNoSource) {
		t.Fatalf("missing source: %v", err)
	}

	out, err := in.CloneTo(tools, "GE-Proton-DFR", src)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "GE-Proton-DFR" || out.Dir != filepath.Join(tools, "GE-Proton-DFR") || !out.Writable {
		t.Fatalf("copy = %+v", out)
	}
	// The copy is patched and keeps the originals; the source is as it was.
	if st := Check(out.Target, src); !st.Patched || !st.Current || !st.Backup {
		t.Fatalf("copy: %+v", st)
	}
	if got := read(t, filepath.Join(out.Target, backupName, "d3d11.dll")); got != "original d3d11" {
		t.Fatalf("copy's backup = %q", got)
	}
	if got := read(t, filepath.Join(target, "d3d11.dll")); got != "original d3d11" {
		t.Fatalf("source changed: %q", got)
	}
	if st := Check(target, src); st.Patched || st.Backup {
		t.Fatalf("source: %+v", st)
	}
	// Steam lists the copy under its own name.
	vdf := read(t, filepath.Join(out.Dir, "compatibilitytool.vdf"))
	if !strings.Contains(vdf, `"GE-Proton-DFR"`) || strings.Contains(vdf, `"GE-Proton"`) {
		t.Fatalf("manifest:\n%s", vdf)
	}
	if link, err := os.Readlink(filepath.Join(out.Dir, "link")); err != nil || link != "proton" {
		t.Fatalf("link = %q, %v", link, err)
	}
	// Nothing is left beside it.
	if entries, _ := os.ReadDir(tools); len(entries) != 1 {
		t.Fatalf("left behind: %v", entries)
	}
	if _, err := in.CloneTo(tools, "GE-Proton-DFR", src); !errors.Is(err, ErrCloneExists) {
		t.Fatalf("second copy: %v", err)
	}

	// A patched source: the copy gets Proton's own DLLs kept, not patched ones.
	if err := Apply(src, target); err != nil {
		t.Fatal(err)
	}
	newer := filepath.Join(root, "newer")
	write(t, filepath.Join(newer, "d3d11.dll"), "GazeVRS: init QVFR rendering enabled")
	write(t, filepath.Join(newer, "dxgi.dll"), "newer dxgi")
	in, _ = At(dir)
	out, err = in.CloneTo(tools, "GE-Proton-QV", newer)
	if err != nil {
		t.Fatal(err)
	}
	if st := Check(out.Target, newer); !st.Current || st.Variant != VariantQVFR {
		t.Fatalf("copy of patched: %+v", st)
	}
	if got := read(t, filepath.Join(out.Target, backupName, "d3d11.dll")); got != "original d3d11" {
		t.Fatalf("copy of patched keeps %q", got)
	}
}
