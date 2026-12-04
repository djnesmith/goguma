package daemon

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/junnam586/goguma/internal/model"
	"github.com/junnam586/goguma/internal/power"
)

// confirm records that the helper accepted the given block state at t.
func confirm(d *Daemon, blocked bool, t time.Time) {
	d.helper.mu.Lock()
	d.helper.lastPush, d.helper.lastPushed = t, blocked
	d.helper.mu.Unlock()
}

// lidState sets what the last tick read.
func lidState(d *Daemon, closed, onAC bool) {
	d.mu.Lock()
	d.lastState.LidClosed, d.lastState.OnAC = closed, onAC
	d.mu.Unlock()
}

// endHold opens a hold with the given id and ends it at the returned time.
func endHold(t *testing.T, d *Daemon, id string, outcome model.Outcome) time.Time {
	t.Helper()
	ended := time.Now()
	d.mu.Lock()
	h := &hold{job: &model.Job{ID: id, Name: id}, openedAt: ended.Add(-time.Minute)}
	d.holds[id] = h
	d.finishHoldLocked(h, ended, outcome)
	d.mu.Unlock()
	t.Cleanup(d.bg.Wait)
	return ended
}

// lidClosedEnd ends a keep-awake window with the lid closed on battery. The
// helper has not confirmed anything yet.
func lidClosedEnd(t *testing.T) (*Daemon, *fakePlatform, time.Time) {
	t.Helper()
	d, plat := keepAwakeDaemon(t)
	lidState(d, true, false)
	return d, plat, endHold(t, d, model.KeepAwakeJobID, model.OutcomeOK)
}

// Every kind of hold, however it ended, leaves a closed lid to sleep.
func TestSleepsWhenAnyHoldEndsWithTheLidClosed(t *testing.T) {
	for _, c := range []struct {
		name    string
		id      string
		outcome model.Outcome
	}{
		{"keep-awake", model.KeepAwakeJobID, model.OutcomeOK},
		{"job finished", "backup", model.OutcomeOK},
		{"job failed", "backup", model.OutcomeFailed},
		{"job hit its ceiling", "backup", model.OutcomeCeiling},
		{"job never detected", "backup", model.OutcomeNeverDetected},
		{"goguma run", model.RunHoldPrefix + "1", model.OutcomeOK},
		{"cutout or Sleep Now", "backup", model.OutcomeCutout},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, plat := keepAwakeDaemon(t)
			lidState(d, true, false)
			ended := endHold(t, d, c.id, c.outcome)
			confirm(d, false, ended.Add(time.Second))

			d.maybeSleepClosedLid()
			if plat.slept != 1 {
				t.Fatalf("SleepNow called %d times, want 1", plat.slept)
			}
			d.maybeSleepClosedLid()
			if plat.slept != 1 {
				t.Errorf("SleepNow called %d times after a second tick, want 1", plat.slept)
			}
		})
	}
}

func TestClosedLidByPowerAndDisplay(t *testing.T) {
	for _, c := range []struct {
		name       string
		onAC       bool
		external   bool
		displayErr error
		wantSleep  bool
	}{
		{"battery, no display", false, false, nil, true},
		{"battery, external display (in use)", false, true, nil, false},
		{"AC, no display", true, false, nil, true},
		{"AC, external display (in use)", true, true, nil, false},
		{"AC, display list unreadable", true, false, errors.New("no"), false},
		{"battery, display list unreadable", false, false, errors.New("no"), false},
		{"Linux", false, false, power.ErrUnsupported, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, plat := keepAwakeDaemon(t)
			plat.external, plat.externalErr = c.external, c.displayErr
			lidState(d, true, c.onAC)
			ended := endHold(t, d, model.KeepAwakeJobID, model.OutcomeOK)
			confirm(d, false, ended.Add(time.Second))

			d.maybeSleepClosedLid()
			if got := plat.slept == 1; got != c.wantSleep {
				t.Errorf("slept = %v, want %v", got, c.wantSleep)
			}
		})
	}
}

// It says so, once: a lid that reads open when it is not was silent before.
func TestDoesNotSleepWhenTheLidIsOpen(t *testing.T) {
	d, plat, ended := lidClosedEnd(t)
	var logs bytes.Buffer
	d.log = slog.New(slog.NewTextHandler(&logs, nil))
	lidState(d, false, false)
	confirm(d, false, ended.Add(time.Second))

	d.maybeSleepClosedLid()
	d.maybeSleepClosedLid()
	if plat.slept != 0 {
		t.Error("slept the machine with the lid open")
	}
	const line = "holds ended with the lid open; leaving sleep to macOS"
	if n := strings.Count(logs.String(), line); n != 1 {
		t.Errorf("logged %q %d times, want 1", line, n)
	}
}

// A hold still open is the normal case and logs nothing.
func TestOpenHoldDropsQuietly(t *testing.T) {
	d, _, ended := lidClosedEnd(t)
	var logs bytes.Buffer
	d.log = slog.New(slog.NewTextHandler(&logs, nil))
	d.mu.Lock()
	d.holds["backup"] = &hold{job: &model.Job{ID: "backup", Name: "backup"}}
	d.mu.Unlock()
	confirm(d, false, ended.Add(time.Second))

	d.maybeSleepClosedLid()
	if strings.Contains(logs.String(), "lid open") {
		t.Errorf("logged a lid-open drop while a hold was open: %s", logs.String())
	}
}

