## Why

Rebooting the machine empties `$XDG_RUNTIME_DIR`, where tesseract's session record and the sqlite files of c3po and the other applications live. Their only durable copy is in s3. A reboot taken while an upload is pending, or after a failed put that nobody saw, loses that state. The operator wants one command that saves everything first and reboots only after it is safe.

## What Changes

- New command `tesseract reboot`. In order it runs:
  1. `tesseract snapshot sessions`, then uploads tesseract's own runtime databases (`tesseract`, `tesseract-peers`, `tesseract-desktop`, `tesseract-tools`) to s3 and checks each put. The session snapshot's own put is not checked, so this step is what makes the record survive the reboot.
  2. `nebula keep sweep`, so a file that changed since its last upload is marked.
  3. `nebula keep flush --timeout 10m`, then `nebula keep status --json`. Every name keep tracks must be `ok`.
- After a clean save it prints one line naming the saved snapshot, the uploaded databases, and each kept name, then runs `sync` and `systemctl reboot`.
- Any failed step, or any keep name still lagging, is printed and nothing reboots. A refused `systemctl reboot` is reported and exits non-zero; the reboot is never forced.

Non-goals: no new snapshot format, no new keep targets, no hardcoded host, bucket, or keep path list. c3po, r2d2, and nebula are unchanged. Restore on the next boot stays with `tesseract-restore.service`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tesseract`: a safe reboot command.

## Impact

- Code: new `internal/reboot`, `appdb.PublishExisting`, the `reboot` command in `internal/cli`, `README.md`.
- Version: minor, 2.0.0 to 2.1.0. `tesseract reboot` is a new command.
