package visualizer

import (
	_ "embed"
	"strings"
)

//go:embed boombox.txt
var boomboxArt string

func boomboxLines() []string {
	return strings.Split(strings.TrimRight(boomboxArt, "\n"), "\n")
}

// stampBoombox draws the player picture at the center. Spaces in the picture
// clear whatever was behind them, so the figure stays readable.
func stampBoombox(canvas [][]byte, tones [][]CellTone, centerX, centerY float64) {
	lines := boomboxLines()
	if len(lines) == 0 || len(canvas) == 0 {
		return
	}
	width := 0
	for _, line := range lines {
		if len(line) > width {
			width = len(line)
		}
	}
	cx := int(centerX + 0.5)
	cy := int(centerY + 0.5)
	top := cy - len(lines)/2
	left := cx - width/2
	for row, line := range lines {
		y := top + row
		for col := 0; col < width; col++ {
			x := left + col
			if !inCanvas(canvas, x, y) {
				continue
			}
			glyph := byte(' ')
			if col < len(line) {
				glyph = line[col]
			}
			canvas[y][x] = glyph
			if glyph == ' ' {
				setTone(tones, x, y, ToneDark)
			} else {
				setTone(tones, x, y, TonePicture)
			}
		}
	}
}
