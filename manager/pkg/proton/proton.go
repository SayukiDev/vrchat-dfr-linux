// Package proton finds Proton installs and puts the gaze-VRS build of DXVK
// in them: d3d11.dll and dxgi.dll replace Proton's own, which are kept
// beside them to put back.
package proton

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// The two files DXVK's Direct3D 11 is made of.
var dlls = [2]string{"d3d11.dll", "dxgi.dll"}

// marker is in every patched d3d11.dll, in its log messages, and in no
// other: it tells a patched Proton apart without knowing which build it got.
var marker = []byte("GazeVRS: ")

// qvfrMarker is in the d3d11.dll of the experimental build that also draws
// in quad views, beside marker.
var qvfrMarker = []byte("QVFR rendering enabled")

// The builds of the patched DXVK.
const (
	// VariantVRS shades the edge of the image coarser.
	VariantVRS = "vrs"
	// VariantQVFR can also draw each eye as a small whole image and a
	// sharp one around the gaze. It is experimental.
	VariantQVFR = "qvfr"
)

// backupName is the folder, beside the DLLs, their originals are kept in.
const backupName = ".dfr-backup"

// targets are where a Proton keeps DXVK's 64-bit DLLs, newest layout first.
var targets = []string{
	"files/lib/wine/dxvk/x86_64-windows",
	"files/lib64/wine/dxvk",
	"dist/lib64/wine/dxvk",
}

// Install is one Proton found on this machine.
type Install struct {
	Name string
	Dir  string
	// Target is the folder holding its DXVK DLLs.
	Target string
	// Writable says the user can change Target: a Proton of the system's
	// packages needs an administrator.
	Writable bool
}

// Status is what a Proton's DXVK is now.
type Status struct {
	// Patched says its d3d11.dll is a gaze-VRS build, and Current that it
	// is the very build of the source checked against.
	Patched, Current bool
	// Variant is which build it is, "" when it is not patched.
	Variant string
	// Backup says the originals are kept to put back.
	Backup bool
	Err    string
}

func home() string {
	h, _ := os.UserHomeDir()
	return h
}

// steamRoots are where Steam keeps its data, native and Flatpak.
func steamRoots() []string {
	h := home()
	return []string{
		filepath.Join(h, ".local/share/Steam"),
		filepath.Join(h, ".steam/root"),
		filepath.Join(h, ".steam/steam"),
		filepath.Join(h, ".var/app/com.valvesoftware.Steam/.local/share/Steam"),
	}
}

