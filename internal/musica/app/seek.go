package app

import (
	"fmt"
	"math"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	seekStepSize = 10 * time.Second
	// seekSlow is the gap after the first stack. seekFast is the gap the
	// hold eases toward. The ease is exponential in how long the key has
	// been down, so the stacks speed up smoothly.
	seekSlow     = 280 * time.Millisecond
	seekFast     = 32 * time.Millisecond
	seekTau      = 700 * time.Millisecond
	seekTapIdle  = 720 * time.Millisecond
	seekHoldIdle = 90 * time.Millisecond
)

// seekDownMsg and seekUpMsg are a center's key-down and key-up for f or b.
// A plain f or b from the terminal has no up, so a quiet gap stands in for it.
type seekDownMsg struct{ key string }
type seekUpMsg struct{ key string }
type seekStepMsg struct{ gen int }
type seekIdleMsg struct{ gen int }

// seekInterval is the wait until the next 10 second stack after the key has
// already been held for held. It starts at seekSlow and eases toward seekFast.
func seekInterval(held time.Duration) time.Duration {
	if held < 0 {
		held = 0
	}
	decay := math.Exp(-float64(held) / float64(seekTau))
	return time.Duration(float64(seekFast) + (float64(seekSlow)-float64(seekFast))*decay)
}

func (m model) seekClock() time.Time {
	if m.seekNow != nil {
		return m.seekNow()
	}
	return time.Now()
}

func seekDirOf(key string) (int, bool) {
	switch key {
	case "f":
		return 1, true
	case "b":
		return -1, true
	default:
		return 0, false
	}
}

func (m model) seekStatus() string {
	delta := time.Duration(m.seekDir*m.seekSteps) * seekStepSize
	sign := "+"
	if delta < 0 {
		sign = "-"
		delta = -delta
	}
	return fmt.Sprintf("seek %s%ds", sign, int(delta/time.Second))
}

// seekPreview is the place the hold will play: where the track was when the
// key went down, plus the stacks, and never before the start.
func (m model) seekPreview() (time.Duration, bool) {
	if m.seekDir == 0 || m.seekSteps < 1 {
		return 0, false
	}
	at := m.seekOrigin + time.Duration(m.seekDir*m.seekSteps)*seekStepSize
	if at < 0 {
		at = 0
	}
	return at, true
}

func (m *model) clearSeek() {
	m.seekGen++
	m.seekIdleGen++
	m.seekDir = 0
	m.seekSteps = 0
	m.seekOrigin = 0
	m.seekPath = ""
	m.seekClockOn = false
	m.seekExplicit = false
}

func (m *model) armSeekStep() tea.Cmd {
	gen := m.seekGen
	wait := seekInterval(m.seekClock().Sub(m.seekStarted))
	return tea.Tick(wait, func(time.Time) tea.Msg {
		return seekStepMsg{gen: gen}
	})
}

// armSeekIdle plays a terminal hold once repeats stop. A center hold has a
// real key-up, so it does not arm one.
func (m *model) armSeekIdle() tea.Cmd {
	if m.seekExplicit {
		return nil
	}
	m.seekIdleGen++
	gen := m.seekIdleGen
	wait := seekTapIdle
	if m.seekClockOn {
		wait = seekHoldIdle
	}
	return tea.Tick(wait, func(time.Time) tea.Msg {
		return seekIdleMsg{gen: gen}
	})
}

// pressSeek starts a hold, or keeps one going. explicit is a center key-down:
// the stacks run until that key's release. A plain key is the terminal, where
// the first press is one stack and a repeat proves the key is still down.
func (m *model) pressSeek(dir int, explicit bool) tea.Cmd {
	if m.quitting || m.showHelp || m.inputKind != "" {
		return nil
	}
	if m.seekDir == dir {
		return m.continueSeek(explicit)
	}
	if m.seekDir != 0 {
		at, _ := m.seekPreview()
		m.seekOrigin = at
		return m.startSeek(dir, explicit)
	}
	if m.audioBusy || m.player == nil {
		return nil
	}
	path, elapsed := m.player.State()
	if path == "" {
		return nil
	}
	m.seekOrigin = elapsed
	m.seekPath = path
	return m.startSeek(dir, explicit)
}

func (m *model) continueSeek(explicit bool) tea.Cmd {
	if explicit {
		return nil
	}
	if !m.seekClockOn {
		m.seekClockOn = true
		m.seekStarted = m.seekClock()
		return tea.Batch(m.armSeekStep(), m.armSeekIdle())
	}
	return m.armSeekIdle()
}

func (m *model) startSeek(dir int, explicit bool) tea.Cmd {
	m.seekDir = dir
	m.seekSteps = 1
	m.seekStarted = m.seekClock()
	m.seekExplicit = explicit
	m.seekClockOn = explicit
	m.seekGen++
	m.status = m.seekStatus()
	if explicit {
		return m.armSeekStep()
	}
	return m.armSeekIdle()
}

func (m model) onSeekStep(msg seekStepMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.seekGen || !m.seekClockOn || m.seekDir == 0 {
		return m, nil
	}
	next := m.seekOrigin + time.Duration(m.seekDir*(m.seekSteps+1))*seekStepSize
	if next < 0 {
		return m, nil
	}
	m.seekSteps++
	m.status = m.seekStatus()
	return m, m.armSeekStep()
}

func (m model) onSeekIdle(msg seekIdleMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.seekIdleGen || m.seekDir == 0 || m.seekExplicit {
		return m, nil
	}
	return m, m.commitSeek()
}

func (m model) releaseSeek(key string) (tea.Model, tea.Cmd) {
	dir, ok := seekDirOf(key)
	if !ok || dir != m.seekDir {
		return m, nil
	}
	return m, m.commitSeek()
}

// commitSeek plays the stacked place once and drops the hold.
func (m *model) commitSeek() tea.Cmd {
	if m.seekDir == 0 || m.seekPath == "" {
		m.clearSeek()
		return nil
	}
	at, _ := m.seekPreview()
	done := m.seekStatus()
	path := m.seekPath
	m.clearSeek()
	return m.playAt(path, at, done)
}

func (m *model) playAt(path string, offset time.Duration, done string) tea.Cmd {
	if offset < 0 {
		offset = 0
	}
	if m.player == nil {
		return nil
	}
	return m.queueAudio(audioOp{
		path:    path,
		offset:  offset,
		seek:    true,
		pending: "seeking…",
		done:    done,
	})
}
