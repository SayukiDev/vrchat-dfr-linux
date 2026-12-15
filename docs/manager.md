# DFR Manager architecture

The manager is a convenience around the pieces described in
[architecture](architecture.md). By default it adds no new path for gaze: the
bridge writes the shared gaze file and DXVK reads it. Optionally the manager
writes that file itself from SteamVR (see below). What the manager owns is
the **live settings file**, the **install state of Proton** and the lifetime of
the **bridge process**.

    DFR Manager
      |-- pkg/proton     --> <Proton>/files/lib/wine/dxvk/x86_64-windows/{d3d11,dxgi}.dll
      |-- pkg/qvfrconfig --> /dev/shm/vrchat_qvfr_control (quad-view build only; DXVK reads
      |                                                    it again every quarter second)
      |-- pkg/dfrconfig  --> /dev/shm/vrchat_dfr_config   (reloaded by DXVK when the settings
      |                                                    revision in the gaze file moves)
      |-- pkg/bridge     --> openxr-gaze-bridge (child process)
      |-- pkg/gazeshm    <-- /dev/shm/vrchat_dfr_gaze     (read to show status;
      |                                                    written with SteamVR as the source)
      `-- internal/overlay --> SteamVR dashboard tab

## Patch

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

### Where the DLLs come from

The patches are built into the manager (`pkg/dxvkembed`, a `go:embed` of
`payload/<id>/`: both DLLs packed with gzip, and `name`, what the window
calls the patch). The manager lists every folder there that holds both DLLs:
another patch is another folder, with nothing else to change. Which to apply
is not a setting. The button that patches a Proton, or copies and patches
it, opens the list, and the choice is made there, each time and for that
Proton.
`scripts/build-manager.sh` strips them, packs them with gzip and puts them
there before building; they are not kept in git, and a plain `go build` gives
a manager that holds none and says so. On use they are unpacked once under the
cache folder, to a folder named after a hash of what it holds, so a newer
manager never patches with an older one's DLLs. That folder is the source
given to the operations above, the `pkexec` helper included.

The same list ends with a folder or a `.zip` chosen by hand, taken as
whichever patch it is; `dll_source` only remembers where the choosing starts
next time. A Proton's card names the built-in patch it holds by comparing
hashes with each, and calls anything else another build.

### Copy and patch

`Install.Clone` copies a Proton to the user's `compatibilitytools.d` as
`<name>-DFR` and patches the copy, for those who keep a Proton for this and
leave the one other games use alone. A system Proton is patched this way
without `pkexec`. The copy is made with `cp -a --reflink=auto` under a hidden
name, given a `compatibilitytool.vdf` of its own name (a copy keeping its
source's would be listed by Steam as the source; Valve's Protons have none),
patched, and only then renamed into place, so Steam never sees half of one. A
source that is patched already has its originals restored in the copy first,
so the copy's `.dfr-backup/` holds Proton's own DLLs. A name that exists is
refused. Steam lists the copy after it is started again.

## The two builds

There are two builds of the patched DXVK: the VRS one, and the experimental
one that can also draw in [quad views](qvfr.md). Both hold the `GazeVRS: `
marker; the second holds `QVFR rendering enabled` as well, in a log message
of its own, and that is how one is told from the other, in a Proton and in
the folder or archive given as the source.

Which way the game draws is chosen on the DFR settings page, or with the two
keys at the top of the SteamVR dashboard panel, and kept as a setting
(`variant`). Each way is turned on by a variable DXVK reads once at startup
(`DXVK_GAZE_VRS=1`, `DXVK_QVFR=1`), so a game changes over as it runs only if
it was started with both, which the launch options made with quad views
chosen do. The files the game reads then say which way draws: with VRS
chosen the quad views' control file says `enabled=off`, and with quad views
chosen the VRS settings file has the full-rate area take in the whole image,
with the frame, the dot and the idle rate off, so no shading rate is lowered.
The settings kept are not touched by this. A game started with the options
of VRS alone has no quad views to change over to: there the choice of quad
views only leaves VRS resting until the game is started again with the new
options. The patch
does not follow this choice: there may be more patches than ways of drawing.
With quad views chosen and Protons patched but none with a patch that can
draw them, both pages say so. Patching over another patch replaces it: the
originals kept in `.dfr-backup/` are Proton's own, whichever patch went over
them.

The launch options follow the choice: those of VRS, and for quad views the
same with `DXVK_QVFR=1` (and `DXVK_QVFR_CONTROL_FILE` for a control file
elsewhere) added. `DXVK_QVFR=1` is left out of the options of VRS because it
has a cost of its own: DXVK's shader cache is not used with it.

The manager writes the quad views' control file from
the settings, at startup and on every change, by rename, whichever way is
chosen. DXVK takes that file
whole or not at all and falls back to its own default for a key left out, so
all the keys the manager owns are written every time, normalised first: a
value out of range would have DXVK refuse the rest too. Nothing tells DXVK to
read it; it does every quarter second. While quad views are chosen the
SteamVR dashboard panel shows their settings in place of those of VRS: the
resolution of the two views, the size of the sharp one, the views on and
off, the fade, and the two debug displays. The size of the game's image and
its anti-aliasing are set once and stay in the window; what the panel
changes is merged into the settings, so a size taken from SteamVR meanwhile
is not put back.

The size of the game's image is one of them, and with `qvfr_auto_size` (on
unless turned off) it is not typed: the SteamVR session asks
`IVRSystem::GetRecommendedRenderTargetSize` once a second and puts the
answer in the state, and the app makes it the size of the settings when it
differs, window open or not. The session, otherwise only there for the
panel or for gaze from SteamVR, is kept for this too while quad views are
chosen. It is the size SteamVR recommends: a game that draws at another has
the setting turned off and the size typed. Without SteamVR the last size
stays.

## Live settings

The manager keeps the settings in `~/.config/DFR-Manager/settings.json` and
writes the DXVK file from them at startup and on every change, by rename, so
DXVK never reads half a file. It then stores a new settings revision in the
shared gaze file (word 9, without taking the writer's lock), which is what
makes DXVK reload the settings; the gaze file is made, empty of gaze, if no
writer has made it yet. `/dev/shm` is emptied by a reboot; the JSON is what
lasts. Values are normalised first (areas ordered and in range, a known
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

## Gaze from SteamVR

With the gaze source set to "SteamVR", the manager takes the bridge's place as
the writer of the gaze file. This is for SteamVR as the runtime (for example
Steam Link with an eye-tracking headset); xrizer does not implement the call,
and without SteamVR running there is no session and nothing is written.

In its OpenVR session the manager calls
`IVRSystem::GetEyeTrackedFoveationCenter` every 4 ms. The left and right
centers come in normalized device coordinates and are mapped to the file's
image coordinates as `u = (x + 1) / 2`, `v = (1 - y) / 2`, held at the edges.
No projection or fixation distance is involved, unlike the bridge. When the
call reports no gaze (no eye tracking, or its sharing turned off in SteamVR)
an invalid packet is still written as a heartbeat, and DXVK renders at full
rate.

With the idle rate turned on, shut eyes also count as no gaze. Every 100 ms
the manager reads `VREyeTrackingData_t::flEyeOpenness` (OpenVR 2.18.4) through
an `eyetracking` action of `IVRInput` bound to `/user/head/eyetracking`; its
action manifest is written to the `input` folder of the manager's cache. Once
both eyes have been under 0.2 for 500 ms, longer than a blink, invalid packets
are written until one opens, and DXVK goes to the idle rate after its own
delay. A headset or driver that does not report openness changes nothing.

The file format, flags and exclusive `flock` are the bridge's, so the two can
never write at once: choosing SteamVR stops the manager's bridge, and a bridge
started elsewhere shows as an error until it lets the file go. The session is
kept for gaze even with the dashboard panel turned off.

## SteamVR dashboard panel

The panel is a dashboard overlay (`CreateDashboardOverlay`), not a world-space
one: SteamVR places it, shows it only with the dashboard open and points its
own laser at it, so it never takes the controllers from the game. The manager
checks that SteamVR is up before connecting as an overlay application and
never starts it; failures back off (3 s, 10 s, 30 s).

SteamVR makes an overlay one meter wide unless told otherwise, which is small
at the dashboard's distance: the width is a setting (2.5 m by default, 1 to
5 m) and follows the slider while the dashboard is open.

The view is the same toolkit as the window, drawn off screen at 800x450 units
and 2 pixels per unit, and uploaded as a shared GL texture (raw pixels as a
fallback) only when its bytes changed. Laser events arrive as mouse events in
GL space, with Y from the bottom, and are flipped for the view. A change made
there is handed to the main thread, saved, written to the settings file and
shown in the window. Seed color and dark/light follow the window.

`go run . -overlay-preview` opens the same view in a desktop window.

## Validation

`go test ./...` in `manager/` covers patch, update, restore, copy and patch,
unpacking the built-in DLLs, a Proton update in between, refusals (unpatched source, foreign target, missing backup), zip
sources, telling the two builds apart and changing one for the other, the
settings file round trip and launch options, the quad views' control file,
every page of the window, the panel's keys, the gaze file writer against the reader and the
mapping of foveation centers. `GUI_SNAPSHOT_DIR=<dir>` writes a PNG per page.

The dashboard panel and gaze from SteamVR have been used on SteamVR for Linux
with Steam Link and a Pico 4 Pro or a Galaxy XR. The call gives no gaze while the headset is
in standby; `dfr-manager -gaze-probe` prints what it gives for three seconds.
Not yet checked: the `pkexec` path.
