package main

import (
	"encoding/json"
	"strconv"
	"testing"
)

type table struct {
	*lobby
	t          *testing.T
	host, a, b *client
}

func setupTable(t *testing.T) *table {
	s := &table{lobby: &lobby{}, t: t, host: &client{view: "host"}, a: &client{view: "player"}, b: &client{view: "player"}}
	s.do(s.a, "join", "Alice")
	s.do(s.b, "join", "Bob")
	return s
}

func (s *table) do(c *client, action, value string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.apply(c, command{Action: action, Value: value, Turn: s.game.Turn}); err != "" {
		s.t.Fatal(action, err)
	}
}

func (s *table) reject(c *client, action, value string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.apply(c, command{Action: action, Value: value, Turn: s.game.Turn}) == "" {
		s.t.Fatal("unexpected acceptance", action, value)
	}
}

func TestFullGame(t *testing.T) {
	s := setupTable(t)
	s.do(s.host, "format", "full")
	s.do(s.host, "start", "")
	s.do(s.host, "choose", "Alice")
	for round := 1; round <= 2; round++ {
		specials := map[int]bool{}
		for i := range squares {
			s.do(s.host, "pick", strconv.Itoa(i))
			if s.game.Daily {
				if specials[i/rows] {
					t.Fatal("Daily Doubles share a category")
				}
				specials[i/rows] = true
				var guest, owner, host update
				s.gameView(s.b, &guest)
				s.gameView(s.a, &owner)
				s.gameView(s.host, &host)
				if guest.MaxWager != 0 || owner.MaxWager != round*1000 || host.Answer != "" || guest.Game.Text != "" {
					t.Fatal("wrong wager limits or premature clue")
				}
				s.reject(s.b, "wager", "100")
				s.reject(s.a, "wager", "4")
				s.reject(s.a, "wager", "10.5")
				s.reject(s.a, "wager", strconv.Itoa(round*1000+1))
				s.do(s.a, "wager", strconv.Itoa(round*1000))
				s.reject(s.a, "wager", "5")
				s.reject(s.host, "open", "")
				s.do(s.b, "buzz", "")
				s.do(s.host, "dailyReady", "")
				if s.game.Respondent != "Alice" {
					t.Fatal("wrong Daily Double player")
				}
				s.do(s.host, "incorrect", "")
				if s.game.Phase != "reveal" || s.game.Control != "Alice" {
					t.Fatal("Daily Double miss changed control")
				}
			} else {
				if s.game.Value != (i%rows+1)*round*200 {
					t.Fatal("incorrect square value")
				}
				s.do(s.host, "close", "")
			}
			s.do(s.host, "next", "")
		}
		if len(specials) != round {
			t.Fatal("wrong number of Daily Doubles")
		}
		if round == 1 && (!s.double || s.game.Control != "Alice") {
			t.Fatal("lowest player should start Double")
		}
	}
	if s.game.Phase != "finished" || s.a.seat.Score != -5000 {
		t.Fatal("wrong final standings")
	}
}

func TestCorrectionsAndEarlyExit(t *testing.T) {
	s := setupTable(t)
	s.do(s.host, "format", "full")
	s.do(s.host, "start", "")
	s.do(s.host, "choose", "Alice")
	s.do(s.host, "adjust", `{"name":"Alice","delta":2300}`)
	s.specials[3] = true
	s.do(s.host, "pick", "3")
	s.do(s.a, "wager", "2300")
	s.do(s.host, "dailyReady", "")
	s.do(s.host, "incorrect", "")
	s.reject(s.a, "undo", "")
	s.do(s.host, "undo", "")
	if s.a.seat.Score != 2300 || s.game.Phase != "answering" {
		t.Fatal("undo failed")
	}
	s.reject(s.host, "undo", "")
	s.do(s.host, "correct", "")
	s.do(s.host, "next", "")
	s.do(s.host, "end", "")
	if !s.double || s.game.Control != "Bob" || s.a.seat.Score != 4600 {
		t.Fatal("early advance failed")
	}
	s.reject(s.host, "choose", "Alice")
	s.do(s.host, "end", "")
	if s.game.Phase != finalWager {
		t.Fatal("expected final wagering")
	}
	q := setupTable(t)
	q.do(q.host, "start", "")
	q.do(q.host, "adjust", `{"name":"Alice","delta":200}`)
	q.do(q.host, "end", "")
	if q.game.Phase != "finished" || q.double {
		t.Fatal("quick game advanced to double")
	}
}

func TestPrivateBoardEditing(t *testing.T) {
	s := setupTable(t)
	s.reject(s.a, "edit", "")
	s.do(s.host, "edit", "")
	encode := func(b gameContent) string {
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	draft := sampleContent
	draft.Boards[0][0].Clues[0].Answer = " "
	s.reject(s.host, "save", encode(draft))
	draft.Boards[0][0].Clues[0] = draft.Boards[0][0].Clues[1]
	s.reject(s.host, "save", encode(draft))
	draft.Boards[0][0].Name = "Arithmetic"
	draft.Boards[0][0].Clues[0] = clue{Text: "What is 1+2?", Answer: "3"}
	s.do(s.host, "save", encode(draft))
	s.do(s.host, "start", "")
	s.reject(s.host, "edit", "")
	s.specials[0] = false
	s.do(s.host, "pick", "0")
	var msg update
	s.gameView(s.host, &msg)
	if msg.Game.Category != "Arithmetic" || msg.Game.Text != "What is 1+2?" || msg.Answer != "3" {
		t.Fatal("missing edits")
	}
}
