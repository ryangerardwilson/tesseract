package app

import (
	"testing"
	"time"

	"github.com/ryangerardwilson/tesseract/internal/musica/library"
)

func TestSeekIntervalShrinksSmoothly(t *testing.T) {
	if got := seekInterval(0); got < 250*time.Millisecond || got > 300*time.Millisecond {
		t.Fatalf("first gap %v, want about 280ms", got)
	}
	if got := seekInterval(3 * time.Second); got > 50*time.Millisecond {
		t.Fatalf("late gap %v, want near 32ms", got)
	}
	previous := seekInterval(0)
	for i := 1; i <= 10; i++ {
		got := seekInterval(time.Duration(i) * 200 * time.Millisecond)
		if got >= previous {
			t.Fatalf("gap at %dms is %v, not under %v", i*200, got, previous)
		}
		previous = got
	}
}

func TestHoldSeekPlaysTheStacksOnRelease(t *testing.T) {
	player := &recordingPlayer{fakeAudioPlayer: fakeAudioPlayer{path: "/music/a.mp3", elapsed: time.Minute, playing: true}}
	next, cmd := playingModel(player).Update(seekDownMsg{key: "f"})
	held := next.(model)
	if cmd == nil || len(player.calls) != 0 || held.audioBusy || held.status != "seek +10s" || held.seekSteps != 1 {
		t.Fatalf("down status %q steps %d busy %v cmd %v calls %v", held.status, held.seekSteps, held.audioBusy, cmd != nil, player.calls)
	}

	next, cmd = held.Update(seekStepMsg{gen: held.seekGen})
	stepped := next.(model)
	want := library.FormatDuration(time.Minute + 20*time.Second)
	if stepped.seekSteps != 2 || stepped.status != "seek +20s" || stepped.frame().Elapsed != want || len(player.calls) != 0 {
		t.Fatalf("step %d %q elapsed %q calls %v", stepped.seekSteps, stepped.status, stepped.frame().Elapsed, player.calls)
	}

	next, cmd = stepped.Update(seekUpMsg{key: "f"})
	if cmd == nil || len(player.calls) != 0 {
		t.Fatal("release reached playback inside Update")
	}
	landed := land(t, next.(model), cmd)
	if len(player.calls) != 1 || player.elapsed != time.Minute+20*time.Second {
		t.Fatalf("calls %v at %v", player.calls, player.elapsed)
	}
	if landed.seekDir != 0 || landed.status != "seek +20s" {
		t.Fatalf("after release status %q dir %d", landed.status, landed.seekDir)
	}
	if _, cmd = landed.Update(seekStepMsg{gen: held.seekGen}); cmd != nil || landed.seekDir != 0 {
		t.Fatal("a stack from the finished hold still ran")
	}
}

func TestSeekBackwardStopsAtTheStart(t *testing.T) {
	player := &recordingPlayer{fakeAudioPlayer: fakeAudioPlayer{path: "/music/a.mp3", elapsed: 5 * time.Second, playing: true}}
	next, _ := playingModel(player).Update(seekDownMsg{key: "b"})
	held := next.(model)
	at, ok := held.seekPreview()
	if !ok || at != 0 || held.status != "seek -10s" {
		t.Fatalf("preview %v ok %v status %q", at, ok, held.status)
	}
	next, cmd := held.Update(seekStepMsg{gen: held.seekGen})
	stopped := next.(model)
	if cmd != nil || stopped.seekSteps != 1 {
		t.Fatalf("steps %d cmd %v, want the hold to stay at the start", stopped.seekSteps, cmd != nil)
	}
	next, cmd = stopped.Update(seekUpMsg{key: "b"})
	landed := land(t, next.(model), cmd)
	if player.elapsed != 0 || landed.status != "seek -10s" {
		t.Fatalf("played at %v status %q", player.elapsed, landed.status)
	}
}

func TestATapPlaysOneStackWhenTheKeyGoesQuiet(t *testing.T) {
	player := &recordingPlayer{fakeAudioPlayer: fakeAudioPlayer{path: "/music/a.mp3", elapsed: time.Minute, playing: true}}
	next, cmd := playingModel(player).Update(key('f'))
	held := next.(model)
	if cmd == nil || held.seekClockOn || held.seekSteps != 1 || len(player.calls) != 0 {
		t.Fatalf("tap clock %v steps %d calls %v", held.seekClockOn, held.seekSteps, player.calls)
	}
	next, cmd = held.Update(seekIdleMsg{gen: held.seekIdleGen})
	landed := land(t, next.(model), cmd)
	if player.elapsed != time.Minute+10*time.Second || landed.seekDir != 0 {
		t.Fatalf("played at %v dir %d", player.elapsed, landed.seekDir)
	}
}

func TestARepeatKeepsTheHoldAndPlaysWhenItStops(t *testing.T) {
	player := &recordingPlayer{fakeAudioPlayer: fakeAudioPlayer{path: "/music/a.mp3", elapsed: time.Minute, playing: true}}
	next, _ := playingModel(player).Update(key('f'))
	held := next.(model)
	next, cmd := held.Update(key('f'))
	repeating := next.(model)
	if cmd == nil || !repeating.seekClockOn || repeating.seekSteps != 1 || len(player.calls) != 0 {
		t.Fatalf("repeat clock %v steps %d cmd %v calls %v", repeating.seekClockOn, repeating.seekSteps, cmd != nil, player.calls)
	}
	next, cmd = repeating.Update(seekStepMsg{gen: repeating.seekGen})
	stepped := next.(model)
	if stepped.seekSteps != 2 {
		t.Fatalf("steps %d", stepped.seekSteps)
	}
	next, cmd = stepped.Update(seekIdleMsg{gen: held.seekIdleGen})
	if cmd != nil {
		t.Fatal("the first quiet gap played over the repeat")
	}
	next, cmd = stepped.Update(seekIdleMsg{gen: stepped.seekIdleGen})
	landed := land(t, next.(model), cmd)
	if player.elapsed != time.Minute+20*time.Second || landed.seekDir != 0 {
		t.Fatalf("played at %v dir %d", player.elapsed, landed.seekDir)
	}
}

func TestSeekDoesNothingWithoutATrack(t *testing.T) {
	next, cmd := model{}.Update(key('f'))
	got := next.(model)
	if cmd != nil || got.seekDir != 0 || got.status != "" {
		t.Fatalf("f with nothing loaded: cmd %v dir %d status %q", cmd != nil, got.seekDir, got.status)
	}
}
