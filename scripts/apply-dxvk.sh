#!/usr/bin/env bash
set -euo pipefail

repo_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
variant="${DXVK_VARIANT:-vrs}"
source_dir="${DXVK_SOURCE_DIR:-}"

usage() {
  echo "Usage: DXVK_SOURCE_DIR=/path/to/dxvk $0 [--qvfr]" >&2
  echo "  --qvfr   also apply the experimental quad-view patch (DXVK_VARIANT=qvfr)." >&2
  echo "           The source must be at DXVK_QVFR_BASE_COMMIT of versions.env." >&2
  exit 2
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --qvfr) variant=qvfr ;;
    -h|--help) usage ;;
    -*) echo "Unknown option: $1" >&2; usage ;;
    *) [[ -z "$source_dir" ]] || usage; source_dir="$1" ;;
  esac
  shift
done

[[ -n "$source_dir" ]] || usage
[[ "$variant" == vrs || "$variant" == qvfr ]] || { echo "Unknown DXVK_VARIANT: $variant" >&2; exit 2; }

cd "$source_dir"
git apply --check "$repo_dir/patches/dxvk-gaze-vrs.patch"
git apply "$repo_dir/patches/dxvk-gaze-vrs.patch"
echo "DXVK gaze-VRS changes applied."

if [[ "$variant" == qvfr ]]; then
  # Made on top of the gaze patch: it does not apply alone.
  git apply --check "$repo_dir/patches/dxvk-qvfr.patch"
  git apply "$repo_dir/patches/dxvk-qvfr.patch"
  echo "DXVK quad-view (QVFR) changes applied."
fi
