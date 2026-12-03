#!/usr/bin/env bash
# Tell a running game to reload the live settings file after editing it by
# hand. DXVK does not watch that file: it reloads it when the settings
# revision (word 9 of the shared gaze file) changes. DFR Manager does this
# itself on every change.
set -euo pipefail
file="${1:-/dev/shm/vrchat_dfr_gaze}"
if [[ ! -f "$file" ]]; then
  # No gaze writer has run yet: an empty file carries the revision until one does.
  (umask 077 && truncate -s 64 "$file")
fi
# Any value that differs from the last one will do: use the time.
python3 - "$file" <<'PY'
import struct, sys, time
with open(sys.argv[1], "r+b") as f:
    f.seek(36)
    old = struct.unpack("<I", f.read(4))[0]
    new = int(time.time() * 1000) & 0xFFFFFFFF
    f.seek(36)
    f.write(struct.pack("<I", new if new != old else (new + 1) & 0xFFFFFFFF))
PY
echo "Settings revision updated in $file"
