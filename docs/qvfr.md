# Experimental quad-view build

Beside the gaze-VRS build of DXVK, this repository can build a second one that
also draws in **quad views** (QVFR): each eye is drawn twice, once as a small
image of the whole eye and once as a sharp image of the part around the gaze,
and the two are put together into the image the game asked for. The work comes
from the `qv-dfr` branch of
[ReinaS-64892/dxvk](https://github.com/ReinaS-64892/dxvk/tree/qv-dfr); the
revision ported is `DXVK_QVFR_COMMIT` in `versions.env`.

It is an experiment, kept apart from the VRS build on purpose:

- It is **off unless asked for** (`DXVK_QVFR=1`), and the build still holds
  the whole of the gaze VRS.
- Its author measured it **slower** than normal drawing in the scenes tried
  (30 fps without, 25 fps with): the scene is drawn twice, and taking the
  images in and putting them together costs more than the smaller images
  save. Compare the frame rate with it on and off before keeping it on.
- It has been built and its unit tests run here. It has **not been tried in a
  headset** from this repository.
- Nothing of VRChat is changed, injected into or decompiled: it all happens
  inside DXVK.

## Building

The quad-view work needs a newer DXVK than the VRS patch is kept against, so
the build has a revision (`DXVK_QVFR_BASE_COMMIT`), a source tree and an
output of its own. The VRS build is left as it is.

| | VRS build | Quad-view build |
|---|---|---|
| DXVK revision | `DXVK_COMMIT` | `DXVK_QVFR_BASE_COMMIT` |
| Patches | `dxvk-gaze-vrs.patch` | `dxvk-gaze-vrs.patch`, then `dxvk-qvfr.patch` |
| Source tree | `.work/dxvk` | `.work/dxvk-qvfr` |
| Output | `dist/dxvk` | `dist/dxvk-qvfr` |

```bash
bash scripts/setup-dev.sh --qvfr
bash scripts/build-dxvk.sh --qvfr   # dist/dxvk-qvfr/{d3d11,dxgi}.dll
```

`DXVK_VARIANT=qvfr` does the same as `--qvfr`. `dxvk-qvfr.patch` is made on
top of the gaze patch and does not apply alone. Releases carry the build as
`dxvk-gaze-vrs-qvfr.zip`.

## Using it

Put the DLLs in a Proton like those of the VRS build, with the manager
(patch on its patch page, choosing "VRS + Quad View" from the list, then
choose "Quad View" as the way on its DFR settings page) or with `scripts/install-dxvk.sh --dxvk-from dist/dxvk-qvfr`.
Then put this in VRChat's launch options:

    DXVK_QVFR=1 %command%

The gaze VRS of the same build is turned on as before, by the options of the
VRS build (`DXVK_GAZE_VRS=1 …`). The manager's launch options for quad views
hold both, so that the way can be changed while the game runs, from the
window or the SteamVR dashboard panel: the manager has the way not chosen
rest through the file it reads (`enabled=off` for the quad views, a full-rate
area of the whole image for VRS). While DXVK draws into the quad views' own
images, no shading rate image is attached.

Everything else is read from a **control file**, `/dev/shm/vrchat_qvfr_control`
(`DXVK_QVFR_CONTROL_FILE` names another, as a Wine path). DXVK reads it as the
game starts and every quarter second after, so it can be changed while the
game runs; the manager writes it from its "Quad View" page. It is `key=value`
lines, `#` starts a comment:

| Key | Meaning | Default |
|---|---|---|
| `enabled` | `on` / `off`: draw in quad views | `on` |
| `scale` | Resolution of the whole-eye image per side, 0 to 1 | `0.5` |
| `focus` | Part of the eye image, per side, the sharp view covers | `0.25` |
| `focus_scale` | Resolution the sharp view is drawn at | `1` |
| `color_fade_pixels` | Width the two are blended over at the edge, 0 to 256 | `0` |
| `outline` | Draw the edge of the sharp view | `on` |
| `size` | Size of the image both eyes are drawn to, `WIDTHxHEIGHT` | `5184x2592` |
| `samples` | Its multisampling: 1, 2, 4, 8 or 16 | `2` |
| `format` | Its `VkFormat` | `97` |
| `gaze` | `shared` follows the gaze file, `fixed` stays in the middle | `shared` |
| `gaze_file` | The shared gaze file, as a Wine path | `Z:/dev/shm/vrchat_dfr_gaze` |

Three things about the file are easy to get wrong:

- The file is taken **whole or not at all**. A key DXVK does not know, a key
  twice, or one value out of range, and it keeps what it had.
- A key the file leaves out goes back to **DXVK's default**, not to what an
  earlier file said. Write every key you care about, every time.
- `size`, `samples` and `format` do not change the game: they say which draws
  to take. Quad views are used only for an image of exactly that size and
  multisampling, with one eye in each half. If they do not match what VRChat
  draws, nothing changes. `size` is twice the per-eye width of SteamVR's
  render resolution by its height; `samples` is VRChat's anti-aliasing.

The upstream branch has many more keys, for profiling and for modes that
trade a broken image for speed (`unsafe_*`). They work here as well, and are
left out of the manager and of this table on purpose. Without a log there is
no telling whether quad views are in use: Proton turns DXVK's log off unless
told otherwise, so add `DXVK_LOG_LEVEL=info DXVK_LOG_PATH=/some/folder` and
look for `QVFR stats` lines whose `replayed_batches` grows.

## What differs from the upstream branch

`patches/dxvk-qvfr.patch` is `qv-dfr` at `DXVK_QVFR_COMMIT`, over the gaze
patch of this repository, with these changes:

- **No path from the build.** Upstream wrote the folder of its source tree
  into the DLL as the place of the control file and of the logs, which names
  the builder's home in a DLL that is given out. Here the control file is at
  `Z:\dev\shm\vrchat_qvfr_control` unless `DXVK_QVFR_CONTROL_FILE` is set, and
  logs go where `DXVK_LOG_PATH` says, as in any DXVK.
- **No gaze VRS on the quad views' images.** With one setting of the views
  their image is about twice as wide as high, which the gaze VRS takes for
  the two eyes side by side: it would lay its shading rates over the sharp
  view. While DXVK draws for the quad views, the gaze VRS is not attached.
- **Left out:** upstream's `README.qvfr.md` and the Python test of its
  control tool, which both need scripts that are not in the branch.

Unchanged from upstream, and worth knowing about a build that is installed
for every game of a Proton: with `DXVK_QVFR=1` shaders are not read from or
written to DXVK's shader cache, and three changes are there whether quad views
are on or not — the order of ending a command list, a check for a held-back
draw wherever a command buffer is taken, and the paths that copy and blit
depth-stencil images.
