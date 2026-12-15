# WiVRn / SteamVR + DXVK Gaze-Driven VRS

English | [日本語](README.ja.md)

Experimental gaze-driven variable rate shading for VRChat on Linux, over WiVRn
or SteamVR (also works for any DXVK application).
Tested on Arch with a Pico 4 Pro and a Galaxy XR.

Patched DXVK reads per-eye gaze centers from shared memory
(`/dev/shm/vrchat_dfr_gaze`) and builds a Vulkan fragment-shading-rate
attachment around the gaze point. Gaze gets there by one of two routes:

| Runtime | Gaze writer | How it reads gaze |
|---|---|---|
| WiVRn / Monado (with xrizer) | `openxr-gaze-bridge`, a separate native process | Standard OpenXR: `XR_EXT_eye_gaze_interaction` with `XR_MND_headless` |
| SteamVR (e.g. Steam Link) | [DFR Manager](#manager-gui) | OpenVR: `IVRSystem::GetEyeTrackedFoveationCenter` |

WiVRn's gaze-export patch and changes to xrizer are not required.

The original WiVRn-export transport was tested on the hardware above. The
OpenXR bridge has build and automated test coverage; live HMD / VRChat
validation is still pending. The SteamVR route has been used with VRChat on
SteamVR for Linux through Steam Link with a Pico 4 Pro and a Galaxy XR, and on
nothing else.

VRChat issues several passes of similar size, so VRS has to be restricted
to the RGBA16F scene pass (`fmt=97`) with a Y flip - otherwise you get
multiple foveation spots. These are the tested values, not universal
requirements.

> [!WARNING]
> Experimental, use at your own risk. This is an unofficial modification, not endorsed by or affiliated with VRChat, WiVRn or DXVK. It replaces `d3d11.dll` and `dxgi.dll` in your Proton install, and VRChat's rules or anti-cheat may treat modified clients differently. I haven't verified how. Tested only on an RTX 3060 Ti with a Pico 4 Pro.  
> I also recommend against using MSAA/Anti-Aliasing in VRChat with this, as increasing the MSAA sample count can limit the maximum VRS coarse rate available on some GPUs. For better image quality, use a higher render resolution instead.

## Install

**DXVK** - replaces `d3d11.dll` and `dxgi.dll` in a Proton install:  
**! Replaces files in your Proton install (originals are backed up to `.backup/`).**

    ./scripts/install-dxvk.sh --dxvk-from ./dxvk-gaze-vrs.zip "/path/to/Proton"  


Omit `--dxvk-from` to use a local build from `dist/dxvk`. The installer
backs up the originals to `.backup/` and only touches those two files. A
Proton update overwrites them - reinstall afterward.

**Gaze bridge** — build and run on the Linux host:

```bash
# Arch dependencies: base-devel git meson ninja mingw-w64-gcc glslang openxr
bash scripts/setup-dev.sh
bash scripts/build-dxvk.sh

# Connect the HMD to your normal WiVRn server, with eye tracking enabled.
./dist/gaze/openxr-gaze-bridge --verbose
```

Keep the bridge running while playing. It reconnects to OpenXR every 2 seconds
when the runtime or HMD is unavailable. Ctrl-C stops it. A matching WiVRn
server/headset client is still required, but the server does not need the
custom gaze-export patch. If needed, set `XR_RUNTIME_JSON` to your WiVRn
OpenXR runtime manifest for the bridge process.

The bridge polls at 250 Hz. OpenXR provides one combined gaze ray; each eye's
pose and FOV are used to project it independently. The default assumes infinite
fixation distance. `--distance 1` instead assumes a fixation point 1 metre along
the ray; this is an approximation, not measured convergence. Use `--help` for
the polling rate, sample-age limit, output path and timed diagnostic options.

## Manager (GUI)

[`manager/`](manager/README.md) is a desktop app that does the steps above and
below from a window: it finds your Proton installs and patches them with the
patched DXVK built into it (or a copy of one, leaving the original alone), runs the gaze bridge or reads gaze from SteamVR itself, changes
the VRS settings while the game runs, and adds a settings panel to the SteamVR
dashboard.

    cd manager && go run .

Releases also carry it prebuilt as `dfr-manager-linux-x86_64.zip`. It needs
`pkexec` (polkit) only to change a Proton owned by root, and a tray
(`libayatana-appindicator`) to keep running with its window closed. See
[the manager's architecture](docs/manager.md) for how it fits in.

## Experimental: quad views

A second build of the patched DXVK, `dxvk-gaze-vrs-qvfr.zip` or
`dist/dxvk-qvfr`, can also draw each eye as a small whole image and a sharp
one around the gaze (quad views), from the `qv-dfr` branch of
[ReinaS-64892/dxvk](https://github.com/ReinaS-64892/dxvk/tree/qv-dfr). It is
off unless `DXVK_QVFR=1` is set, was measured slower than normal drawing by
its author, and has not been tried in a headset from this repository. The VRS
build above is the one to use; see [quad views](docs/qvfr.md) to try the
other. The manager holds both and has the settings of either.

## SteamVR (Steam Link)

With SteamVR as the runtime there is no bridge to run: the manager reads the
eye-tracked foveation center of each eye from SteamVR and writes the gaze file
itself.

1. Install the patched DXVK in the Proton that runs VRChat (the manager's
   *Patch* page, or `scripts/install-dxvk.sh`).
2. In SteamVR's Steam Link settings, turn on sharing eye tracking data with
   other apps on the PC. It is off by default.
3. In the manager, open the gaze page and choose **SteamVR** as the gaze
   source. Keep the manager running while you play; closing its window leaves
   it in the tray.
4. Give VRChat the launch options from the manager's *Patch* page (at least
   `DXVK_GAZE_VRS=1 DXVK_GAZE_FMT=97`), then start it.

`dfr-manager -gaze-probe` prints what SteamVR gives as gaze for three seconds,
to check the headset side without starting the game.

Things to know about this route:

- **The manager is the gaze writer.** If it is not running, or SteamVR is not
  up, nothing writes gaze and the game renders at full rate. It connects when
  SteamVR starts and never starts SteamVR itself.
- **No gaze off the head.** SteamVR reports no gaze while the headset is in
  standby, or when the sharing above is off. DXVK then renders at full rate,
  so neither VRS nor the debug frame shows: check gaze first when "nothing
  happens".
- **Shut eyes count as no gaze, with the idle rate on.** With
  `DXVK_GAZE_IDLE=1` the manager also reads how far the eyes are open, and
  once both have been shut for longer than a blink it stops giving gaze, so
  the whole image goes to the outer rate while you sleep. Opening an eye
  brings the areas back. This needs a headset whose driver reports eye
  openness to SteamVR (SteamVR with OpenVR 2.18.4 or later); without it
  nothing changes. Not yet checked in a headset.
- **VRS is off unless asked for.** The patched DXVK does nothing without
  `DXVK_GAZE_VRS=1`. Launch options are per game; for a Proton kept for this
  purpose a `user_settings.py` in its folder sets it for every game run with
  that Proton (see the [manager README](manager/README.md)).
- **One writer per gaze file.** The manager and `openxr-gaze-bridge` take the
  same exclusive lock. Stop a bridge started elsewhere before choosing
  SteamVR; the manager shows an error while the file is held.
- **SteamVR only.** xrizer and OpenComposite do not implement the call, so on
  WiVRn / Monado use the bridge. Which headsets SteamVR answers for is up to
  SteamVR and its driver; only Steam Link with a Pico 4 Pro and a Galaxy XR
  was tried.
- **It is SteamVR's foveation center, not a gaze ray.** The value is what
  SteamVR computes per eye, in normalized device coordinates; the bridge's
  `--distance` and projection do not apply. `DXVK_GAZE_FLIP_Y=1` was still
  the working value for VRChat. If the sharp area is off from where you look, turn on
  the gaze dot and adjust the gaze corrections live.
- **Timing is not measured.** Gaze is read every 4 ms and DXVK takes the
  newest value each frame; the delay added on top of Steam Link's own eye
  tracking latency has not been measured.
- **A Proton update undoes the install.** Steam replaces `d3d11.dll` and
  `dxgi.dll` when it updates a Proton it manages, and package managers do the
  same for theirs. A copy of Proton in `compatibilitytools.d` under its own
  name is not touched by either.

## Run VRChat

    DXVK_GAZE_VRS=1 DXVK_GAZE_FMT=97 DXVK_GAZE_FLIP_Y=1 DXVK_GAZE_FULL_AREA=45 DXVK_GAZE_MID_AREA=65 DXVK_GAZE_COARSE=auto

Add `DXVK_GAZE_DEBUG=1 DXVK_GAZE_DOT=1` to draw the gaze dots, and
`DXVK_GAZE_FRAME=1` to outline the shading-rate areas. See
[`config/vrchat.env`](config/vrchat.env).

Verify the shared-memory file exists while a session is up:

    ls -l /dev/shm/vrchat_dfr_gaze

The shared format is versioned and incompatible with the old `wivrn_gaze`
export. DXVK disables gaze VRS for invalid data or a heartbeat stopped for
100 ms. It waits for a sequence change before accepting a newly mapped file.
After a stale mapping is closed, reopening may take up to 2 seconds.

If Steam's container has a different `/dev/shm`, choose a directory visible
both to the host and Proton, for example a directory under your home:

```bash
mkdir -p "$HOME/.cache/vrchat-dfr"
./dist/gaze/openxr-gaze-bridge --file "$HOME/.cache/vrchat-dfr/gaze" --verbose
```

Set `DXVK_GAZE_FILE` to the corresponding **Wine path** in VRChat's launch
options, for example `'Z:\home\reina\.cache\vrchat-dfr\gaze'`. Both processes
must see the same file. The bridge preserves its inode across restarts; do not
remove or truncate it while a reader is running.

## Env vars

| Variable | Purpose |
|---|---|
| `DXVK_GAZE_VRS=1` | Enable gaze VRS |
| `DXVK_GAZE_FMT=97` | Restrict to the RGBA16F scene pass |
| `DXVK_GAZE_FLIP_Y=1` | Flip scene-pass Y |
| `DXVK_GAZE_FULL_AREA` | Percent of the eye image that renders at full rate |
| `DXVK_GAZE_MID_AREA` | Percent rendered at full or 2×2; beyond it uses `COARSE` |
| `DXVK_GAZE_R1` / `R2` | Inner / outer radius of the sharp region |
| `DXVK_GAZE_COARSE` | Outer shading-rate code (`auto` = Highest available for your system), you may also enter an int |
| `DXVK_GAZE_DEBUG=1` | Pass/gaze diagnostics |
| `DXVK_GAZE_DOT=1` | Draw dots at the gaze position used by the displayed VRS image, including upload latency (SBS only) |
| `DXVK_GAZE_FRAME=1` | Outline the seams between shading-rate areas: green around the full-rate area, orange around the 2×2 area. Follows the displayed VRS image tile by tile. A value above 1 sets the line thickness in pixels (default 3) |
| `DXVK_GAZE_SWAP_EYES=1` | Swap per-eye gaze data |
| `DXVK_GAZE_GAIN_Y` | Scale vertical gaze offset around center |
| `DXVK_GAZE_IDLE=1` | While a running gaze writer reports no gaze (headset off the head, tracking lost, or on the SteamVR route eyes shut), shade the whole image at the `COARSE` rate instead of at full rate. A writer that has stopped still means full rate |
| `DXVK_GAZE_IDLE_DELAY` | Seconds without gaze before `IDLE` takes effect (default 2), so a blink does not coarsen the image. Gaze coming back restores the areas at once |
| `DXVK_GAZE_FLIPX_L/R`, `FLIPY_L/R` | Force per-eye X/Y flip |
| `DXVK_GAZE_FAKE=x/y/circle/fixed/grid` | Synthetic gaze modes |
| `DXVK_GAZE_SIZE=WxH`, `SAMPLES` | Force size / sample count |
| `DXVK_GAZE_FILE` | Override the gaze file path |
| `DXVK_GAZE_CONFIG` | Override the live settings file path (see below) |

For a debug run with `PROTON_LOG=1`:

    grep -a "passes in last" -A8 ~/steam-438100.log | tail -24

### Changing settings while running

DXVK reloads a settings file while the game runs, so the areas, rates and
debug overlays can be tuned in the headset without restarting VRChat. The file
uses the same `NAME=value` lines as the launch options (one per line, `#` for
comments), so a copy of [`config/vrchat.env`](config/vrchat.env) works as is:

```bash
cp config/vrchat.env /dev/shm/vrchat_dfr_config
echo 'DXVK_GAZE_FULL_AREA=30' >> /dev/shm/vrchat_dfr_config   # later lines win
bash scripts/reload-gaze-config.sh                             # tell the game
```

The file is not polled. DXVK reads it once at start and again when the
*settings revision* in the shared gaze file changes, a word it already looks
at every frame. DFR Manager stores a new revision on every change;
`scripts/reload-gaze-config.sh` does the same after an edit by hand (pass the
gaze file's path if it is not the default).

The default path is `/dev/shm/vrchat_dfr_config` (Wine: `Z:\dev\shm\vrchat_dfr_config`);
set `DXVK_GAZE_CONFIG` to a Wine path to use another file, e.g. one that
survives a reboot. Values in the file override the launch options. A setting
that is missing from the file, or the whole file being removed, falls back to
the launch option.

Live settings: `FULL_AREA`, `MID_AREA`, `R1`, `R2`, `COARSE`, `FRAME`, `DOT`,
`DOT_RADIUS`, `FLIP_Y`, `SWAP_EYES`, `GAIN_Y`, `FLIPX_L/R`, `FLIPY_L/R`,
`IDLE` and `IDLE_DELAY`.
Everything else (`VRS`, `FMT`, `SAMPLES`, `SIZE`, `FAKE`, `DEBUG`, `FILE`) is
read once at startup and ignored in the file.

### Choosing the sharp area

`DXVK_GAZE_FULL_AREA` and `DXVK_GAZE_MID_AREA` are percentages of one eye's
image. Keep `MID_AREA` above `FULL_AREA`. `100` means the whole eye. The circle's area also counts any part that hangs outside the image, so above
~78% the full-resolution part inside the image is smaller than the percentage
(the corners stay coarse). `100` means the whole eye.

`DXVK_GAZE_R1` / `R2` still work (radius in units of the shorter eye
dimension) and are used only when the area variables are not set.

## Build

The DXVK revision is pinned in `versions.env`. `setup-dev.sh` clones it into
`.work/dxvk`, initializes submodules, applies the patch if needed, and builds
both the bridge and the OpenXR probe. It leaves an existing different DXVK HEAD
untouched and reports an error.

```bash
bash scripts/setup-dev.sh
bash scripts/build-dxvk.sh         # dist/dxvk/{d3d11,dxgi}.dll
bash scripts/build-openxr-bridge.sh # dist/gaze/openxr-gaze-bridge
bash scripts/test-gaze-bridge.sh    # projection, IPC, map worker and simulated OpenXR tests
```

`setup-dev.sh --qvfr` and `build-dxvk.sh --qvfr` make the experimental
[quad-view build](docs/qvfr.md) instead, from `.work/dxvk-qvfr` to
`dist/dxvk-qvfr`; the VRS build is not touched by them.

`DXVK_SOURCE_DIR`, `DXVK_OUTPUT_DIR` and `DXVK_BUILD_JOBS` override the DXVK
source path, output path and parallel job count (default 4). `CXX` and
`GAZE_OUTPUT_DIR` override the bridge compiler and output directory.

For extension enumeration without opening a session, use
`./build/openxr-gaze-probe`. Add `--seconds 15` to that probe to inspect raw
tracking state. For the new publisher, `./dist/gaze/openxr-gaze-bridge
--seconds 15 --verbose` exercises gaze-to-UV conversion and shared-memory output.
Both timed commands return 1 if no valid sample was observed.

The original `build-wivrn.sh`, `apply-wivrn.sh` and
`patches/wivrn-gaze-export.patch` are retained as historical tooling and are
not part of this build or the current data path.

See [architecture](docs/architecture.md) for the protocol and failure behavior,
[manager](docs/manager.md) for the GUI,
[quad views](docs/qvfr.md) for the experimental second build,
and [the investigation](docs/eye-tracking-investigation.md) for the alternative
OpenVR / existing-session route and its unresolved integration questions.

## Architecture

    Eye tracking                                 Eye tracking
          |                                            |
          v                                            v
    Unmodified WiVRn OpenXR runtime              SteamVR (Steam Link)
          |                                            |
          v                                            v
    openxr-gaze-bridge (Linux headless process)  DFR Manager (OpenVR overlay app)
          |                                            |
          +----------------------+---------------------+
                                 |  one writer at a time
          +----------------------+
          v
    /dev/shm/vrchat_dfr_gaze (versioned shared memory)
          |
          v
    DXVK (via Wine path)
          |      <-- live settings file, reloaded on the settings revision
          |          in the gaze file <-- DFR Manager (window / SteamVR dashboard)
          v
    VK_KHR_fragment_shading_rate
          |
          v
     VRChat scene pass

## Notes

- The DXVK patch now uses the OpenXR bridge protocol, which the manager's
  SteamVR route writes too. The WiVRn patch is retained for historical
  reference only.
- Everything here is experimental; `fmt=97` and `FLIP_Y=1` are just the
  values that worked for this test.
- Revisions: DXVK `0cfe0898`, WiVRn `v26.9` / `bbc6e4c` (see
  `versions.env`). The DXVK patch records its parent blob hashes, so the
  DXVK ref must match exactly. The quad-view build is made from DXVK
  `cf0a0d90` instead.

## Demo with overexadurated values and gaze dot enabled
[Google drive link](https://drive.google.com/file/d/1OabrqSbzjEp96AFs6StbJrUAcHWSyMiQ/view?usp=sharing)