// libraries are the Steam library folders named in root's libraryfolders.vdf.
func libraries(root string) []string {
	out := []string{root}
	data, err := os.ReadFile(filepath.Join(root, "config/libraryfolders.vdf"))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(strings.TrimSpace(line), `"`)
		// "path"		"/mnt/games/SteamLibrary"
		if len(fields) >= 5 && fields[1] == "path" {
			out = append(out, strings.ReplaceAll(fields[3], `\\`, `\`))
		}
	}
	return out
}

// targetOf is the DXVK folder of the Proton at dir, "" if dir is none.
func targetOf(dir string) string {
	for _, rel := range targets {
		t := filepath.Join(dir, rel)
		if _, err := os.Stat(filepath.Join(t, dlls[0])); err == nil {
			return t
		}
	}
	return ""
}

// At is the Proton at dir, as chosen by hand.
func At(dir string) (Install, bool) {
	t := targetOf(dir)
	if t == "" {
		return Install{}, false
	}
	return Install{Name: filepath.Base(dir), Dir: dir, Target: t, Writable: writable(t)}, true
}

func writable(dir string) bool {
	const wOK = 2
	return syscall.Access(dir, wOK) == nil
}

// Find lists the Protons on this machine: the compatibility tools of the
// user and of the system, and those Steam installed in its libraries.
func Find() []Install {
	var parents []string
	for _, root := range steamRoots() {
		parents = append(parents, filepath.Join(root, "compatibilitytools.d"))
		for _, lib := range libraries(root) {
			parents = append(parents, filepath.Join(lib, "steamapps/common"))
		}
	}
	parents = append(parents, "/usr/share/steam/compatibilitytools.d", "/usr/local/share/steam/compatibilitytools.d")

	seen := map[string]bool{}
	var out []Install
	for _, parent := range parents {
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, e := range entries {
			dir := filepath.Join(parent, e.Name())
			// The same Proton is reached by several of Steam's links.
			real, err := filepath.EvalSymlinks(dir)
			if err != nil || seen[real] {
				continue
			}
			seen[real] = true
			if in, ok := At(real); ok {
				in.Name = e.Name()
				out = append(out, in)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		// What the user can change comes first.
		if out[i].Writable != out[j].Writable {
			return out[i].Writable
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// variantOf is which patched build the d3d11.dll at path is, "" for none.
func variantOf(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	switch {
	case !bytes.Contains(data, marker):
		return "", nil
	case bytes.Contains(data, qvfrMarker):
		return VariantQVFR, nil
	}
	return VariantVRS, nil
}

func patched(path string) (bool, error) {
	v, err := variantOf(path)
	return v != "", err
}

func sum(path string) ([32]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(data), nil
}

// Check reads what the Proton with its DLLs in target holds. srcDir, if not
// empty, is the folder of the build to compare against.
func Check(target, srcDir string) Status {
	var st Status
	v, err := variantOf(filepath.Join(target, dlls[0]))
	if err != nil {
		st.Err = err.Error()
		return st
	}
	p := v != ""
	st.Patched, st.Variant = p, v
	if _, err := os.Stat(filepath.Join(target, backupName, dlls[0])); err == nil {
		st.Backup = true
	}
	if p && srcDir != "" {
		st.Current = true
		for _, name := range dlls {
			a, errA := sum(filepath.Join(target, name))
			b, errB := sum(filepath.Join(srcDir, name))
			if errA != nil || errB != nil || a != b {
				st.Current = false
			}
		}
	}
	return st
}

// ErrNoSource says the folder or archive named holds no patched DLLs.
var ErrNoSource = errors.New("d3d11.dll と dxgi.dll が見つかりません")

// ErrNotPatched says the DLLs named are not a gaze-VRS build.
var ErrNotPatched = errors.New("視線 VRS パッチ版の DXVK ではありません")

// ErrVariant says the DLLs named are the other build than the one asked for.
var ErrVariant = errors.New("選んだ種類とは別のビルドです")

func hasDLLs(dir string) bool {
	for _, name := range dlls {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

// Source is the folder holding the patched DLLs that path names: path
// itself, or, for a .zip, cacheDir after the two are unpacked into it.
// variant, if not empty, is the build they must be.
func Source(path, cacheDir, variant string) (string, error) {
	if path == "" {
		return "", ErrNoSource
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	dir := path
	if !info.IsDir() {
		if !strings.EqualFold(filepath.Ext(path), ".zip") {
			return "", ErrNoSource
		}
		if err := unzip(path, cacheDir); err != nil {
			return "", err
		}
		dir = cacheDir
	}
	if !hasDLLs(dir) {
		return "", ErrNoSource
	}
	switch v, err := variantOf(filepath.Join(dir, dlls[0])); {
	case err != nil:
		return "", err
	case v == "":
		return "", ErrNotPatched
	case variant != "" && v != variant:
		return "", ErrVariant
	}
	return dir, nil
}

// unzip unpacks the two DLLs of the archive, wherever they are in it, to dir.
func unzip(archive, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	found := 0
	for _, f := range zr.File {
		base := strings.ToLower(filepath.Base(f.Name))
		if f.FileInfo().IsDir() || (base != dlls[0] && base != dlls[1]) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, base), data, 0o644); err != nil {
			return err
		}
		found++
	}
	if found < len(dlls) {
		return ErrNoSource
	}
	return nil
}

// validTarget keeps the installer, which may run as an administrator, to
// folders that are a Proton's DXVK.
func validTarget(target string) error {
	clean := filepath.Clean(target)
	if !filepath.IsAbs(clean) {
		return fmt.Errorf("インストール先が絶対パスではありません: %s", target)
	}
	for _, rel := range targets {
		if strings.HasSuffix(clean, string(filepath.Separator)+rel) && hasDLLs(clean) {
			return nil
		}
	}
	return fmt.Errorf("Proton の DXVK フォルダではありません: %s", target)
}

// replace writes data as the file at path, whole at once.
func replace(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dfr-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return replace(to, data)
}

// Apply puts the patched DLLs of srcDir in target. The DLLs they replace are
// kept first, unless they are a patched build themselves: then the originals
// kept before stay.
func Apply(srcDir, target string) error {
	if err := validTarget(target); err != nil {
		return err
	}
	if !hasDLLs(srcDir) {
		return ErrNoSource
	}
	if ok, err := patched(filepath.Join(srcDir, dlls[0])); err != nil {
		return err
	} else if !ok {
		return ErrNotPatched
	}
	was, err := patched(filepath.Join(target, dlls[0]))
	if err != nil {
		return err
	}
	if !was {
		// These are Proton's own, newer than any kept before if Proton was
		// updated since.
		backup := filepath.Join(target, backupName)
		if err := os.MkdirAll(backup, 0o755); err != nil {
			return err
		}
		for _, name := range dlls {
			if err := copyFile(filepath.Join(target, name), filepath.Join(backup, name)); err != nil {
				return err
			}
		}
	}
	for _, name := range dlls {
		if err := copyFile(filepath.Join(srcDir, name), filepath.Join(target, name)); err != nil {
			return err
		}
	}
	return nil
}

// ErrNoBackup says there are no originals to put back.
var ErrNoBackup = errors.New("元の DLL のバックアップがありません。Proton を再インストールしてください")

// Restore puts Proton's own DLLs back in target and drops the copies kept.
// Where an update of Proton already replaced the patched build, only the
// copies, now out of date, are dropped.
func Restore(target string) error {
	if err := validTarget(target); err != nil {
		return err
	}
	backup := filepath.Join(target, backupName)
	is, err := patched(filepath.Join(target, dlls[0]))
	if err != nil {
		return err
	}
	if is {
		if !hasDLLs(backup) {
			return ErrNoBackup
		}
		for _, name := range dlls {
			if err := copyFile(filepath.Join(backup, name), filepath.Join(target, name)); err != nil {
				return err
			}
		}
	}
	return os.RemoveAll(backup)
}

// Helper is the flag that has the manager's executable do one of the two
// operations and exit, for running it as an administrator.
const Helper = "-dxvk-helper"

// RunHelper does what the helper's arguments say: "install src target" or
// "restore target".
func RunHelper(args []string) error {
	switch {
	case len(args) == 3 && args[0] == "install":
		return Apply(args[1], args[2])
	case len(args) == 2 && args[0] == "restore":
		return Restore(args[1])
	}
	return errors.New("usage: " + Helper + " install SRC TARGET | restore TARGET")
}

// elevated runs this executable as an administrator, through polkit, to do
// the helper's operation: for a Proton the user cannot change.
func elevated(args ...string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		return errors.New("管理者権限が必要ですが、pkexec が見つかりません")
	}
	out, err := exec.Command(pkexec, append([]string{self, Helper}, args...)...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		var exit *exec.ExitError
		// 126: the dialog was dismissed, 127: not authorized.
		if errors.As(err, &exit) && (exit.ExitCode() == 126 || exit.ExitCode() == 127) {
			return errors.New("管理者の認証が取り消されました")
		}
		if msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}

// Install applies srcDir to the Proton, asking for an administrator where
// the user cannot write to it.
func (in Install) Install(srcDir string) error {
	if in.Writable {
		return Apply(srcDir, in.Target)
	}
	return elevated("install", srcDir, in.Target)
}

// Uninstall restores the Proton's own DLLs, likewise.
func (in Install) Uninstall() error {
	if in.Writable {
		return Restore(in.Target)
	}
	return elevated("restore", in.Target)
}

// CloneSuffix is added to a Proton's name for the copy that gets patched.
const CloneSuffix = "-DFR"

// ErrCloneExists says the copy asked for is already there.
var ErrCloneExists = errors.New("同じ名前の Proton がすでにあります")

// ErrNoSteam says no Steam was found to put a copy of a Proton in.
var ErrNoSteam = errors.New("Steam のフォルダが見つかりません")

// toolsDir is the user's folder of compatibility tools, of the first Steam
// found.
func toolsDir() (string, error) {
	for _, root := range steamRoots() {
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			return filepath.Join(root, "compatibilitytools.d"), nil
		}
	}
	return "", ErrNoSteam
}

// CloneName is the name the copy of the Proton named name gets.
func CloneName(name string) string {
	return strings.TrimSuffix(name, CloneSuffix) + CloneSuffix
}

// manifest is the compatibilitytool.vdf of a tool named name: what Steam
// lists it by. A copy keeping its source's would be listed as the source.
func manifest(name string) string {
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name)
	return `"compatibilitytools"
{
  "compat_tools"
  {
    "` + q + `"
    {
      "install_path" "."
      "display_name" "` + q + `"
      "from_oslist"  "windows"
      "to_oslist"    "linux"
    }
  }
}
`
}

// Clone copies the Proton to the user's compatibility tools under name and
// puts the patched DLLs of srcDir in the copy, leaving the Proton itself as
// it is. Steam lists the copy after it is started again.
func (in Install) Clone(name, srcDir string) (Install, error) {
	parent, err := toolsDir()
	if err != nil {
		return Install{}, err
	}
	return in.CloneTo(parent, name, srcDir)
}

// CloneTo is Clone with the folder of compatibility tools given.
func (in Install) CloneTo(parent, name, srcDir string) (Install, error) {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return Install{}, fmt.Errorf("Proton の名前として使えません: %q", name)
	}
	// Refused before the long copy, not after it.
	if !hasDLLs(srcDir) {
		return Install{}, ErrNoSource
	}
	if ok, err := patched(filepath.Join(srcDir, dlls[0])); err != nil {
		return Install{}, err
	} else if !ok {
		return Install{}, ErrNotPatched
	}
	dest := filepath.Join(parent, name)
	if _, err := os.Lstat(dest); err == nil {
		return Install{}, ErrCloneExists
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Install{}, err
	}
	// Copied under another name first: Steam never sees half a Proton, and
	// what a failure leaves is told apart.
	tmp := filepath.Join(parent, "."+name+".partial")
	if err := os.RemoveAll(tmp); err != nil {
		return Install{}, err
	}
	defer os.RemoveAll(tmp)
	// cp shares the data with the source where the file system can
	// (btrfs, xfs), and keeps links and modes as they are.
	out, err := exec.Command("cp", "-a", "--reflink=auto", "--", in.Dir, tmp).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return Install{}, errors.New(msg)
		}
		return Install{}, err
	}
	// A Proton of the system's packages is read-only to its owner too.
	_ = os.Chmod(tmp, 0o755)
	if err := replace(filepath.Join(tmp, "compatibilitytool.vdf"), []byte(manifest(name))); err != nil {
		return Install{}, err
	}
	if err := os.Chmod(filepath.Join(tmp, "compatibilitytool.vdf"), 0o644); err != nil {
		return Install{}, err
	}
	rel, err := filepath.Rel(in.Dir, in.Target)
	if err != nil {
		return Install{}, err
	}
	target := filepath.Join(tmp, rel)
	for _, p := range []string{target, filepath.Join(target, dlls[0]), filepath.Join(target, dlls[1])} {
		if info, err := os.Stat(p); err == nil {
			_ = os.Chmod(p, info.Mode().Perm()|0o200)
		}
	}
	// A source that is patched already gives the copy its originals back
	// first, so that what the copy keeps is Proton's own.
	if was, err := patched(filepath.Join(target, dlls[0])); err != nil {
		return Install{}, err
	} else if was && hasDLLs(filepath.Join(target, backupName)) {
		if err := Restore(target); err != nil {
			return Install{}, err
		}
	}
	if err := Apply(srcDir, target); err != nil {
		return Install{}, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return Install{}, err
	}
	out2, ok := At(dest)
	if !ok {
		return Install{}, fmt.Errorf("コピーした Proton を確認できません: %s", dest)
	}
	return out2, nil
}
