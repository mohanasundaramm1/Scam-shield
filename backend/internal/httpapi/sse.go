package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

const pollEvery = 100 * time.Millisecond

// stream runs a server-sent-events loop. step is called every poll with the last event ID sent; it returns the events
// to send now. The stream ends when the client goes away. A comment line every 15 s keeps proxies from closing it.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, step func(last int) []sseEvent) {
	fl, ok := w.(http.Flusher)
	if !ok {
		fail(w, errCode("upstream_unavailable", "streaming not supported"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	fmt.Fprint(w, ": open\n\n") // a first byte, so proxies pass the headers on before the first event
	fl.Flush()
	last, _ := strconv.Atoi(r.Header.Get("Last-Event-ID"))
	tick, beat := time.NewTicker(pollEvery), time.NewTicker(15*time.Second)
	defer tick.Stop()
	defer beat.Stop()
	for {
		var evs []sseEvent
		s.readLocked(func() { evs = step(last) })
		for _, e := range evs {
			body, _ := json.Marshal(e.Data)
			fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.ID, e.Name, body)
			if e.ID > last {
				last = e.ID
			}
		}
		if len(evs) > 0 {
			fl.Flush()
		}
		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			fl.Flush()
		case <-tick.C:
		}
	}
}

type sseEvent struct {
	ID   int
	Name string
	Data any
}

// authOnce runs fn under the read lock before a stream starts; the caller has already checked the session.
func (s *Server) streamSession(w http.ResponseWriter, r *http.Request, roles ...string) (*session, bool) {
	sess, err := s.sessionFor(r, roles...)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	return sess, true
}

// sendEvents: one `state` event per state change of the send, numbered by how many changes it has had.
func (s *Server) sendEvents(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.streamSession(w, r, "customer")
	if !ok {
		return
	}
	id := r.PathValue("send_id")
	var owned bool
	s.readLocked(func() { _, err := s.ownSend(sess, id); owned = err == nil })
	if !owned {
		fail(w, errCode("not_found", "send not found"))
		return
	}
	s.stream(w, r, func(last int) []sseEvent {
		n := 0
		for _, e := range s.wf().Transfer.Events() {
			if e.SendID == id {
				n++
			}
		}
		if n <= last {
			return nil
		}
		x, err := s.wf().Transfer.Get(id)
		if err != nil {
			return nil
		}
		return []sseEvent{{n, "state", s.sendView(x, s.localeOf(sess.accountID))}}
	})
}

// threadEvents: every message after Last-Event-ID in order (id = message sequence), and a `typing` event when the
// last message is the customer's (the agent has not answered yet). Messages here are already validated and complete.
func (s *Server) threadEvents(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.streamSession(w, r, "customer")
	if !ok {
		return
	}
	thread := r.PathValue("thread_id")
	var owned bool
	s.readLocked(func() { _, err := s.ownSend(sess, sendOfThread(thread)); owned = err == nil })
	if !owned {
		fail(w, errCode("not_found", "thread not found"))
		return
	}
	typing := false
	s.stream(w, r, func(last int) []sseEvent {
		var out []sseEvent
		msgs := s.wf().Messages(sendOfThread(thread))
		for _, m := range msgs {
			if m.Seq > last {
				out = append(out, sseEvent{m.Seq, "message", messageView(m, thread)})
			}
		}
		now := len(msgs) > 0 && msgs[len(msgs)-1].Role == "customer"
		if now != typing && len(out) == 0 {
			typing = now
			out = append(out, sseEvent{last, "typing", map[string]bool{"typing": now}})
		} else if len(out) > 0 {
			typing = len(msgs) > 0 && msgs[len(msgs)-1].Role == "customer"
		}
		return out
	})
}

// labEvents: platform events for the lab panel, from the stand-in's outbox.
func (s *Server) labEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.streamSession(w, r, "lab_admin"); !ok {
		return
	}
	s.stream(w, r, func(last int) []sseEvent {
		var out []sseEvent
		s.syncStates()
		s.imu.Lock()
		for _, e := range s.feed {
			if e.Seq > last {
				out = append(out, sseEvent{e.Seq, "platform", e})
			}
		}
		s.imu.Unlock()
		return out
	})
}
