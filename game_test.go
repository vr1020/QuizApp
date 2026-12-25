package main

import (
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestBuzzRaceAndScoring(t *testing.T) {
	l := &lobby{}
	host := &client{view: "host"}
	alice, bob := &client{view: "player"}, &client{view: "player"}
	act := func(c *client, action, value string) {
		t.Helper()
		if err := l.apply(c, command{Turn: l.game.Turn, Action: action, Value: value}); err != "" {
			t.Fatal(action, err)
		}
	}
	act(alice, "join", "Alice")
	act(bob, "join", "Bob")
	act(host, "start", "")
	act(host, "choose", "Alice")
	l.specials = [squares]bool{} // The full board test covers Daily Doubles.
	act(host, "pick", "1")
	act(alice, "buzz", "")
	if l.game.Phase != "reading" {
		t.Fatal("early buzz accepted")
	}
	if l.apply(alice, command{Action: "open", Turn: l.game.Turn}) == "" {
		t.Fatal("player opened buzzing")
	}
	act(host, "open", "")
	buzz := command{Action: "buzz", Turn: l.game.Turn}
	var wg sync.WaitGroup
	for _, c := range []*client{alice, bob} {
		wg.Go(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.apply(c, buzz)
		})
	}
	wg.Wait()
	winner, other := alice, bob
	if l.game.Respondent == "Bob" {
		winner, other = bob, alice
	}
	if l.game.Phase != "answering" || len(l.game.tried) != 1 || !l.game.tried[winner.seat] {
		t.Fatal("expected a single winner")
	}
	l.game.deadline = time.Now().Add(-time.Second)
	ruling := command{Action: "incorrect", Turn: l.game.Turn}
	l.apply(host, ruling)
	l.apply(host, ruling)
	if winner.seat.Score != -400 || l.game.Control != "Alice" {
		t.Fatal("wrong deduction or control changed")
	}
	act(host, "open", "")
	rejoined := &client{view: "player"}
	act(rejoined, "resume", winner.seat.token)
	act(rejoined, "buzz", "")
	l.apply(other, buzz)
	if l.game.Phase != "open" {
		t.Fatal("repeat or stale buzz accepted")
	}
	act(other, "buzz", "")
	act(host, "correct", "")
	if other.seat.Score != 400 || l.game.Control != other.seat.Name || l.game.Phase != "reveal" {
		t.Fatal("missed award or control")
	}
	act(host, "next", "")
	if l.apply(host, command{Turn: l.game.Turn, Action: "pick", Value: "1"}) == "" {
		t.Fatal("square reused")
	}
	for i := range squares {
		if i == 1 {
			continue
		}
		act(host, "pick", strconv.Itoa(i))
		act(host, "close", "")
		act(host, "next", "")
	}
	if l.game.Phase != "finished" {
		t.Fatal("round did not finish")
	}
}

func TestPrivateAnswerAndLastMiss(t *testing.T) {
	l := &lobby{remoteToken: "paired"}
	remote := &client{view: "remote", remote: true}
	player := &client{view: "player"}
	l.apply(player, command{Action: "join", Value: "A"})
	l.apply(remote, command{Action: "start"})
	l.full = true
	l.apply(remote, command{Action: "end", Turn: l.game.Turn})
	l.specials[0] = false
	l.apply(remote, command{Action: "pick", Value: "0", Turn: l.game.Turn})
	answer := func(c *client) string {
		var msg update
		l.gameView(c, &msg)
		return msg.Answer
	}
	if answer(remote) != "Thames" || answer(player) != "" || answer(&client{view: "display"}) != "" || answer(&client{view: "host"}) != "" {
		t.Fatal("incorrect answer visibility")
	}
	l.apply(remote, command{Action: "open", Turn: l.game.Turn})
	l.apply(player, command{Action: "buzz", Turn: l.game.Turn})
	l.apply(remote, command{Action: "incorrect", Turn: l.game.Turn})
	if player.seat.Score != -400 || answer(player) != "Thames" {
		t.Fatal("last miss should deduct double value and reveal")
	}
}
