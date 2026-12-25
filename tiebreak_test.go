package main

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestQuickTiebreakUsesOnlyTiedLeaders(t *testing.T) {
	s := setupTable(t)
	outsider := &client{view: "player"}
	s.do(outsider, "join", "Casey")
	s.do(s.host, "start", "")
	s.do(s.host, "adjust", `{"name":"Casey","delta":-200}`)
	s.do(s.host, "end", "")
	if s.tiebreak == nil || s.game.Phase != "reading" {
		t.Fatal("a tie for first should start sudden death")
	}
	s.do(s.host, "open", "")
	s.do(outsider, "buzz", "")
	var public, eligible update
	s.gameView(outsider, &public)
	s.gameView(s.a, &eligible)
	if s.game.Phase != "open" || public.CanBuzz || public.TiebreakEligible || public.Answer != "" ||
		!eligible.CanBuzz || !eligible.TiebreakEligible {
		t.Fatal("unexpected eligibility or premature answer")
	}
	s.do(s.a, "buzz", "")
	s.do(s.host, "incorrect", "")
	s.do(s.host, "open", "")
	s.do(s.a, "buzz", "")
	if s.game.Phase != "open" {
		t.Fatal("accepted a second attempt on the same clue")
	}
	s.do(s.b, "buzz", "")
	s.do(s.host, "correct", "")
	s.do(s.host, "next", "")
	if s.game.Phase != "finished" || s.game.Winner != "Bob" ||
		s.a.seat.Score != 0 || s.b.seat.Score != 0 {
		t.Fatal("sudden death should resolve the winner without changing scores")
	}
}

func TestFinalTiebreakExhaustionSharesWin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := setupTable(t)
		s.do(s.host, "format", "full")
		s.do(s.host, "start", "")
		s.do(s.host, "end", "")
		s.do(s.host, "adjust", `{"name":"Alice","delta":200}`)
		s.do(s.host, "adjust", `{"name":"Bob","delta":200}`)
		s.do(s.host, "end", "")
		s.do(s.host, "finalStart", "")
		time.Sleep(finalDuration)
		synctest.Wait()
		s.do(s.host, "finalReveal", "")
		for range 2 {
			s.do(s.host, "finalJudge", "incorrect")
			s.do(s.host, "finalNext", "")
		}

		for i, clue := range sampleTiebreakers {
			if s.tiebreak == nil || s.tiebreak.index != i || s.game.Text != clue.Text {
				t.Fatal("did not load the next spare clue")
			}
			s.do(s.host, "open", "")
			for _, seat := range []*client{s.a, s.b} {
				s.do(seat, "buzz", "")
				s.do(s.host, "incorrect", "")
				if seat == s.a {
					s.do(s.host, "open", "")
				}
			}
			if s.game.Phase != "reveal" {
				t.Fatal("clue did not close after both tied leaders missed")
			}
			s.do(s.host, "next", "")
		}
		if s.game.Phase != "finished" || s.game.Winner != "" || s.tiebreak != nil ||
			s.a.seat.Score != 200 || s.b.seat.Score != 200 {
			t.Fatal("both leaders should share the win after three clues")
		}
	})
}
