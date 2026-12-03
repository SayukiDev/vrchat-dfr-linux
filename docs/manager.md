# DFR Manager architecture

The manager is a convenience around the pieces described in
[architecture](architecture.md). It adds no new path for gaze: the bridge still
writes the shared gaze file and DXVK still reads it. What the manager owns is
the **live settings file**, the **install state of Proton** and the lifetime of
the **bridge process**.

    DFR Manager
      |-- pkg/proton     --> <Proton>/files/lib/wine/dxvk/x86_64-windows/{d3d11,dxgi}.dll
      |-- pkg/dfrconfig  --> /dev/shm/vrchat_dfr_config   (read by DXVK every 500 ms)
      |-- pkg/bridge     --> openxr-gaze-bridge (child process)
      |-- pkg/gazeshm    <-- /dev/shm/vrchat_dfr_gaze     (read only, to show status)
      `-- internal/overlay --> SteamVR dashboard tab

## Install

`pkg/proton` lists Proton installs from Steam's `compatibilitytools.d` (native
and Flatpak), every library in `libraryfolders.vdf`, and
`/usr/share/steam/compatibilitytools.d`. A folder counts when it holds DXVK's
64-bit DLLs in one of the known layouts.

A DXVK is recognised as patched by the `GazeVRS: ` log prefix inside
`d3d11.dll`, so the state is read from the Proton itself and survives the
manager's settings being lost. "Current" additionally compares SHA-256 with the
chosen source DLLs.

Installing copies Proton's own DLLs to `.dfr-backup/` beside them, then
replaces both files by rename. The copy is skipped when the Proton already
holds a patched build, so updating never overwrites the originals with patched
files. After a Proton update the DLLs are stock again while `.dfr-backup/` is
stale: restoring then only drops the copies, and the next install keeps the
new originals.

The source must itself carry the marker, and the target must end in a known
DXVK layout and hold both DLLs; both are checked again inside the operation.
For a Proton the user cannot write to, the manager runs its own executable
through `pkexec` with `-dxvk-helper install SRC TARGET` or `restore TARGET`.
That mode does one operation and exits before any window or SteamVR code.
Package-managed Protons are overwritten by their next update.

## Live settings

The manager keeps the settings in `~/.config/DFR-Manager/settings.json` and
writes the DXVK file from them at startup and on every change, by rename, so
DXVK never reads half a file. `/dev/shm` is emptied by a reboot; the JSON is
what lasts. Values are normalised first (areas ordered and in range, a known
rate code). `DXVK_GAZE_FRAME=1` means "default thickness" to DXVK, so a
one-pixel frame is written as two.

Settings read once by DXVK at startup (`VRS`, `FMT`, non-default file paths)
go in the generated launch options instead. If the manager is not running,
DXVK simply keeps the values of the file, or of the launch options when there
is none.

## Gaze status and bridge

The gaze file is polled five times a second and only looked at. The status is
"tracking" when the packet is valid, "waiting" when a writer is alive without
valid gaze, and "stopped" when the sequence has not moved for a second. A file
left by an earlier bridge is not taken as alive on first sight.

The bridge is a child process started with `--file`, `--distance` and
`--verbose` as configured. Stopping, and quitting the manager, send SIGTERM so
the bridge marks its output invalid; DXVK then renders at full rate. A bridge
started elsewhere shows as gaze arriving while the manager's own is stopped.

## SteamVR dashboard panel

The panel is a dashboard overlay (`CreateDashboardOverlay`), not a world-space
one: SteamVR places it, shows it only with the dashboard open and points its
own laser at it, so it never takes the controllers from the game. The manager
checks that SteamVR is up before connecting as an overlay application and
never starts it; failures back off (3 s, 10 s, 30 s).

The view is the same toolkit as the window, drawn off screen at 800x450 units
and 1.5 pixels per unit, and uploaded as a shared GL texture (raw pixels as a
fallback) only when its bytes changed. Laser events arrive as mouse events in
GL space, with Y from the bottom, and are flipped for the view. A change made
there is handed to the main thread, saved, written to the settings file and
shown in the window. Seed color and dark/light follow the window.

`go run . -overlay-preview` opens the same view in a desktop window.

## Validation

`go test ./...` in `manager/` covers install, update, restore, a Proton update
in between, refusals (unpatched source, foreign target, missing backup), zip
sources, the settings file round trip and launch options, every page of the
window and the panel's keys. `GUI_SNAPSHOT_DIR=<dir>` writes a PNG per page.

Not yet checked on hardware: the dashboard session in a headset (including
the Y direction of laser events) and the `pkexec` path.
