#!/usr/bin/env bash
set -euo pipefail

repo_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
variant="${DXVK_VARIANT:-vrs}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --qvfr) variant=qvfr ;;
    *) echo "Usage: $0 [--qvfr]" >&2; exit 2 ;;
  esac
  shift
done

# The experimental quad-view build has a source tree and an output of its
# own, so the two builds never replace each other.
case "$variant" in
  vrs)  suffix="" ;;
  qvfr) suffix="-qvfr" ;;
  *) echo "Unknown DXVK_VARIANT: $variant" >&2; exit 2 ;;
esac

source_dir="${DXVK_SOURCE_DIR:-$repo_dir/.work/dxvk$suffix}"
out_dir="${DXVK_OUTPUT_DIR:-$repo_dir/dist/dxvk$suffix}"

# A worktree has a .git file, not a folder.
if [[ ! -e "$source_dir/.git" ]]; then
  echo "DXVK source not found: $source_dir" >&2
  echo "Clone the exact upstream revision used for your working tree, then set DXVK_SOURCE_DIR." >&2
  exit 1
fi

cd "$source_dir"

setup_args=()
if [[ -f build/meson-private/coredata.dat ]]; then
  setup_args+=(--reconfigure)
fi
meson setup "${setup_args[@]}" build \
  --cross-file build-win64.txt \
  -Dbuildtype=release \
  -Denable_d3d8=false \
  -Denable_d3d9=false \
  -Denable_d3d10=false
ninja -C build -j "${DXVK_BUILD_JOBS:-4}"

mkdir -p "$out_dir"
cp build/src/d3d11/d3d11.dll "$out_dir/"
cp build/src/dxgi/dxgi.dll "$out_dir/"
printf '%s\n' "Built:" "$out_dir/d3d11.dll" "$out_dir/dxgi.dll"
