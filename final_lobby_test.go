package main

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestFinalLobbyPrivacyAndDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := setupTable(t)
		tv := &client{view: "display"}
		s.do(s.host, "format", "full")
		s.do(s.host, "start", "")
		s.do(s.host, "end", "")
		s.do(s.host, "adjust", `{"name":"Alice","delta":200}`)
		s.do(s.host, "adjust", `{"name":"Bob","delta":400}`)
		s.do(s.host, "end", "")
		view := func(c *client) *finalView {
			var msg update
			s.gameView(c, &msg)
			return msg.Final
		}
		s.do(s.a, "finalWager", "200")
		s.do(s.b, "finalWager", "400")
		if public := view(tv); public.Clue != "" || public.Answer != "" ||
			public.Personal != nil || !public.Statuses[0].Submitted {
			t.Fatal("wrong public wager view")
		}
		s.reject(s.a, "finalStart", "")
		s.do(s.host, "finalStart", "")
		s.do(s.a, "finalResponse", "Bosphorus")
		s.do(s.b, "finalResponse", "Black Sea")
		rejoined := &client{view: "player"}
		s.do(rejoined, "resume", s.a.seat.token)
		if own := view(rejoined).Personal; own == nil || own.Response != "Bosphorus" || own.Wager != 200 {
			t.Fatal("saved draft or wager was lost on reconnect")
		}
		if public, host := view(tv), view(s.host); public.Reveal != nil ||
			public.Clue == "" || host.Answer != "" || host.Reveal != nil || host.Personal != nil {
			t.Fatal("response or answer disclosed before the deadline")
		}
		s.reject(s.host, "finalReveal", "")
		time.Sleep(finalDuration)
		synctest.Wait()
		if s.game.Phase != finalReady {
			t.Fatal("server did not close submissions at the deadline")
		}
		s.reject(s.a, "finalResponse", "Late response")
		s.do(s.host, "finalReveal", "")
		if show := view(tv); show.Reveal.Name != "Alice" || show.Reveal.Response != "Bosphorus" ||
			show.Reveal.Wager != nil || show.Answer != "" {
			t.Fatal("wrong first public reveal")
		}
		s.reject(s.host, "finalNext", "")
		s.reject(s.a, "finalJudge", "correct")
		s.do(s.host, "finalJudge", "correct")
		s.reject(s.host, "finalJudge", "correct")
		if show := view(tv); show.Reveal.Wager == nil || *show.Reveal.Wager != 200 || show.Reveal.Score != 400 {
			t.Fatal("wager and score were not revealed after ruling")
		}
		s.do(s.host, "finalNext", "")
		s.do(s.host, "finalJudge", "incorrect")
		s.do(s.host, "finalNext", "")
		if s.game.Phase != "finished" || s.a.seat.Score != 400 || s.b.seat.Score != 0 {
			t.Fatal("incorrect standings after final")
		}
	})
}
