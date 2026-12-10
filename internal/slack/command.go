// Package slack is the desk tesseract runs as `tesseract slack`.
package slack

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/ryangerardwilson/tesseract/internal/slack/app"
)

// Command runs one slack desk command. Exit status is 0 or 1.
func Command(args []string) int {
	if err := app.Run(args, findNebula()); err != nil {
		fmt.Fprintf(os.Stderr, "tesseract slack: %v\n", err)
		return 1
	}
	return 0
}

func findNebula() app.Nebula {
	bin, err := exec.LookPath("nebula")
	if err != nil {
		return app.Nebula{Missing: errors.New("nebula is not on PATH")}
	}
	return app.Nebula{Path: bin}
}
