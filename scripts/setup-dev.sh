#!/usr/bin/env bash
set -euo pipefail
repo_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$repo_dir/versions.env"
# --qvfr (or DXVK_VARIANT=qvfr) prepares the experimental quad-view build
# instead: a source tree of its own, at the newer DXVK revision it needs.
variant="${DXVK_VARIANT:-vrs}"
[[ "${1:-}" == --qvfr ]] && variant=qvfr
case "$variant" in
  vrs)  suffix=""; dxvk_commit="$DXVK_COMMIT" ;;
  qvfr) suffix="-qvfr"; dxvk_commit="$DXVK_QVFR_BASE_COMMIT" ;;
  *) echo "Unknown DXVK_VARIANT: $variant" >&2; exit 2 ;;
esac
source_dir="${DXVK_SOURCE_DIR:-$repo_dir/.work/dxvk$suffix}"

for tool in git meson ninja x86_64-w64-mingw32-g++ glslangValidator c++ pkg-config; do
  if ! command -v "$tool" >/dev/null; then
    echo "Missing tool: $tool (Arch: base-devel git meson ninja mingw-w64-gcc glslang openxr)" >&2
    exit 1
  fi
done
pkg-config --exists openxr

if [[ ! -e "$source_dir" ]]; then
  mkdir -p "$(dirname "$source_dir")"
  git clone https://github.com/doitsujin/dxvk.git "$source_dir"
  git -C "$source_dir" checkout --detach "$dxvk_commit"
fi
actual="$(git -C "$source_dir" rev-parse HEAD)"
if [[ "$actual" != "$dxvk_commit" ]]; then
  echo "DXVK must be at $dxvk_commit; found $actual. Existing checkout left untouched." >&2
  exit 1
fi
git -C "$source_dir" submodule update --init --recursive
# The quad-view patch is made on top of the gaze patch, so the order is fixed.
# Undoing the later patch in a scratch index tells whether the earlier one is
# in the tree beneath it.
patches=("$repo_dir/patches/dxvk-gaze-vrs.patch")
[[ "$variant" == qvfr ]] && patches+=("$repo_dir/patches/dxvk-qvfr.patch")
last="${patches[-1]}"
if git -C "$source_dir" apply --reverse --check "$last" 2>/dev/null; then
  echo "DXVK patches already applied."
else
  for patch_file in "${patches[@]}"; do
    if [[ "$patch_file" != "$last" ]] && git -C "$source_dir" apply --reverse --check "$patch_file" 2>/dev/null; then
      continue
    fi
    if ! git -C "$source_dir" apply --check "$patch_file"; then
      echo "$(basename "$patch_file") does not apply cleanly. Existing checkout left untouched." >&2
      exit 1
    fi
    git -C "$source_dir" apply "$patch_file"
  done
fi
bash "$repo_dir/scripts/build-openxr-probe.sh"
bash "$repo_dir/scripts/build-openxr-bridge.sh"
echo "Ready. Build DXVK with: DXVK_VARIANT=$variant DXVK_SOURCE_DIR='$source_dir' bash '$repo_dir/scripts/build-dxvk.sh'"
