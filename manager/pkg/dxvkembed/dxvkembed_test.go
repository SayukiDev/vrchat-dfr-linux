package dxvkembed

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func gz(text string) *fstest.MapFile {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte(text))
	zw.Close()
	return &fstest.MapFile{Data: buf.Bytes()}
}

func TestExtract(t *testing.T) {
	fsys := fstest.MapFS{
		"payload/README":           {Data: []byte("x")},
		"payload/vrs/d3d11.dll.gz": gz("GazeVRS: init"),
		"payload/vrs/dxgi.dll.gz":  gz("dxgi"),
		// Half a build is no build.
		"payload/qvfr/d3d11.dll.gz": gz("GazeVRS: init QVFR rendering enabled"),
	}
	if !has(fsys, "vrs") || has(fsys, "qvfr") || has(fsys, "") || has(fsys, "none") || has(fsys, "../payload/vrs") {
		t.Fatal("has")
	}
	if got := list(fsys); len(got) != 1 || got[0] != (Patch{ID: "vrs", Name: "vrs"}) {
		t.Fatalf("list = %+v", got)
	}
	cache := t.TempDir()
	if _, err := extract(fsys, "qvfr", cache); !errors.Is(err, ErrNone) {
		t.Fatalf("half a build: %v", err)
	}
	dir, err := extract(fsys, "vrs", cache)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "d3d11.dll")); string(data) != "GazeVRS: init" {
		t.Fatalf("d3d11.dll = %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "dxgi.dll")); string(data) != "dxgi" {
		t.Fatalf("dxgi.dll = %q", data)
	}

	// Unpacked once: what is there is used as it is.
	if err := os.WriteFile(filepath.Join(dir, "dxgi.dll"), []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := extract(fsys, "vrs", cache)
	if err != nil || again != dir {
		t.Fatalf("again: %q, %v", again, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "dxgi.dll")); string(data) != "kept" {
		t.Fatal("unpacked twice")
	}
	// A folder left half unpacked is done over.
	os.Remove(filepath.Join(dir, ".complete"))
	if _, err := extract(fsys, "vrs", cache); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "dxgi.dll")); string(data) != "dxgi" {
		t.Fatal("half-unpacked folder kept")
	}

	// Another patch is another folder, listed by its name.
	fsys["payload/vrs/name"] = &fstest.MapFile{Data: []byte("VRS\n")}
	fsys["payload/zz-other/d3d11.dll.gz"] = gz("GazeVRS: other")
	fsys["payload/zz-other/dxgi.dll.gz"] = gz("dxgi")
	fsys["payload/zz-other/name"] = &fstest.MapFile{Data: []byte("Another patch")}
	want := []Patch{{ID: "zz-other", Name: "Another patch"}, {ID: "vrs", Name: "VRS"}}
	if got := list(fsys); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("list = %+v", got)
	}

	// Other DLLs go to another folder.
	fsys["payload/vrs/dxgi.dll.gz"] = gz("newer dxgi")
	other, err := extract(fsys, "vrs", cache)
	if err != nil || other == dir {
		t.Fatalf("newer build: %q, %v", other, err)
	}
}

func TestBuiltIn(t *testing.T) {
	// Built without DLLs, as in a checkout, the manager holds none.
	for _, v := range []string{"vrs", "qvfr"} {
		if Has(v) {
			t.Skipf("%s is built in", v)
		}
		if _, err := Extract(v, t.TempDir()); !errors.Is(err, ErrNone) {
			t.Fatalf("%s: %v", v, err)
		}
	}
}
