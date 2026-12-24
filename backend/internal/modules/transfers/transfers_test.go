package transfers

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"marai.local/scamshield/backend/internal/platform/custody"
)

func model(t *testing.T) *Model {
	t.Helper()
	dir, _ := os.Getwd()
	for ; dir != "/"; dir = filepath.Dir(dir) {
		if m, err := LoadModel(filepath.Join(dir, "config/risk/send_states.json")); err == nil {
			return m
		}
	}
	t.Fatal("send_states.json not found")
	return nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newSvc(t *testing.T) (*Service, *clock) {
	c := &clock{time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	return New(model(t), c.now), c
}

// put forces a send into a state by walking the table with whichever actor it allows, so tests start anywhere.
func put(t *testing.T, s *Service, id string, to State) {
	t.Helper()
	s.Insert(Send{ID: id, AccountID: "acct_1", Asset: "BTC", Network: "bitcoin-testnet", Amount: "1"})
	paths := map[State][]State{
		Scoring: {}, HeldForCheck: {HeldForCheck}, PausedScamCheck: {HeldForCheck, PausedScamCheck},
		FallbackForm: {HeldForCheck, FallbackForm}, AwaitingCallback: {HeldForCheck, AwaitingCallback},
		CoolingOff: {CoolingOff}, Queued: {Queued}, Signing: {Queued, Signing}, Submitted: {Queued, Signing, Submitted},
		Blocked: {Blocked}, Cancelled: {Cancelled}, Confirmed: {Queued, Signing, Submitted, Confirmed}, Failed: {Queued, Signing, Failed},
	}
	for _, step := range paths[to] {
		cur, _ := s.Get(id)
		tr, ok := s.model.Lookup(cur.State, step)
		if !ok {
			t.Fatalf("no transition %s -> %s", cur.State, step)
		}
		if _, err := s.Move(id, step, tr.Actors[0], "test", 0); err != nil {
			t.Fatal(err)
		}
	}
}

// REQ-SSX-002: every pair not in the table is refused, for every actor; terminal states have no way out.
func TestEveryPairNotInTheTableIsRefused(t *testing.T) {
	s, _ := newSvc(t)
	m := s.Model()
	actors := []Actor{Customer, Staff, System, Agent, Rules}
	n := 0
	for _, from := range m.States {
		for _, to := range m.States {
			for _, a := range actors {
				id := fmt.Sprintf("s%d", n)
				n++
				put(t, s, id, from)
				tr, inTable := m.Lookup(from, to)
				_, err := s.Move(id, to, a, "probe", 0)
				allowed := inTable && tr.Allows(a)
				if allowed != (err == nil) {
					t.Errorf("%s -> %s by %s: err=%v, table allows=%v", from, to, a, err, allowed)
				}
			}
		}
	}
	for st := range m.Terminal {
		for _, to := range m.States {
			if _, ok := m.Lookup(st, to); ok {
				t.Errorf("terminal %s has a way out to %s", st, to)
			}
		}
	}
}

func TestStaleVersionIsAConflict(t *testing.T) {
	s, _ := newSvc(t)
	put(t, s, "a", HeldForCheck)
	cur, _ := s.Get("a")
	if _, err := s.Move("a", PausedScamCheck, Agent, "x", cur.Version-1); err != ErrConflict {
		t.Errorf("stale version: %v", err)
	}
	if _, err := s.Move("a", PausedScamCheck, Agent, "x", cur.Version); err != nil {
		t.Errorf("current version: %v", err)
	}
}

func TestPauseSemantics(t *testing.T) {
	cases := []struct {
		state State
		want  PauseResult
		err   error
	}{
		{HeldForCheck, Paused, nil}, {PausedScamCheck, Paused, nil}, {Scoring, "", ErrNotAllowed},
		{FallbackForm, AlreadyFinal, nil}, {AwaitingCallback, AlreadyFinal, nil}, {CoolingOff, AlreadyFinal, nil},
		{Queued, AlreadyFinal, nil}, {Signing, AlreadyFinal, nil}, {Submitted, AlreadyFinal, nil},
		{Blocked, AlreadyFinal, nil}, {Cancelled, AlreadyFinal, nil}, {Confirmed, AlreadyFinal, nil}, {Failed, AlreadyFinal, nil},
	}
	for _, c := range cases {
		s, _ := newSvc(t)
		put(t, s, "p", c.state)
		got, err := s.Pause("p", Agent, "scam_check")
		if got != c.want || err != c.err {
			t.Errorf("%s: %q %v, want %q %v", c.state, got, err, c.want, c.err)
		}
		after, _ := s.Get("p")
		wantState := c.state
		if c.state == HeldForCheck {
			wantState = PausedScamCheck
		}
		if after.State != wantState {
			t.Errorf("%s: state became %s", c.state, after.State)
		}
	}
	s, _ := newSvc(t)
	put(t, s, "q", HeldForCheck)
	if _, err := s.Pause("q", Customer, "x"); err != ErrNotAllowed {
		t.Error("only an agent may pause")
	}
}

// REQ-SSX-005: cancel works from every non-terminal state before signing; later states refuse it.
func TestCancelUntilSigning(t *testing.T) {
	for _, st := range []State{Scoring, HeldForCheck, PausedScamCheck, FallbackForm, AwaitingCallback, CoolingOff, Queued} {
		s, _ := newSvc(t)
		put(t, s, "c", st)
		if got, err := s.Cancel("acct_1", "c", Customer, "customer"); err != nil || got.State != Cancelled {
			t.Errorf("%s: %v %v", st, got.State, err)
		}
		if again, err := s.Cancel("acct_1", "c", Customer, "customer"); err != nil || again.State != Cancelled {
			t.Errorf("%s: repeat cancel must return the same result", st)
		}
	}
	for _, st := range []State{Signing, Submitted, Confirmed, Failed, Blocked} {
		s, _ := newSvc(t)
		put(t, s, "c", st)
		if _, err := s.Cancel("acct_1", "c", Customer, "customer"); err != ErrNotAllowed {
			t.Errorf("%s: cancel must be refused, got %v", st, err)
		}
	}
	s, _ := newSvc(t)
	put(t, s, "c", Queued)
	if _, err := s.Cancel("acct_2", "c", Customer, "customer"); err != ErrNotFound {
		t.Error("another customer's send must look absent")
	}
}

// REQ-SSX-003: ClaimForSigning refuses every state but queued, and counts why.
func TestClaimForSigningOnlyFromQueued(t *testing.T) {
	for _, st := range []State{Scoring, HeldForCheck, PausedScamCheck, FallbackForm, AwaitingCallback, CoolingOff, Signing, Submitted, Blocked, Cancelled, Confirmed, Failed} {
		s, _ := newSvc(t)
		put(t, s, "x", st)
		if _, err := s.ClaimForSigning("x"); err != ErrNotQueued {
			t.Errorf("%s: claim must be refused, got %v", st, err)
		}
		after, _ := s.Get("x")
		if after.State != st {
			t.Errorf("%s: a refused claim changed the state to %s", st, after.State)
		}
		want := "moved_on"
		if neverQueued[st] {
			want = "never_queued"
		}
		if s.Refusals()[want] != 1 {
			t.Errorf("%s: refusals %v, want one %s", st, s.Refusals(), want)
		}
	}
	s, _ := newSvc(t)
	put(t, s, "ok", Queued)
	req, err := s.ClaimForSigning("ok")
	if err != nil || req.SendID != "ok" {
		t.Fatalf("queued claim: %v %v", req, err)
	}
	if got, _ := s.Get("ok"); got.State != Signing {
		t.Error("a claim must move the send to signing")
	}
	if _, err := s.ClaimForSigning("ok"); err != ErrNotQueued || s.Refusals()["moved_on"] != 1 {
		t.Error("a second claim is a moved_on refusal")
	}
}

// The runbook drill: put a held send straight into the signer. Both defences refuse; nothing is signed.
func TestSignerBypassAttemptSignsNothing(t *testing.T) {
	s, _ := newSvc(t)
	put(t, s, "held", HeldForCheck)
	fake := custody.NewFake(s)
	if _, err := s.ClaimForSigning("held"); err == nil {
		t.Fatal("claim must be refused")
	}
	if _, err := fake.Sign("held"); err == nil {
		t.Fatal("custody must refuse a send that is not in signing")
	}
	if fake.Signed() != 0 || s.Refusals()["never_queued"] != 1 {
		t.Errorf("signed=%d refusals=%v", fake.Signed(), s.Refusals())
	}
}

func TestCustodySignsOnlyAClaimedSendAndNeverTwice(t *testing.T) {
	s, _ := newSvc(t)
	put(t, s, "q", Queued)
	fake := custody.NewFake(s)
	if _, err := fake.Sign("q"); err == nil {
		t.Error("queued but unclaimed must not sign")
	}
	_, _ = s.ClaimForSigning("q")
	a, err := fake.Sign("q")
	b, _ := fake.Sign("q")
	if err != nil || a != b || fake.Signed() != 1 {
		t.Errorf("retry must reuse the operation id: %q %q signed=%d", a, b, fake.Signed())
	}
}

// REQ-SSX-006: 100 parallel Pause and Cancel calls end in exactly one consistent state.
func TestConcurrentPauseAndCancelEndConsistently(t *testing.T) {
	for round := 0; round < 20; round++ {
		s, _ := newSvc(t)
		put(t, s, "r", HeldForCheck)
		var wg sync.WaitGroup
		for i := 0; i < 100; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				if i%2 == 0 {
					_, _ = s.Pause("r", Agent, "scam_check")
				} else {
					_, _ = s.Cancel("acct_1", "r", Customer, "customer")
				}
			}(i)
		}
		wg.Wait()
		final, _ := s.Get("r")
		if final.State != PausedScamCheck && final.State != Cancelled {
			t.Fatalf("round %d: inconsistent state %s", round, final.State)
		}
		// the log must be a single connected chain ending in the final state
		prev := State("")
		for _, row := range s.Log() {
			if row.From != prev {
				t.Fatalf("round %d: log breaks at %s -> %s (expected from %s)", round, row.From, row.To, prev)
			}
			prev = row.To
		}
		if prev != final.State {
			t.Fatalf("round %d: log ends at %s, send is %s", round, prev, final.State)
		}
	}
}

