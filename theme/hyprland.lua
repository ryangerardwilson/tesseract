-- Active Omarchy Quattro theme fragment for tesseract.
local active_border_color = "rgba(ffffffff)"
local inactive_border_color = "rgba(9c9c9cee)"

hl.config({
  general = {
    gaps_out = 0,
    border_size = 0,
    col = {
      active_border = active_border_color,
      inactive_border = inactive_border_color,
    },
  },
  group = {
    col = {
      border_active = active_border_color,
      border_inactive = inactive_border_color,
    },
  },
})
