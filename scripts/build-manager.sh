#!/usr/bin/env bash
# Builds DFR Manager with the patched DXVK DLLs built in, so that it can patch
# a Proton with nothing else at hand.
#
#   DXVK_VRS_DIR    DLLs of the VRS build         (default: dist/dxvk)
#   DXVK_QVFR_DIR   DLLs of the quad-view build   (default: dist/dxvk-qvfr)
#   MANAGER_OUTPUT_DIR                            (default: dist/manager)
#
# A build whose DLLs are not there is left out, with a warning: the manager
# then has that patch chosen by hand.
#
# Each patch is a folder of manager/pkg/dxvkembed/payload/ and the manager
# lists whatever is there, so another patch is another "pack" line below.
set -euo pipefail

repo_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out_dir="${MANAGER_OUTPUT_DIR:-$repo_dir/dist/manager}"
payload="$repo_dir/manager/pkg/dxvkembed/payload"
strip_tool="${STRIP:-x86_64-w64-mingw32-strip}"

pack() { # id, name shown in the manager, folder of its DLLs
  local variant="$1" title="$2" from="$3" name
  rm -rf "${payload:?}/$variant"
  if [[ ! -f "$from/d3d11.dll" || ! -f "$from/dxgi.dll" ]]; then
    echo "warning: no DLLs in $from; the $variant patch is not built in." >&2
    return
  fi
  mkdir -p "$payload/$variant"
  for name in d3d11.dll dxgi.dll; do
    cp "$from/$name" "$payload/$variant/$name"
    # Debug symbols are most of a DLL and nothing a game uses.
    if command -v "$strip_tool" >/dev/null; then
      "$strip_tool" "$payload/$variant/$name"
    else
      echo "warning: $strip_tool not found; $name is built in with its symbols." >&2
    fi
    # -n: no name or time, so the same DLLs always pack to the same bytes.
    gzip -9 -n -f "$payload/$variant/$name"
  done
  printf '%s\n' "$title" > "$payload/$variant/name"
  echo "Built in ($variant, \"$title\"): $from"
}

pack vrs  "VRS"             "${DXVK_VRS_DIR:-$repo_dir/dist/dxvk}"
pack qvfr "VRS + Quad View" "${DXVK_QVFR_DIR:-$repo_dir/dist/dxvk-qvfr}"

mkdir -p "$out_dir"
cd "$repo_dir/manager"
# No cgo: the binary runs on any x86-64 Linux, whatever its libc.
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$out_dir/dfr-manager" .
cp README.md "$out_dir/"
printf '%s\n' "Built:" "$out_dir/dfr-manager"
