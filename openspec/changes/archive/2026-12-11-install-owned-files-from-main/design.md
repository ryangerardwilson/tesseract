## Context

`tesseract.lua`, `keyd.config`, and Claude's `keybindings.json` are whole files only tesseract writes, but their bytes lived in the desktop and tool sqlite records, backed up to s3. The rule now is: whole owned files live in git and are installed only from a clean commit on `origin/main`; sqlite keeps single keys inside files another program also writes.

## Decisions

- One gate, `internal/gitgate`: `Root(dir)` finds the git worktree that holds a directory; `Check(dir, paths...)` refuses unless the paths are clean (`git status --porcelain --untracked-files=all`) and `git merge-base --is-ancestor HEAD origin/main` succeeds. A directory with no git metadata is refused, never passed. `apply theme`, `km apply`, and the cli use it. `install.sh` repeats the same three checks in bash.
- No fetch: the gate reads the local `origin/main` ref. A stale ref can only refuse a commit that is on the remote's main, never admit one that is not.
- `install.sh` installs the owned files from the directory it runs from, as it already does for `theme/`. A root without `hypr/tesseract.lua`, such as a curl-piped or release install, has nothing to install and nothing to check. A root that holds them must be a git checkout with them committed and HEAD on `origin/main`, or the install stops before the binary is copied.
- HOME: `hypr/tesseract.lua` names the home as `@HOME@`; install replaces it with bash substitution, quoted so `&` in a home path stays literal. The git file holds no `/home/<user>` path.
- `install.sh from <file>` asks the binary for its commit with the hidden `__commit` command, which reads `vcs.revision` from the Go build info and prints nothing when `vcs.modified` is true or no stamp exists. The installer requires 40 hex digits, that the commit exists in the installer's checkout, and that it is an ancestor of `origin/main`. Release installs (`version`, `upgrade`) keep their path: a release is tagged only from `origin/main`.
- `km` keeps the keyd package free of module imports: `internal/cli` resolves and gates the checkout, then hands `keyd.Runner` the file as `Source`. Without a `Source`, `km config` and `km apply` refuse. `km apply` installs to `/etc/keyd/sticky_keys.conf`, the destination it installed to before. `~/.config/km/keyd.config` is no longer read or written.
- `restore desktop` runs `km apply` from the working directory's checkout last. A refused gate fails the restore after the other steps ran.
- Old rows: opening `tesseract-desktop` drops `hypr_override` and deletes `keyd_config`; opening `tesseract-tools` deletes Claude `tool_binding` rows. Each cleanup publishes the file so the s3 copy loses them too. The `tool_binding` check still admits `claude`, so an older file opens.
- `apply desktop` keeps the guard line. It appends the line when missing, reloads, and reports `hyprctl configerrors`. It has no previous `tesseract.lua` to restore, because it never writes one.
- `push_release_upgrade.sh` fetches `origin main` and refuses unless `git rev-parse HEAD` equals `origin/main`. Since HEAD is already on the remote, the branch push is gone. The GitHub slug comes from the configured remote URL, before any `insteadOf` rewrite.

## Risks

- `km apply` and `restore desktop` now need a tesseract checkout on `origin/main`. On a new machine, clone the repo first.
- A home path that holds the literal `@HOME@` would be substituted; no real home does.
