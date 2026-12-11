#!/usr/bin/env bash
set -euo pipefail

APP=tesseract
REPO="ryangerardwilson/tesseract"
APP_HOME="$HOME/.${APP}"
INSTALL_DIR="$APP_HOME/bin"
APP_DIR="$APP_HOME/app"
PUBLIC_BIN_DIR="$HOME/.local/bin"
PUBLIC_LAUNCHER="$PUBLIC_BIN_DIR/${APP}"
FILENAME="tesseract-linux-x64.tar.gz"
TMUX_CONFIG_DIR="$HOME/.config/tmux"
TMUX_PRIMARY_CONF="$TMUX_CONFIG_DIR/tmux.conf"
TMUX_ROOT_CONF="$HOME/.tmux.conf"
TMUX_LEGACY_SNIPPET_DIR="$HOME/.tmux"
TMUX_LEGACY_SNIPPET_FILE="${TMUX_LEGACY_SNIPPET_DIR}/tm.conf"
SYSTEMD_USER_DIR="$HOME/.config/systemd/user"
TM_RESTORE_SERVICE="$SYSTEMD_USER_DIR/tesseract-restore.service"
TM_SNAPSHOT_SERVICE="$SYSTEMD_USER_DIR/tesseract-snapshot.service"
TM_SNAPSHOT_TIMER="$SYSTEMD_USER_DIR/tesseract-snapshot.timer"
TM_DISPLAY_SERVICE="$SYSTEMD_USER_DIR/tesseract-display.service"

usage() {
  cat <<EOF
${APP} Installer

Usage:
  install.sh                         Install the latest release
  install.sh help                    Show this help
  install.sh version                 Print the latest release version
  install.sh version <ver>           Install a specific release version
  install.sh upgrade                 Upgrade when a newer release exists
  install.sh from <path>             Install from a source checkout, or a local binary
                                     whose embedded commit is on origin/main
  install.sh tmux key <key>          Bind the picker shortcut in tmux

EOF
}

die() {
  printf '%s\n' "$1" >&2
  exit 1
}

require_command() {
  command -v "$1" >/dev/null 2>&1 || die "'$1' is required but not installed."
}

normalize_version() {
  local value="$1"
  value="${value#v}"
  [[ -n "$value" ]] || die "empty version"
  printf '%s\n' "$value"
}

installed_command_path() {
  if [[ -x "${INSTALL_DIR}/${APP}" ]]; then
    printf '%s\n' "${INSTALL_DIR}/${APP}"
    return 0
  fi
  if [[ -x "${PUBLIC_LAUNCHER}" ]]; then
    printf '%s\n' "${PUBLIC_LAUNCHER}"
    return 0
  fi
  if command -v "${APP}" >/dev/null 2>&1; then
    command -v "${APP}"
    return 0
  fi
  return 1
}

read_installed_version() {
  local installed_cmd
  installed_cmd="$(installed_command_path)" || return 0
  "$installed_cmd" version 2>/dev/null | head -n 1 | sed 's/^v//' || true
}

get_latest_version() {
  require_command curl
  local release_url tag
  release_url="$(curl -fsSL -o /dev/null -w "%{url_effective}" "https://github.com/${REPO}/releases/latest")" \
    || die "Unable to determine latest release"
  tag="${release_url##*/}"
  tag="${tag#v}"
  [[ -n "$tag" && "$tag" != "latest" ]] || die "Unable to determine latest release"
  printf '%s\n' "$tag"
}

migrate_legacy_state() {
  local legacy="$HOME/.tm"
  if [[ -e "$APP_HOME" || ! -d "$legacy" ]]; then
    return 0
  fi
  mv "$legacy" "$APP_HOME"
}

