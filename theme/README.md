# Tesseract

Omarchy theme for this desktop. Tesseract's `install.sh` copies this directory
to `~/.config/omarchy/themes/tesseract` and removes `~/.config/omarchy/themes/rgwos`.

The installed copy has no `.git` directory, so Omarchy keeps `alacritty.toml`
(font size 7, background opacity 0.1).

`tesseract apply theme` writes an edit of this directory onto the installed
copy and the live one without a reinstall. The theme owns Alacritty's opacity,
so `~/.config/alacritty/alacritty.toml` must not set its own.
