# Upstream provenance

The current gaze source is a standalone OpenXR headless bridge. No custom
WiVRn export patch or xrizer modification is required. The WiVRn pin below is
retained only for the historical server build scripts.

## WiVRn

Repository: https://github.com/WiVRn/WiVRn

This project is pinned to the **same WiVRn release used by the current headset client**:

```text
release: v26.9
commit:  bbc6e4cc36c355fa6180980abd231673dc15115d
```

As of October 4, 2026, GitHub lists `v26.9` as the latest WiVRn release, and that tag points to the `bbc6e4c` commit used by this experiment.

**Important:** WiVRn requires the VR client and PC server to use the same version. This repository therefore refuses to build the WiVRn side from a different commit.

The WiVRn build in this repository is **PC/server-only**. `WIVRN_BUILD_CLIENT=OFF` is intentional: users should use the official matching headset client rather than being asked to build the Android app. WiVRn's own build system supports a server-only configuration.

The local working checkout also contained a `changes.patch` alongside the edited `server/compositor/foveation.cpp`; the repository's WiVRn patch is the same existing change supplied for this project.

## DXVK

Repository: https://github.com/doitsujin/dxvk

The patch targets `0cfe0898289fb11e3d8d0e1c62cd344b825b7d57`, recorded in
`versions.env`, matching the upstream base of the canonical `dfr` branch.
A clean application to that revision and the 64-bit Windows build have been
verified locally. The original VRS patch has been updated to
read the versioned OpenXR bridge protocol instead of WiVRn's export format.

The patch also includes the VRS tile-capacity fix from local DXVK commit
`1e25cb242d23be9f5455dca11d8a0761d1c6daab`. Attachment capacity scales with
the GPU's texel size to cover at least 8192 pixels per axis, subject to the
device's image-size limit. Image allocation, aligned upload-buffer allocation
and pass bounds checks use the same capacity, which is logged at startup.

The patch also ports double-buffered uploads and matching DOT latency from
canonical DXVK commit `985e429f25ca8c4ac70927f119df66f90e567178`.
`DXVK_COMMIT` is the matching upstream
patch-application base; the patched source matches the canonical gaze revision.

The VRS attachment and upload buffer now use two slots. Rendering keeps the
completed front image while an upload is pending in the back slot. GPU command
list completion is polled without waiting; a retired front slot is reused only
after all its recorded reads finish. The upload-to-attachment barrier is emitted
when publishing a completed image, before recording the next upload. Startup or
an incompatible render-target change uses full-rate rendering until a matching
image is ready. Updates may therefore lag by multiple frames when the GPU queue
is backed up; this is not a fixed one-frame delay. CPU tile generation and GPU
transfer work still occur, so live VRChat FPS improvement remains unmeasured.

`DXVK_GAZE_DOT=1` uses the gaze coordinates saved with the displayed attachment,
including upload latency and tile-granularity caching. The existing SBS-only DOT
and `DXVK_GAZE_FAKE=grid` overlay behavior is retained. Slot lifetime is tracked
by command lists, including teardown and partially failed resource allocation.

Canonical DXVK commit `54010d54d3a41e0b23bdf08ba6e6dfd7a3683844`
(`DXVK_GAZE_COMMIT`) moves gaze file mapping, freshness checks, transforms,
fake gaze and tile-map generation onto `dxvk-gaze-map`. The worker polls every
4 ms after receiving a candidate render-target description, computes outside
the mailbox lock, and retains only the latest queued request and completed
result. The render thread uses a try-lock and swaps CPU map ownership without
allocating or freeing tile arrays. It never waits for map generation. Fixed
or tile-quantized unchanged gaze skips regeneration. Invalid gaze is published
to the render thread to disable VRS, including after a bridge heartbeat stalls.

CPU logic lives in `dxvk_gaze_source.*` and `dxvk_gaze_map.h`. The worker is
hidden behind a private implementation in `dxvk_gaze_vrs.cpp`; its header has
no source or map-worker dependency. Vulkan allocation, pass compatibility,
upload command recording and double-buffer publication remain on `dxvk-cs`.
DOT coordinates travel with each generated map and GPU slot. The worker joins
before its source mapping is closed during destruction. Unit tests cover map
contents, source transforms, request replacement, try-lock contention,
independent polling, invalidation/recovery, failure and worker shutdown.

