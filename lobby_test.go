package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLobby(t *testing.T) {
	host := &client{view: "host", out: make(chan update, 1)}
	tv := &client{view: "display", out: make(chan update, 1)}
	alice := &client{view: "player", out: make(chan update, 1)}
	bob := &client{view: "player", out: make(chan update, 1)}
	room := &lobby{clients: map[*client]bool{host: true, tv: true, alice: true, bob: true}}
	check := func(c *client, action, value string, allowed bool) {
		t.Helper()
		err := room.apply(c, command{Action: action, Value: value})
		if (err == "") != allowed {
			t.Fatalf("%s %s: allowed=%v, error=%q", c.view, action, allowed, err)
		}
	}
	check(host, "start", "", false)
	check(alice, "join", " Alice ", true)
	check(bob, "join", "alice", false)
	check(bob, "join", "Bob", true)
	check(alice, "test", "", true)
	check(tv, "start", "", false)
	check(bob, "remove", "Alice", false)
	room.publish(nil, "")
	token := alice.seat.token
	if token == "" || (<-alice.out).Token != token {
		t.Fatal("missing reconnect token")
	}
	for _, c := range []*client{host, tv, bob} {
		msg := <-c.out
		data, err := json.Marshal(msg)
		if err != nil || strings.Contains(string(data), token) {
			t.Fatal("private token exposed")
		}
		if len(msg.Players) != 2 || !msg.Players[0].Tested || !msg.Players[0].Online {
			t.Fatal("missing roster or test status")
		}
	}
	removed := bob.seat.token
	check(host, "remove", "Bob", true)
	check(bob, "resume", removed, false)
	check(alice, "start", "", false)
	check(host, "start", "", true)
	check(host, "remove", "Alice", false)
	check(bob, "join", "Bob", false)
	check(bob, "resume", "Alice", false)
	delete(room.clients, alice)
	room.publish(nil, "")
	if (<-host.out).Players[0].Online {
		t.Fatal("disconnected player shown online")
	}
	check(bob, "resume", token, true)
	if bob.seat != alice.seat || !bob.seat.Tested {
		t.Fatal("seat was not restored")
	}
}
