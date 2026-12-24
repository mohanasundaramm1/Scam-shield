package cases

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time       { return c.t }
func (c *clock) tick(d time.Duration) { c.t = c.t.Add(d) }

func newCase(t *testing.T) (*Service, *clock, Case) {
	c := &clock{time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	s := New(c.now)
	return s, c, s.OpenFromOutcome("snd_1", "summary", []string{"met_online"})
}

func goodCall(s *Service, id, staff string) Callback {
	cb, _ := s.LogCallback(id, staff, Callback{UsedPhoneOnFile: true, Reached: true, Outcome: "genuine_confirmed"})
	return cb
}

// REQ-SSC-001
func TestOneCasePerSend(t *testing.T) {
	s, _, c1 := newCase(t)
	c2 := s.OpenFromOutcome("snd_1", "later summary", []string{"told_what_to_say"})
	if c1.ID != c2.ID || len(s.List("")) != 1 {
		t.Fatal("a second handoff for the same send must return the existing case")
	}
	if len(c2.Signals) != 2 || c2.Summary != "later summary" || c2.Urgency != "security" || c2.Queue != "fraud" {
		t.Errorf("unexpected case %+v", c2)
	}
}

// REQ-SSC-002
func TestTwoDistinctApproversAreNeeded(t *testing.T) {
	s, _, c := newCase(t)
	cb := goodCall(s, c.ID, "officer_a")
	r, err := s.Approve(c.ID, "officer_a", 0, cb.ID, "k1")
	if err != nil || r.Eligible {
		t.Fatalf("first approval: %v eligible=%v", err, r.Eligible)
	}
	if _, err := s.Approve(c.ID, "officer_a", 0, cb.ID, "k2"); err != ErrSameApprover {
		t.Errorf("the same officer twice must be refused, got %v", err)
	}
	if again, err := s.Approve(c.ID, "officer_a", 0, cb.ID, "k1"); err != nil || again.Eligible {
		t.Errorf("an idempotent retry returns the original result, got %v %v", again.Eligible, err)
	}
	r, err = s.Approve(c.ID, "officer_b", 0, cb.ID, "k3")
	if err != nil || !r.Eligible {
		t.Fatalf("second distinct officer: %v eligible=%v", err, r.Eligible)
	}
	if retry, err := s.Approve(c.ID, "officer_b", 0, cb.ID, "k4"); err != nil || !retry.Eligible {
		t.Errorf("once both officers approved, a retry must report eligible so an unfinished release can resume: %v %v", retry.Eligible, err)
	}
}

// REQ-SSC-003
func TestReleaseNeedsAGoodLatestCallback(t *testing.T) {
	s, clk, c := newCase(t)
	if _, err := s.Approve(c.ID, "a", 0, "none", "k"); err != ErrCallbackRequired {
		t.Errorf("no callback: %v", err)
	}
	for _, bad := range []Callback{
		{UsedPhoneOnFile: false, Reached: true, Outcome: "genuine_confirmed"}, // number given in chat
		{UsedPhoneOnFile: true, Reached: false, Outcome: "genuine_confirmed"},
		{UsedPhoneOnFile: true, Reached: true, Outcome: "scam_suspected"},
	} {
		clk.tick(time.Minute)
		cb, _ := s.LogCallback(c.ID, "a", bad)
		if _, err := s.Approve(c.ID, "a", 0, cb.ID, "k"); err != ErrCallbackRequired {
			t.Errorf("%+v must not support release, got %v", bad, err)
		}
	}
	good := goodCall(s, c.ID, "a")
	if _, err := s.Approve(c.ID, "a", 0, "an_older_one", "k"); err != ErrCallbackRequired {
		t.Error("approving against a callback that is not the latest must be refused")
	}
	if _, err := s.Approve(c.ID, "a", 0, good.ID, "k"); err != nil {
		t.Errorf("good latest callback: %v", err)
	}
}

func TestNewEvidenceOrAnotherCallbackInvalidatesApprovals(t *testing.T) {
	s, _, c := newCase(t)
	cb := goodCall(s, c.ID, "a")
	_, _ = s.Approve(c.ID, "a", 0, cb.ID, "k1")
	cb2 := goodCall(s, c.ID, "a")
	got, _ := s.Get(c.ID)
	if len(got.Approvals) != 0 {
		t.Fatal("another callback must drop approvals")
	}
	_, _ = s.Approve(c.ID, "a", 0, cb2.ID, "k2")
	rev, _ := s.NewEvidence("snd_1", []string{"remote_access"})
	got, _ = s.Get(c.ID)
	hasSignal := false
	for _, sig := range got.Signals {
		hasSignal = hasSignal || sig == "remote_access"
	}
	if rev != 1 || len(got.Approvals) != 0 || !hasSignal {
		t.Fatalf("new evidence must raise the revision and drop approvals: %+v", got)
	}
	if _, err := s.Approve(c.ID, "b", 0, cb2.ID, "k3"); err != ErrStaleRevision {
		t.Errorf("an approval for the old revision must be refused, got %v", err)
	}
	if _, err := s.Approve(c.ID, "b", 1, cb2.ID, "k4"); err != ErrCallbackRequired {
		t.Errorf("a callback from before the new evidence no longer counts, got %v", err)
	}
	if len(got.GoodCallbackTimes()) != 0 {
		t.Error("callbacks at an older revision must not count")
	}
}

func TestGoodCallbackTimesForTheSecondCallbackRule(t *testing.T) {
	s, clk, c := newCase(t)
	goodCall(s, c.ID, "a")
	clk.tick(10 * time.Minute)
	goodCall(s, c.ID, "b")
	got, _ := s.Get(c.ID)
	times := got.GoodCallbackTimes()
	if len(times) != 2 || times[1]-times[0] != 600 {
		t.Errorf("callback times %v", times)
	}
}

// REQ-SSC-004 data side, and closing rules.
func TestRejectAndCloseAreFinal(t *testing.T) {
	s, _, c := newCase(t)
	got, confirmed, err := s.Reject(c.ID, "a", true)
	if err != nil || !confirmed || got.Outcome != "rejected" || got.Status != "closed" {
		t.Fatalf("reject: %+v %v %v", got, confirmed, err)
	}
	if _, _, err := s.Reject(c.ID, "b", false); err != ErrClosed {
		t.Error("a closed case cannot be rejected again")
	}
	if _, err := s.LogCallback(c.ID, "a", Callback{}); err != ErrClosed {
		t.Error("no callbacks on a closed case")
	}
	s.Close("snd_1", "customer_cancelled", "customer")
	if again, _ := s.Get(c.ID); again.Outcome != "rejected" {
		t.Error("the first outcome is kept")
	}
	s2, _, c2 := newCase(t)
	s2.Close("snd_1", "customer_cancelled", "customer")
	if got, _ := s2.Get(c2.ID); got.Outcome != "customer_cancelled" || got.Status != "closed" {
		t.Errorf("customer cancel must close the case: %+v", got)
	}
}

func TestQueueOrderIsOldestFirstAndFiltersByStatus(t *testing.T) {
	c := &clock{time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	s := New(c.now)
	s.OpenFromOutcome("a", "", nil)
	c.tick(time.Minute)
	s.OpenFromOutcome("b", "", nil)
	s.Close("a", "blocked", "rules")
	if got := s.List("open"); len(got) != 1 || got[0].SendID != "b" {
		t.Errorf("open queue %+v", got)
	}
	if got := s.List(""); len(got) != 2 || got[0].SendID != "a" {
		t.Errorf("full queue %+v", got)
	}
}