Canonical gaze behaviour ends at `DXVK_GAZE_COMMIT`. Two changes made in this
repository come after it and are not in the canonical branch: the seam outline
(`DXVK_GAZE_FRAME`) and the live settings file (`DXVK_GAZE_CONFIG`,
`dxvk_gaze_config.h`), reloaded on the settings revision in word 9 of the
shared gaze file. The patch is regenerated from `.work/dxvk` with
`git add -N src/dxvk/dxvk_gaze_*` followed by `git diff`.

The working DXVK build configuration was:

```text
-Dbuildtype=release -Denable_d3d8=false -Denable_d3d9=false -Denable_d3d10=false --cross-file=build-win64.txt
```

The patch contains the parent blob hashes for the modified DXVK files.

## DXVK, experimental quad-view build

Repository: https://github.com/ReinaS-64892/dxvk (branch `qv-dfr`)

`patches/dxvk-qvfr.patch` ports that branch at
`2b7d9cdcd9cea2f8650ba8f0592753302c634a5d` (`DXVK_QVFR_COMMIT`). The branch
stands on upstream DXVK `cf0a0d90f8965147741ad17dcd0b263817572ab3`
(`DXVK_QVFR_BASE_COMMIT`), 25 commits past `DXVK_COMMIT`, and does not apply
to the older revision; it is not built on the `dfr` branch either. The
quad-view build is therefore made from that newer revision, with
`patches/dxvk-gaze-vrs.patch` applied first (it applies there unchanged) and
`patches/dxvk-qvfr.patch` over it. The second patch is made against the tree
the first leaves and does not apply alone. The VRS build stays on
`DXVK_COMMIT`.

Both patches applying in that order to a clean checkout, the 64-bit Windows
build, and the branch's 13 C++ unit tests (with ASan and UBSan) have been
verified locally. Nothing of it has been run in a headset from this
repository, and the gaze VRS has not been run on the newer revision.

Changes made here that are not in the branch:

- The build no longer writes the folder of its source tree into the DLL
  (`QVFR_CONTROL_FILE` in `meson.build` and `buildenv.h.in`, and the include
  paths added for it). The control file defaults to
  `Z:\dev\shm\vrchat_qvfr_control`, and the default log folder beside the
  control file is gone: `DXVK_LOG_PATH` decides, as in any DXVK.
- The gaze VRS attachment is skipped while DXVK draws for the quad views
  (`m_qvfrBusy`, or a pass on their atlas). The atlas of one eye is about
  twice as wide as high with some settings, which the VRS patch takes for
  the two eyes side by side.
- `dxvk_context.cpp` includes both `dxvk_gaze_dot.h` and `dxvk_qvfr.h`, the
  one line where the two changes meet.
- `README.qvfr.md` and `tests/test_qvfr_control.py` are left out: both need
  scripts kept outside the branch. [docs/qvfr.md](docs/qvfr.md) says what
  the first did, for this repository.

The patch is regenerated from a checkout of `DXVK_QVFR_BASE_COMMIT` with the
gaze patch committed and the quad-view changes on top, by
`git add -N src tests tools` followed by `git diff HEAD`.

## DFR Manager

`manager/` is a Go module of its own. Its dependencies are pinned in
`manager/go.mod`:

| Module | Use | License |
|---|---|---|
| `github.com/egoist/mygo` | Windows, tray, dialogs and the immediate-mode UI | see the module |
| `github.com/harukizmoe/mayu` | Material Design 3 components and themes | see the module |
| `github.com/SayukiDev/openvr-go` | OpenVR bindings (no cgo, through purego) | AGPL-3.0-only |
| `github.com/ebitengine/purego` | Calls into `openvr_api` and GL without cgo | Apache-2.0 |

`manager/pkg/openvr`, `manager/internal/gui/{widgets,controls,icons}.go` and
`manager/internal/overlay/{corners,seed}.go` started from the author's shared
MyGo/OpenVR templates; the dashboard overlay calls (`CreateDashboard`,
`SetMouseInput`, `Visible`, `Buzz`) were added here. Because of openvr-go the
manager binary is AGPL-3.0-only.
