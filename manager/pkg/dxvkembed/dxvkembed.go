// Package dxvkembed holds the patched DXVK DLLs built into the manager, so
// that it can patch a Proton with nothing else at hand.
//
// The DLLs are put in payload/ before the manager is built (see
// scripts/build-manager.sh). A manager built without them holds none, and
// says so.
package dxvkembed

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

//go:embed all:payload
var payload embed.FS

// The two files a build is made of, as in pkg/proton.
var dlls = [2]string{"d3d11.dll", "dxgi.dll"}

// ErrNone says the manager was built without the DLLs asked for.
var ErrNone = errors.New("このマネージャーにはパッチ版 DXVK が埋め込まれていません")

// Has says the DLLs of the build named variant are built in.
func Has(variant string) bool { return has(payload, variant) }

// Extract unpacks the DLLs of the build named variant under cacheDir and
// returns the folder holding them. The folder is named after what it holds,
// so the same DLLs are unpacked once and another manager's never mix in.
func Extract(variant, cacheDir string) (string, error) {
	return extract(payload, variant, cacheDir)
}

func member(variant, name string) string {
	return path.Join("payload", variant, name+".gz")
}

func has(fsys fs.FS, variant string) bool {
	if variant == "" {
		return false
	}
	for _, name := range dlls {
		if info, err := fs.Stat(fsys, member(variant, name)); err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

func extract(fsys fs.FS, variant, cacheDir string) (string, error) {
	if !has(fsys, variant) {
		return "", ErrNone
	}
	var packed [len(dlls)][]byte
	sum := sha256.New()
	for i, name := range dlls {
		data, err := fs.ReadFile(fsys, member(variant, name))
		if err != nil {
			return "", err
		}
		packed[i] = data
		sum.Write(data)
	}
	dir := filepath.Join(cacheDir, "embedded-"+variant+"-"+hex.EncodeToString(sum.Sum(nil))[:12])
	done := filepath.Join(dir, ".complete")
	if _, err := os.Stat(done); err == nil {
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for i, name := range dlls {
		if err := unpack(packed[i], filepath.Join(dir, name)); err != nil {
			return "", err
		}
	}
	// Written last: a folder left half unpacked is unpacked again.
	if err := os.WriteFile(done, nil, 0o644); err != nil {
		return "", err
	}
	return dir, nil
}

func unpack(packed []byte, to string) error {
	zr, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return err
	}
	defer zr.Close()
	tmp, err := os.CreateTemp(filepath.Dir(to), ".dfr-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, zr); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), to)
}