write_public_launcher() {
  mkdir -p "$PUBLIC_BIN_DIR"
  if [[ -e "$PUBLIC_LAUNCHER" && ! -L "$PUBLIC_LAUNCHER" && ! -f "$PUBLIC_LAUNCHER" ]]; then
    die "Refusing to overwrite non-file launcher: $PUBLIC_LAUNCHER"
  fi
  if [[ -L "$PUBLIC_LAUNCHER" ]]; then
    local resolved
    resolved="$(readlink -f "$PUBLIC_LAUNCHER" 2>/dev/null || true)"
    [[ "$resolved" == "${INSTALL_DIR}/${APP}" ]] || die "Refusing to overwrite existing symlink launcher: $PUBLIC_LAUNCHER"
  elif [[ -f "$PUBLIC_LAUNCHER" ]] && ! grep -Eq '^# Managed by (tm|tesseract)( installer)? local-bin launcher$' "$PUBLIC_LAUNCHER" 2>/dev/null; then
    die "Refusing to overwrite existing launcher: $PUBLIC_LAUNCHER"
  fi
  cat > "$PUBLIC_LAUNCHER" <<EOF
#!/usr/bin/env bash
# Managed by tesseract installer local-bin launcher
set -euo pipefail
exec -a "\$0" "${INSTALL_DIR}/${APP}" "\$@"
EOF
  chmod 755 "$PUBLIC_LAUNCHER"
  local legacy="$PUBLIC_BIN_DIR/tm"
  if [[ -L "$legacy" || ! -e "$legacy" ]]; then
    ln -sfn tesseract "$legacy"
  elif [[ -f "$legacy" ]] && grep -Eq '^# Managed by (tm|tesseract)( installer)? local-bin launcher$' "$legacy"; then
    ln -sfn tesseract "$legacy"
  fi
  local km_launcher="$PUBLIC_BIN_DIR/km"
  if [[ -L "$km_launcher" || ! -e "$km_launcher" ]]; then
    ln -sfn tesseract "$km_launcher"
  elif [[ -f "$km_launcher" ]] && grep -Eq '^# Managed by km( installer)? local-bin launcher$' "$km_launcher"; then
    ln -sfn tesseract "$km_launcher"
  fi
  local musica_launcher="$PUBLIC_BIN_DIR/musica"
  if [[ -L "$musica_launcher" || ! -e "$musica_launcher" ]]; then
    ln -sfn tesseract "$musica_launcher"
  elif [[ -f "$musica_launcher" ]] && grep -Eq '^# Managed by musica( installer)? local-bin launcher$' "$musica_launcher"; then
    ln -sfn tesseract "$musica_launcher"
  fi
}

install_assets() {
  "${INSTALL_DIR}/${APP}" __install-assets "$APP_DIR"
}

write_tmux_primary_conf() {
  mkdir -p "$TMUX_CONFIG_DIR"
  "${INSTALL_DIR}/${APP}" __render-tmux-config "$TMUX_PRIMARY_CONF" "$tmux_index_key" "$PUBLIC_LAUNCHER"
}

remove_legacy_tmux_files() {
  rm -f "$TMUX_LEGACY_SNIPPET_FILE"
  rmdir "$TMUX_LEGACY_SNIPPET_DIR" 2>/dev/null || true
  rm -f "$TMUX_CONFIG_DIR/tm.conf"
  if [[ -f "$TMUX_ROOT_CONF" ]] && grep -Eq '^# Managed by tesseract installer\.|^# Managed tesseract index jump$' "$TMUX_ROOT_CONF"; then
    rm -f "$TMUX_ROOT_CONF"
  fi
}

write_systemd_user_units() {
  mkdir -p "$SYSTEMD_USER_DIR"
  cat > "$TM_RESTORE_SERVICE" <<EOF
[Unit]
Description=Restore tmux sessions managed by tesseract
# graphical-session-pre is reached only after uwsm has imported PATH.
# Restoring earlier starts tmux without mise, so grok and codex are not found.
After=graphical-session-pre.target

[Service]
Type=oneshot
ExecStart=%h/.local/bin/tesseract restore sessions

[Install]
WantedBy=graphical-session.target
EOF

  cat > "$TM_SNAPSHOT_SERVICE" <<EOF
[Unit]
Description=Save tmux sessions managed by tesseract
After=tesseract-restore.service

[Service]
Type=oneshot
ExecStart=%h/.local/bin/tesseract snapshot sessions
EOF

  cat > "$TM_SNAPSHOT_TIMER" <<EOF
[Unit]
Description=Periodically save tmux sessions managed by tesseract

[Timer]
OnActiveSec=15min
OnUnitActiveSec=15min
AccuracySec=5s
Unit=tesseract-snapshot.service

[Install]
WantedBy=timers.target
EOF

  cat > "$TM_DISPLAY_SERVICE" <<EOF
[Unit]
Description=Mirror the laptop on the external screen or keep the pinned workspace there
# The watcher reads Hyprland's event socket, which the session environment names.
After=graphical-session.target
PartOf=graphical-session.target
ConditionEnvironment=HYPRLAND_INSTANCE_SIGNATURE

[Service]
ExecStart=%h/.local/bin/tesseract display watch
Restart=always
RestartSec=3

[Install]
WantedBy=graphical-session.target
EOF
}

