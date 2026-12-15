# DFR Manager

English | [日本語](README.ja.md)

A desktop manager for the gaze-driven VRS setup in this repository, written in
Go with [MyGo](https://github.com/egoist/mygo) and
[Mayu](https://github.com/harukizmoe/mayu) (Material Design 3). Linux only.

- **Patch** – finds the Proton installs on the machine (Steam's own, the
  compatibility tools in your home and those of system packages), shows which
  hold the patched DXVK, and patches, updates or restores them. The patches
  are built into the manager, and the button that patches opens the list to
  choose from (VRS, VRS + Quad View, or a folder or `.zip` of other DLLs). Proton's own `d3d11.dll` and `dxgi.dll` are kept in
  `.dfr-backup/` beside them. A Proton owned by root (e.g. `proton-cachyos`
  from pacman) is changed through `pkexec`.
- **Copy and patch** – copies a Proton to your compatibility tools as
  `<name>-DFR` and patches the copy, leaving the Proton itself as it is. Steam
  lists the copy after it is started again. On btrfs and XFS the copy shares
  its data with the original and takes next to no space.
- **DFR settings** – the areas, the outer shading rate, the debug overlays,
  the gaze corrections, and whether to shade the whole image at the outer rate
  while there is no gaze (headset off, or eyes shut). Changes are written to the live settings file
  (`/dev/shm/vrchat_dfr_config`), and the patched DXVK is told to reload it
  through the shared gaze file, so a running game follows them at once. The manager keeps
  the values itself and rewrites the file at startup, as `/dev/shm` is emptied
  by a reboot.
- **Gaze bridge** – starts and stops `openxr-gaze-bridge`, shows its output and
  whether gaze is arriving in the shared file.
- **Gaze from SteamVR** – with SteamVR as the runtime (Steam Link and the
  like), the manager can read the eye-tracked foveation center of each eye
  from SteamVR itself and write the shared gaze file, with no bridge. Choose
  "SteamVR" as the gaze source on the gaze page, and turn on the sharing of
  eye tracking with other apps in SteamVR. With the idle rate on it also
  reads how far the eyes are open, where the headset's driver tells, and
  gives no gaze while both are shut, so the game goes to the outer rate for
  one who sleeps.
- **SteamVR dashboard panel** – the same live settings as a tab of the SteamVR
  dashboard, worked with SteamVR's laser: those of VRS, or those of the quad
  views while they are the way chosen. Two keys at its top change the way.
  The manager connects when SteamVR is up and never starts it.
- **Launch options** – the line for VRChat's launch options, to copy.
- **Quad views (experimental)** – the DFR settings page chooses between VRS
  and drawing in quad views. The launch options made with quad views chosen
  turn both ways on, so a game started with them changes over as it runs,
  from the window or the dashboard panel; a game started with the options of
  VRS has to be restarted with the new ones. Quad views need the
  "VRS + Quad View" patch in the Proton; the manager says so when no
  patched Proton holds it. With quad views
  chosen, the page sets the resolution of the two views, the size of the
  sharp one and the image of the game they are used for, written to
  `/dev/shm/vrchat_qvfr_control`, which a running game reads again within a
  second. The size of the game's image is taken from SteamVR while it is up,
  and follows the resolution set there; turned off, it is typed by hand (as
  it is with a runtime other than SteamVR). See [quad views](../docs/qvfr.md).

Closing the window leaves the manager in the notification area, so the bridge
and the dashboard panel keep running.

## Build and run

```bash
cd manager
go run .                       # or: CGO_ENABLED=0 go build -o dfr-manager .
go run . -overlay-preview      # also show the dashboard panel in a desktop window
go run . -gaze-probe           # print what SteamVR gives as gaze for 3 seconds (wear the headset)
go test ./...
```

`go build` alone gives a manager with no DLLs built in, which patches only
from a folder or `.zip` chosen by hand. To build them in, build both DXVKs
first and then the manager with the script, which strips and packs the DLLs
(about 6 MB a build) into `pkg/dxvkembed/payload/` and writes
`dist/manager/dfr-manager`:

```bash
scripts/build-dxvk.sh && scripts/build-dxvk.sh --qvfr
scripts/build-manager.sh
```

On Arch Linux the same manager is made into a package, from the working tree
and the DLLs in `dist/dxvk` and `dist/dxvk-qvfr`:

```bash
cd packaging/arch && makepkg -si
```

It installs the command `dfr-manager` with an entry in the application menu.
Built by hand its version is the one kept in the PKGBUILD (`0.0.0-1`);
releases carry the package with the release's version. The gaze bridge is
not in it.

Run from a checkout, it picks up `dist/dxvk` and `dist/gaze/openxr-gaze-bridge`
as where choosing DLLs by hand starts and as the bridge once they are built. Settings are
kept in `~/.config/DFR-Manager/settings.json`.

Screenshots of every page are written by the tests with
`GUI_SNAPSHOT_DIR=<dir> go test ./internal/...`.

## Layout

| Path | Contents |
|---|---|
| `internal/app` | Wiring: settings, gaze watcher, bridge, window, tray, SteamVR host |
| `internal/gui` | The window's pages |
| `internal/overlay` | The dashboard panel and its SteamVR session loop |
| `pkg/proton` | Proton discovery, patched-DXVK detection, patch, restore and copy |
| `pkg/dxvkembed` | The patched DLLs built into the manager |
| `pkg/dfrconfig` | The live settings file and the launch options |
| `pkg/qvfrconfig` | The control file of the experimental quad-view build |
| `pkg/gazeshm` | Reader of the shared gaze file (`shared/gaze_shm.h`) |
| `pkg/bridge` | Runs `openxr-gaze-bridge` |
| `pkg/openvr` | OpenVR wrapper over `github.com/SayukiDev/openvr-go` |

## Status

Built and covered by automated tests (Proton patch/restore/copy on a made-up
tree, the settings file, every page, the panel's keys). The dashboard panel and
gaze from SteamVR have been used on SteamVR for Linux with Steam Link and a
Pico 4 Pro or a Galaxy XR. Shut eyes as no gaze has not been checked in a
headset yet. The administrator (`pkexec`) path still needs a live check.

The patched DXVK does nothing without `DXVK_GAZE_VRS=1`. Put the generated
launch options on the game, or, for a Proton kept for this purpose, a
`user_settings.py` in its folder:

```python
user_settings = {
    "DXVK_GAZE_VRS": "1",
    "DXVK_GAZE_FMT": "97",
}
```

## License

The manager links `github.com/SayukiDev/openvr-go`, which is AGPL-3.0-only, so
the manager as a whole is distributed under AGPL-3.0-only. The rest of the
repository keeps the licenses in the top-level `LICENSE`.

A manager built with `scripts/build-manager.sh` also carries builds of
[DXVK](https://github.com/doitsujin/dxvk) (zlib license) with this
repository's patches applied; the sources are `patches/` and the commits in
`versions.env`.
