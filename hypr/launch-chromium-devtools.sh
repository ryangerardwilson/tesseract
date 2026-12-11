#!/usr/bin/env bash
set -euo pipefail

CDP_URL="http://127.0.0.1:9222/json/version"
CHROMIUM="/usr/bin/chromium"

# Omarchy keeps a hidden Chromium up (--no-startup-window --keep-alive-for-test).
# pgrep matches that process. A second Chromium with no URL does not open a
# window, and a failed notification used to abort this script before launch.
open_window() {
  if omarchy-cmd-browser-handoff "$CHROMIUM" --new-window about:blank; then
    exit 0
  fi
  exec uwsm-app -- "$CHROMIUM" --new-window about:blank
}

user_browser=0
prewarm=0
while read -r pid; do
  [[ -n "$pid" ]] || continue
  cmdline=""
  if [[ -r "/proc/$pid/cmdline" ]]; then
    cmdline="$(tr '\0' ' ' <"/proc/$pid/cmdline")"
  fi
  [[ "$cmdline" == *"--type="* ]] && continue
  if [[ "$cmdline" == *"--keep-alive-for-test"* || "$cmdline" == *"--no-startup-window"* ]]; then
    prewarm=1
  else
    user_browser=1
  fi
done < <(pgrep -x chromium || true)

if curl -fsS --max-time 2 "$CDP_URL" >/dev/null 2>&1; then
  open_window
fi

if ((user_browser)); then
  if command -v notify-send >/dev/null 2>&1; then
    notify-send \
      "Chromium needs one restart" \
      "Close Chromium once, then press Super+B again to relaunch it with remote debugging on port 9222." || true
  fi
  open_window
fi

if ((prewarm)); then
  open_window
fi

exec uwsm-app -- "$CHROMIUM" --remote-debugging-port=9222