activate_systemd_user_units() {
  [[ "${TM_INSTALL_ACTIVATE_SYSTEMD:-1}" == "1" ]] || return 0
  command -v systemctl >/dev/null 2>&1 || return 0
  systemctl --user daemon-reload >/dev/null 2>&1 || return 0
  systemctl --user disable --now tm-restore.service tm-snapshot.timer >/dev/null 2>&1 || true
  rm -f "$SYSTEMD_USER_DIR/tm-restore.service" "$SYSTEMD_USER_DIR/tm-snapshot.service" "$SYSTEMD_USER_DIR/tm-snapshot.timer"
  systemctl --user enable tesseract-restore.service tesseract-snapshot.timer >/dev/null 2>&1 || true
  systemctl --user reset-failed tesseract-restore.service tesseract-snapshot.service >/dev/null 2>&1 || true
  systemctl --user start tesseract-restore.service >/dev/null 2>&1 || true
  systemctl --user start tesseract-snapshot.timer >/dev/null 2>&1 || true
  systemctl --user enable tesseract-display.service >/dev/null 2>&1 || true
  systemctl --user restart tesseract-display.service >/dev/null 2>&1 || true
}

# installer_root is the directory this script runs from. In a checkout it
# holds theme/ and the whole files tesseract owns under hypr/ and claude/.
installer_root() {
  cd "$(dirname "${BASH_SOURCE[0]}")" && pwd
}

# require_on_main refuses a commit that origin/main of the checkout at root
# does not contain.
require_on_main() {
  local root="$1" commit="$2"
  git -C "$root" rev-parse --verify --quiet "origin/main^{commit}" >/dev/null \
    || die "$root has no origin/main ref; refusing to install"
  git -C "$root" merge-base --is-ancestor "$commit" origin/main \
    || die "$commit is not on origin/main; land it on main before installing"
}

# require_binary_on_main refuses a local binary unless the commit it was
# built from, which tesseract __commit prints, is on origin/main. A binary
# with no embedded commit, or one built from a modified tree, is refused.
require_binary_on_main() {
  local binary_path="$1" root commit
  root="$(installer_root)"
  require_command git
  git -C "$root" rev-parse --is-inside-work-tree >/dev/null 2>&1 \
    || die "install.sh from <file> runs from a tesseract checkout, to check the binary against origin/main"
  commit="$("$binary_path" __commit 2>/dev/null | head -n 1 || true)"
  [[ "$commit" =~ ^[0-9a-f]{40}$ ]] || die "Refusing $binary_path: it embeds no commit"
  git -C "$root" cat-file -e "${commit}^{commit}" 2>/dev/null \
    || die "Refusing $binary_path: commit $commit is not in $root"
  require_on_main "$root" "$commit"
}

# OWNED_FILES are whole files tesseract owns and no other program writes.
# Git holds them, and they are installed only from a clean commit on
# origin/main.
OWNED_FILES=(hypr/tesseract.lua hypr/launch-chromium-devtools.sh claude/keybindings.json)

# check_owned_files refuses an install whose checkout holds the owned files
# but is dirty there or not on origin/main. A root without them, such as a
# release install, has nothing to check.
check_owned_files() {
  local root
  root="$(installer_root)"
  [[ -f "$root/${OWNED_FILES[0]}" ]] || return 0
  require_command git
  git -C "$root" rev-parse --is-inside-work-tree >/dev/null 2>&1 \
    || die "$root holds ${OWNED_FILES[*]} but is not a git checkout; refusing to install them"
  [[ -z "$(git -C "$root" status --porcelain --untracked-files=all -- "${OWNED_FILES[@]}")" ]] \
    || die "Commit ${OWNED_FILES[*]} and land them on origin/main before installing"
  require_on_main "$root" HEAD
}

# install_owned_files writes the owned files. @HOME@ in tesseract.lua
# becomes this user's home, so git holds no home path.
install_owned_files() {
  local root body tmp
  root="$(installer_root)"
  [[ -f "$root/${OWNED_FILES[0]}" ]] || return 0
  mkdir -p "$HOME/.config/hypr" "$HOME/.claude"
  body="$(cat "$root/hypr/tesseract.lua")"
  tmp="$(mktemp "$HOME/.config/hypr/.tesseract.lua.XXXXXX")"
  printf '%s\n' "${body//@HOME@/"$HOME"}" > "$tmp"
  chmod 644 "$tmp"
  mv -f "$tmp" "$HOME/.config/hypr/tesseract.lua"
  install -m 0755 "$root/hypr/launch-chromium-devtools.sh" "$HOME/.config/hypr/launch-chromium-devtools.sh"
  install -m 0644 "$root/claude/keybindings.json" "$HOME/.claude/keybindings.json"
}

