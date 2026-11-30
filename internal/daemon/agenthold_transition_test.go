package daemon

import (
	"testing"
	"time"

	"github.com/junnam586/goguma/internal/ipc"
	"github.com/junnam586/goguma/internal/power"
)

// The platform call is deliberately outside d.mu. Switching holding off just
// before it returns reproduces an in-flight report without relying on timing
// or a production-only test hook.
type switchingAgentPlatform struct {
	*fakePlatform
	beforeReturn func()
}

func (p *switchingAgentPlatform) HoldIdleSleep(reason string) (power.IdleAssertion, error) {
	a, err := p.fakePlatform.HoldIdleSleep(reason)
	p.beforeReturn()
	return a, err
}

func TestAgentReportRechecksSettingBeforeInsertingHold(t *testing.T) {
	d, plat := runDaemon(t)
	now := time.Now()
	d.plat = &switchingAgentPlatform{fakePlatform: plat, beforeReturn: func() {
		d.mu.Lock()
		d.cfg.AgentHooks = false
		d.mu.Unlock()
		d.releaseAgentHolds(now)
	}}
	resp, err := d.StartRun(ipc.RunStartReq{Label: "in-flight agent", Key: "session"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != "" || len(d.holdsSnapshot()) != 0 {
		t.Fatalf("report reopened a hold after switching off: %+v", resp)
	}
	if len(plat.assertions) != 1 || plat.assertions[0].released != 1 {
		t.Fatal("the unused idle assertion was not released exactly once")
	}
	sessions := d.agentSessions(now)
	if len(sessions) != 1 || sessions[0].Label != "in-flight agent" {
		t.Fatalf("in-flight report did not become a sighting: %+v", sessions)
	}
}

func TestSwitchingOffPreservesAgentSightingTimes(t *testing.T) {
	withFakeHome(t, `{}`)
	d, plat := runDaemon(t)
	opened := time.Now().Add(-10 * time.Minute)
	latest := opened.Add(3 * time.Minute)
	req := ipc.RunStartReq{Label: "working agent", Key: "session"}
	if _, err := d.StartRun(req, opened); err != nil {
		t.Fatal(err)
	}
	if _, err := d.StartRun(req, latest); err != nil {
		t.Fatal(err)
	}
	if _, err := d.setConfig(ipc.ConfigSetReq{Key: "agent_hooks", Value: "off"}); err != nil {
		t.Fatal(err)
	}
	st := d.Status()
	if len(st.Holds) != 0 || len(st.AgentSessions) != 1 {
		t.Fatalf("released hold did not become one visible agent: %+v", st)
	}
	seen := st.AgentSessions[0]
	if seen.Label != req.Label || !seen.Since.Equal(opened) {
		t.Fatalf("sighting lost label or opening time: %+v", seen)
	}
	if plat.assertions[0].released != 1 {
		t.Fatal("switching off did not release the idle assertion")
	}
	if got := len(d.agentSessions(latest.Add(agentLease - time.Second))); got != 1 {
		t.Fatalf("sightings before activity expiry = %d, want 1", got)
	}
	if got := len(d.agentSessions(latest.Add(agentLease + time.Second))); got != 0 {
		t.Fatalf("sightings after activity expiry = %d, want 0; switching off reset activity", got)
	}
}

func TestRealAgentHoldRemovesMatchingSighting(t *testing.T) {
	for _, renew := range []bool{false, true} {
		name := "opening"
		if renew {
			name = "renewal"
		}
		t.Run(name, func(t *testing.T) {
			d, _ := runDaemon(t)
			now := time.Now()
			req := ipc.RunStartReq{Label: "working agent", Key: "session"}
			if renew {
				if _, err := d.StartRun(req, now); err != nil {
					t.Fatal(err)
				}
				// Also clean up a pre-existing duplicate on renewal, rather
				// than relying on the opening path having done so already.
				d.mu.Lock()
				d.agentsSeen[keyedRunID(req.Key)] = agentSighting{
					label: req.Label, firstSeen: now, lastSeen: now,
				}
				d.mu.Unlock()
			} else {
				d.cfg.AgentHooks = false
				if _, err := d.StartRun(req, now); err != nil {
					t.Fatal(err)
				}
				d.cfg.AgentHooks = true
			}
			resp, err := d.StartRun(req, now.Add(time.Minute))
			if err != nil || resp.ID == "" {
				t.Fatalf("real hold failed: %+v, %v", resp, err)
			}
			st := d.Status()
			if len(st.Holds) != 1 || len(st.AgentSessions) != 0 {
				t.Fatalf("agent is not exclusively held: holds=%d sightings=%d", len(st.Holds), len(st.AgentSessions))
			}
		})
	}
}

func TestReleaseKeepsReportsArrivingBeforeCleanup(t *testing.T) {
	d, _ := runDaemon(t)
	opened := time.Now().Add(-10 * time.Minute)
	latest := opened.Add(5 * time.Minute)
	req := ipc.RunStartReq{Label: "original label", Key: "session"}
	if _, err := d.StartRun(req, opened); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	d.cfg.AgentHooks = false
	d.mu.Unlock()
	req.Label = "updated label"
	if _, err := d.StartRun(req, latest); err != nil {
		t.Fatal(err)
	}
	// A report can win the lock between the setting change and cleanup.
	// Until the hold is released it remains the one displayed representation.
	st := d.Status()
	if len(st.Holds) != 1 || len(st.AgentSessions) != 0 {
		t.Fatalf("transitional snapshot duplicates the agent: %+v", st)
	}
	d.releaseAgentHolds(latest.Add(time.Minute))
	sessions := d.agentSessions(latest)
	if len(sessions) != 1 || sessions[0].Label != req.Label || !sessions[0].Since.Equal(opened) {
		t.Fatalf("release lost the newer report or original opening time: %+v", sessions)
	}
	if got := len(d.agentSessions(opened.Add(agentLease + time.Minute))); got != 1 {
		t.Fatalf("release discarded recent activity: sightings = %d, want 1", got)
	}
	if got := len(d.agentSessions(latest.Add(agentLease + time.Second))); got != 0 {
		t.Fatalf("release reset activity: sightings = %d, want 0", got)
	}
}
