package main

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestAcceptedBuzzAndTimeoutSendDisplayCues(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := setupTable(t)
		s.do(s.host, "start", "")
		s.specials[0] = false
		s.do(s.host, "pick", "0")
		s.do(s.host, "open", "")
		s.do(s.a, "buzz", "")
		s.mu.Lock()
		accepted := s.sound
		s.mu.Unlock()
		s.do(s.b, "buzz", "")
		s.mu.Lock()
		unchanged := s.sound == accepted
		s.mu.Unlock()
		if accepted == nil || accepted.Kind != "buzz" || !unchanged {
			t.Fatal("only the accepted buzz should publish a cue")
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if s.sound.Kind != "timeout" || s.game.Phase != "answering" {
			t.Fatal("timeout should play a cue and let the host rule")
		}
		tv := &client{view: "display", out: make(chan update, 1)}
		s.a.out = make(chan update, 1)
		s.clients = map[*client]bool{tv: true, s.a: true}
		s.publish(nil, "")
		if (<-tv.out).Sound.Kind != "timeout" || (<-s.a.out).Sound != nil {
			t.Fatal("sound events should be delivered to the display only")
		}
		s.do(s.host, "correct", "")
		if s.sound.Kind != "correct" {
			t.Fatal("correct ruling did not publish a cue")
		}
	})
}