install_omarchy_theme() {
  local root dest hook_dir
  root="$(installer_root)"
  [[ -f "$root/theme/colors.toml" && -f "$root/theme/alacritty.toml" ]] || return 0
  dest="$HOME/.config/omarchy/themes/tesseract"
  hook_dir="$HOME/.config/omarchy/hooks/theme-set.d"
  rm -rf "$dest" "$HOME/.config/omarchy/themes/rgwos"
  mkdir -p "$dest" "$hook_dir"
  tar -C "$root/theme" --exclude .git -cf - . | tar -C "$dest" -xf -
  install -m 0755 "$dest/hooks/tesseract-theme" "$hook_dir/tesseract-theme"
  rm -f "$hook_dir/rgwos-theme-set"
  if [[ "${TESSERACT_INSTALL_LOGIN_THEME:-1}" == "1" && -x "$dest/bin/install-login-theme" ]] && sudo -n true 2>/dev/null; then
    "$dest/bin/install-login-theme"
  fi
  if [[ "${TESSERACT_INSTALL_ACTIVATE_THEME:-1}" == "1" ]] && command -v omarchy >/dev/null 2>&1; then
    TESSERACT_SKIP_LOGIN_THEME=1 TESSERACT_DESKTOP_APPLYING=1 omarchy theme set tesseract
  fi
}

install_slack_desk() {
  local refresh=30min raw unit_dir
  unit_dir="$HOME/.config/systemd/user"
  if [[ -f $HOME/.config/tesseract/slack.toml ]]; then
    raw="$(sed -n 's/^[[:space:]]*refresh[[:space:]]*=[[:space:]]*//p' "$HOME/.config/tesseract/slack.toml" | head -1)"
    raw="${raw%%#*}"
    raw="${raw//\"/}"
    raw="${raw// /}"
    case "$raw" in
      *min|*ms|*h|*s) refresh="$raw" ;;
      *m) refresh="${raw%m}min" ;;
      "") ;;
      *) refresh="$raw" ;;
    esac
  fi
  mkdir -p "$unit_dir"
  cat > "$unit_dir/tesseract-slack.service" <<EOF
[Unit]
Description=Refresh the Slack desk

[Service]
Type=oneshot
ExecStart=%h/.local/bin/tesseract slack refresh
EOF
  cat > "$unit_dir/tesseract-slack.timer" <<EOF
[Unit]
Description=Refresh the Slack desk

[Timer]
OnBootSec=2min
OnUnitActiveSec=${refresh}
AccuracySec=30s
Persistent=true

[Install]
WantedBy=timers.target
EOF
  if [[ "${TM_INSTALL_ACTIVATE_SYSTEMD:-1}" == "1" ]] && command -v systemctl >/dev/null 2>&1; then
    systemctl --user disable --now rgw-slack-quickshell-plugin.timer >/dev/null 2>&1 || true
    systemctl --user daemon-reload >/dev/null 2>&1 || true
    systemctl --user enable tesseract-slack.timer >/dev/null 2>&1 || true
  fi
}

finalize_install() {
  install_assets
  install_slack_desk
  install_omarchy_theme
  install_owned_files
  write_public_launcher
  write_tmux_primary_conf
  remove_legacy_tmux_files
  write_systemd_user_units
  activate_systemd_user_units
}

print_manual_shell_steps() {
  if [[ ":$PATH:" != *":$PUBLIC_BIN_DIR:"* ]]; then
    printf '%s\n' "Manually add to ~/.bashrc if needed: export PATH=$PUBLIC_BIN_DIR:\$PATH"
    printf '%s\n' "Reload your shell: source ~/.bashrc"
  fi
}

install_from_binary() {
  local binary_path="$1"
  migrate_legacy_state
  mkdir -p "$INSTALL_DIR"
  cp "$binary_path" "${INSTALL_DIR}/${APP}"
  chmod 755 "${INSTALL_DIR}/${APP}"
  finalize_install
}