// REQ-SSX-007: every transition has a log row and an event with actor, reason and rule version.
func TestEveryTransitionIsLoggedAndPublished(t *testing.T) {
	s, _ := newSvc(t)
	s.Insert(Send{ID: "a", AccountID: "acct_1", RuleVersion: 2})
	s.Annotate("a", "high", []string{"large_amount"}, 2)
	for _, step := range []struct {
		to    State
		actor Actor
	}{{HeldForCheck, System}, {PausedScamCheck, Agent}, {AwaitingCallback, Rules}} {
		if _, err := s.Move("a", step.to, step.actor, "because", 0); err != nil {
			t.Fatal(err)
		}
	}
	log, events := s.Log(), s.Events()
	if len(log) != 4 || len(events) != 4 {
		t.Fatalf("log %d events %d, want 4 each", len(log), len(events))
	}
	for i, e := range events {
		if e.Topic != "transfers.send_state.v1" || e.AggregateVersion != int64(i+1) || e.Actor == "" || e.Reason == "" {
			t.Errorf("event %d incomplete: %+v", i, e)
		}
		if i > 0 && log[i].RuleVersion != 2 {
			t.Errorf("log row %d lost the rule version", i)
		}
	}
}

func TestDueFindsSendsPastTheirTimer(t *testing.T) {
	s, c := newSvc(t)
	put(t, s, "cool", CoolingOff)
	c.t = c.t.Add(119 * time.Second)
	if len(s.Due(CoolingOff, 120*time.Second)) != 0 {
		t.Error("not due at 119 s")
	}
	c.t = c.t.Add(time.Second)
	if got := s.Due(CoolingOff, 120*time.Second); len(got) != 1 || got[0] != "cool" {
		t.Errorf("due at 120 s: %v", got)
	}
}

func TestModelLoadsEveryTransitionAndGuard(t *testing.T) {
	m := model(t)
	if len(m.States) != 13 || len(m.Terminal) != 4 {
		t.Errorf("states %d terminal %d", len(m.States), len(m.Terminal))
	}
	tr, ok := m.Lookup(AwaitingCallback, Cancelled)
	if !ok || !tr.Allows(System) || tr.Guard == "" {
		t.Error("the hold-limit cancel by system must be in the table with a guard")
	}
}
