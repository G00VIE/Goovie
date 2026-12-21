#!/usr/bin/env sh
# Inside a Flatpak sandbox, delegate mpv playback to the host's hardware-accelerated mpv.
if command -v flatpak-spawn >/dev/null 2>&1; then
  exec flatpak-spawn --host mpv "$@"
fi
echo "Goovie Flatpak requires 'mpv' installed on your host system." >&2
exit 1