install_from_source() {
  local source_path="$1"
  require_command go
  # An install is a release of the checked-out commit: c3po version check
  # refuses a dirty tree, a commit not on its upstream, and an unmoved version.
  require_command c3po
  c3po version check --root "$source_path" || die "c3po version check refused this install"
  migrate_legacy_state
  mkdir -p "$INSTALL_DIR"
  # The binary's version is the internal/version constant, with no commit.
  (cd "$source_path" && GOWORK=off go build -o "${INSTALL_DIR}/${APP}" ./cmd/tesseract)
  chmod 755 "${INSTALL_DIR}/${APP}"
  finalize_install
}

install_release() {
  local requested
  requested="$(normalize_version "$1")"
  require_command curl
  require_command tar
  local os_name arch asset_url tmp_dir archive binary_path
  os_name="$(uname -s)"
  arch="$(uname -m)"
  [[ "$os_name" == "Linux" ]] || die "Only Linux release installs are currently packaged."
  [[ "$arch" == "x86_64" || "$arch" == "amd64" ]] || die "Only Linux x64 release installs are currently packaged."
  asset_url="https://github.com/${REPO}/releases/download/v${requested}/${FILENAME}"
  tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/${APP}_install_XXXXXX")"
  archive="$tmp_dir/$FILENAME"
  curl -fsSL "$asset_url" -o "$archive" || die "Unable to download ${asset_url}"
  tar -xzf "$archive" -C "$tmp_dir"
  binary_path="$(find "$tmp_dir" -type f -name "$APP" -perm -u+x | head -n 1)"
  [[ -n "$binary_path" ]] || die "Release archive did not contain executable ${APP}"
  install_from_binary "$binary_path"
  rm -rf "$tmp_dir"
  print_manual_shell_steps
  "${PUBLIC_LAUNCHER}" version
}

upgrade_release() {
  local latest installed
  latest="$(get_latest_version)"
  installed="$(read_installed_version)"
  if [[ -n "$installed" && "$installed" == "$latest" && -x "${INSTALL_DIR}/${APP}" ]]; then
    finalize_install
    print_manual_shell_steps
    printf '%s %s already installed\n' "$APP" "$latest"
    return 0
  fi
  install_release "$latest"
}

tmux_index_key=${TMUX_INDEX_KEY:-M-i}
show_latest=false
upgrade=false
from_path=""
requested_version=""
install_action=false

if [[ $# -eq 0 ]]; then
  install_action=true
fi

while [[ $# -gt 0 ]]; do
  case "$1" in
    help)
      usage
      exit 0
      ;;
    version)
      if [[ -n "${2:-}" && "${2:0:1}" != "-" ]]; then
        requested_version="$2"
        install_action=true
        shift 2
      else
        show_latest=true
        shift
      fi
      ;;
    upgrade)
      upgrade=true
      install_action=true
      shift
      ;;
    from)
      [[ -n "${2:-}" ]] || die "from requires a path"
      from_path="$2"
      install_action=true
      shift 2
      ;;
    tmux)
      [[ "${2:-}" == "key" && -n "${3:-}" ]] || die "tmux key requires a tmux key name"
      tmux_index_key="$3"
      shift 3
      ;;
    *)
      die "unknown installer command: $1"
      ;;
  esac
done

if $show_latest; then
  [[ "$upgrade" == false && -z "$from_path" && -z "$requested_version" ]] || die "version cannot be combined with install commands"
  get_latest_version
  exit 0
fi

check_owned_files

if [[ -n "$from_path" ]]; then
  [[ "$upgrade" == false && -z "$requested_version" ]] || die "from cannot be combined with upgrade or version <ver>"
  [[ -e "$from_path" ]] || die "from path does not exist: $from_path"
  if [[ -d "$from_path" ]]; then
    install_from_source "$from_path"
  elif [[ -f "$from_path" ]]; then
    require_binary_on_main "$from_path"
    install_from_binary "$from_path"
  else
    die "unsupported from path: $from_path"
  fi
  print_manual_shell_steps
  "${PUBLIC_LAUNCHER}" version
  exit 0
fi

if $upgrade; then
  [[ -z "$requested_version" ]] || die "upgrade cannot be combined with version <ver>"
  upgrade_release
  exit 0
fi

if [[ -n "$requested_version" ]]; then
  install_release "$requested_version"
  exit 0
fi

if $install_action; then
  install_release "$(get_latest_version)"
  exit 0
fi

if [[ -x "${INSTALL_DIR}/${APP}" ]]; then
  finalize_install
  print_manual_shell_steps
  printf '%s install refreshed\n' "$APP"
  exit 0
fi

install_release "$(get_latest_version)"