// The invariant: the laptop never sleeps while goguma is telling it not to.
// Any open hold, of any kind, whether it was open when the last one ended or
// opened before the sleep, stops this path.
func TestNeverSleepsWhileAnyHoldIsOpen(t *testing.T) {
	kinds := []struct{ name, id string }{
		{"keep-awake", model.KeepAwakeJobID},
		{"job", "backup"},
		{"goguma run", model.RunHoldPrefix + "1"},
		{"agent", keyedRunID("claude-session")},
	}
	for _, k := range kinds {
		for _, opensAfter := range []bool{false, true} {
			name := k.name + "/open when the last hold ended"
			if opensAfter {
				name = k.name + "/opened before the sleep"
			}
			t.Run(name, func(t *testing.T) {
				d, plat := keepAwakeDaemon(t)
				lidState(d, true, false)
				open := func() {
					d.mu.Lock()
					d.holds[k.id] = &hold{job: &model.Job{ID: k.id, Name: k.name}}
					d.mu.Unlock()
				}
				if !opensAfter {
					open()
				}
				ended := endHold(t, d, "other", model.OutcomeOK)
				if opensAfter {
					open()
				}
				confirm(d, false, ended.Add(time.Second))

				d.maybeSleepClosedLid()
				if plat.slept != 0 {
					t.Errorf("slept the machine while a %s hold was open", k.name)
				}
			})
		}
	}
}

// Extending a keep-awake keeps the window open.
func TestNeverSleepsWhenKeepAwakeIsExtended(t *testing.T) {
	d, plat := keepAwakeDaemon(t)
	lidState(d, true, false)
	now := time.Now()
	if _, err := d.KeepAwake(30*time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ExtendKeepAwake(30*time.Minute, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	confirm(d, false, now.Add(2*time.Minute))

	d.maybeSleepClosedLid()
	if plat.slept != 0 {
		t.Error("slept the machine during an extended keep-awake")
	}
	d.bg.Wait()
}

// Replacing a keep-awake ends the old window and opens a new one at once.
func TestNeverSleepsWhenKeepAwakeIsReplaced(t *testing.T) {
	d, plat := keepAwakeDaemon(t)
	lidState(d, true, false)
	now := time.Now()
	if _, err := d.KeepAwake(30*time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.KeepAwake(time.Hour, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	confirm(d, false, now.Add(2*time.Minute))

	d.maybeSleepClosedLid()
	if plat.slept != 0 {
		t.Error("slept the machine while the new keep-awake window was open")
	}
	d.bg.Wait()
}

// The sleep block must be off first, and confirmed off after the hold ended.
func TestWaitsForTheHelperToConfirmTheBlockIsOff(t *testing.T) {
	d, plat, ended := lidClosedEnd(t)

	d.maybeSleepClosedLid()
	if plat.slept != 0 {
		t.Fatal("slept before the helper confirmed anything")
	}

	confirm(d, false, ended.Add(-time.Second))
	d.maybeSleepClosedLid()
	if plat.slept != 0 {
		t.Fatal("slept on an unblock confirmed before the hold ended")
	}

	confirm(d, true, ended.Add(time.Second))
	d.maybeSleepClosedLid()
	if plat.slept != 0 {
		t.Fatal("slept while the helper still had sleep blocked")
	}

	confirm(d, false, ended.Add(2*time.Second))
	d.maybeSleepClosedLid()
	if plat.slept != 1 {
		t.Errorf("SleepNow called %d times once the helper confirmed, want 1", plat.slept)
	}
}

// Pause stops wakes; it does not ask for the machine to stay up.
func TestSleepsWhilePaused(t *testing.T) {
	d, plat, ended := lidClosedEnd(t)
	d.mu.Lock()
	d.paused = true
	d.mu.Unlock()
	confirm(d, false, ended.Add(time.Second))

	d.maybeSleepClosedLid()
	if plat.slept != 1 {
		t.Errorf("SleepNow called %d times while paused, want 1", plat.slept)
	}
}

// sleep_after_wake governs the lid-open sleep after goguma's own wake, not
// what macOS does with a closed lid.
func TestSleepsWithSleepAfterWakeOff(t *testing.T) {
	d, plat, ended := lidClosedEnd(t)
	d.mu.Lock()
	d.cfg.SleepAfterWake = false
	d.mu.Unlock()
	confirm(d, false, ended.Add(time.Second))

	d.maybeSleepClosedLid()
	if plat.slept != 1 {
		t.Errorf("SleepNow called %d times with sleep_after_wake off, want 1", plat.slept)
	}
}

// Once slept for the closed lid, the after-wake sleep must not fire again at
// the next wake.
func TestClosedLidSleepCancelsSleepBack(t *testing.T) {
	d, plat, ended := lidClosedEnd(t)
	d.mu.Lock()
	d.sleepBackAt = ended.Add(time.Minute)
	d.sleepBackJob = "backup"
	d.mu.Unlock()
	confirm(d, false, ended.Add(time.Second))

	d.maybeSleepClosedLid()
	if plat.slept != 1 {
		t.Fatalf("SleepNow called %d times, want 1", plat.slept)
	}
	d.mu.Lock()
	pending := !d.sleepBackAt.IsZero()
	d.mu.Unlock()
	if pending {
		t.Error("the after-wake sleep is still armed after sleeping for the closed lid")
	}
}

// A failed sleep is not retried: the machine stays where it was before this.
func TestFailedSleepIsNotRetried(t *testing.T) {
	d, plat, ended := lidClosedEnd(t)
	plat.sleepErr = errors.New("pmset sleepnow failed")
	confirm(d, false, ended.Add(time.Second))

	d.maybeSleepClosedLid()
	d.maybeSleepClosedLid()
	if plat.slept != 1 {
		t.Errorf("SleepNow called %d times, want 1", plat.slept)
	}
}
