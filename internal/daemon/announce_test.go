package daemon

import (
	"testing"
	"time"

	"github.com/junnam586/goguma/internal/ipc"
	"github.com/junnam586/goguma/internal/model"
)

// announcements reads how many times the menu bar app was told holds changed.
func announcements(d *Daemon, plat *fakePlatform) int {
	d.announceMu.Lock()
	defer d.announceMu.Unlock()
	return plat.announced
}

// wantAnnounced fails unless step announced exactly once.
func wantAnnounced(t *testing.T, d *Daemon, plat *fakePlatform, what string, step func()) {
	t.Helper()
	before := announcements(d, plat)
	step()
	if got := announcements(d, plat) - before; got != 1 {
		t.Errorf("%s: announced %d times, want 1", what, got)
	}
}

func TestAnnouncesKeepAwake(t *testing.T) {
	d, plat := keepAwakeDaemon(t)
	now := time.Now()
	wantAnnounced(t, d, plat, "open", func() {
		if _, err := d.KeepAwake(30*time.Minute, now); err != nil {
			t.Fatal(err)
		}
	})
	wantAnnounced(t, d, plat, "extend", func() {
		if _, err := d.ExtendKeepAwake(30*time.Minute, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	})
	wantAnnounced(t, d, plat, "replace", func() {
		if _, err := d.KeepAwake(time.Hour, now.Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}
	})
	wantAnnounced(t, d, plat, "end", func() { d.releaseKeepAwake(now.Add(3 * time.Minute)) })
	d.bg.Wait()
}

func TestAnnouncesGogumaRun(t *testing.T) {
	d, plat := keepAwakeDaemon(t)
	now := time.Now()
	var id string
	wantAnnounced(t, d, plat, "start", func() {
		resp, err := d.StartRun(ipc.RunStartReq{Label: "rsync backup"}, now)
		if err != nil {
			t.Fatal(err)
		}
		id = resp.ID
	})
	before := announcements(d, plat)
	d.RenewRun(id, now.Add(time.Minute))
	if got := announcements(d, plat); got != before {
		t.Errorf("a lease renewal announced %d times, want 0", got-before)
	}
	wantAnnounced(t, d, plat, "end", func() { d.EndRun(id, nil, now.Add(2*time.Minute)) })
	d.bg.Wait()
}

func TestAnnouncesWrappedJob(t *testing.T) {
	d, plat := keepAwakeDaemon(t)
	job := &model.Job{ID: "backup", Name: "backup", Schedule: "every 30m",
		Detection: model.DetectNone, Enabled: true}
	if err := d.store.Add(job); err != nil {
		t.Fatal(err)
	}
	wantAnnounced(t, d, plat, "start", func() { d.markStart(ipc.MarkStartReq{Job: "backup", PID: 1}) })
	wantAnnounced(t, d, plat, "end", func() { d.markEnd(ipc.MarkEndReq{Job: "backup", PID: 1}) })
	d.bg.Wait()
}

// A hold added or removed outside the IPC paths (a scheduled window, a
// ceiling) is announced on the next sync, which the tick and poll both run.
func TestAnnouncesOnTheNextSync(t *testing.T) {
	d, plat := keepAwakeDaemon(t)
	wantAnnounced(t, d, plat, "open", func() {
		d.mu.Lock()
		d.holds["backup"] = &hold{job: &model.Job{ID: "backup", Name: "backup"}, openedAt: time.Now()}
		d.mu.Unlock()
		d.syncSleepBlock()
	})
	wantAnnounced(t, d, plat, "close", func() {
		d.mu.Lock()
		d.finishHoldLocked(d.holds["backup"], time.Now(), model.OutcomeOK)
		d.mu.Unlock()
		d.syncSleepBlock()
	})
	d.bg.Wait()
}

// The two-second poll syncs too, and must stay quiet when nothing changed.
func TestNoAnnouncementWithoutAChange(t *testing.T) {
	d, plat := keepAwakeDaemon(t)
	d.syncSleepBlock()
	if _, err := d.KeepAwake(30*time.Minute, time.Now()); err != nil {
		t.Fatal(err)
	}
	before := announcements(d, plat)
	d.syncSleepBlock()
	d.syncSleepBlock()
	if got := announcements(d, plat) - before; got != 0 {
		t.Errorf("announced %d times with no change, want 0", got)
	}
	d.bg.Wait()
}
