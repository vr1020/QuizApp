package main

import (
	"testing"
	"time"
)

func TestHostRemote(t *testing.T) {
	l := &lobby{address: "http://10.0.0.1:1234/", clients: make(map[*client]bool)}
	connect := func(view string) *client {
		c := &client{view: view, out: make(chan update, 8)}
		l.clients[c] = true
		return c
	}
	laptop, phone, other := connect("host"), connect("remote"), connect("remote")
	player, tv := connect("player"), connect("display")
	check := func(c *client, action, value string, allowed bool) {
		t.Helper()
		err := l.apply(c, command{Turn: l.game.Turn, Action: action, Value: value})
		if (err == "") != allowed {
			t.Fatalf("%s %s allowed=%v: %s", c.view, action, allowed, err)
		}
	}
	check(player, "join", "Sam", true)
	check(phone, "start", "", false)
	check(phone, "restore", "", false)
	check(laptop, "invite", "", true)
	expired := l.invite.code
	l.invite.expires = time.Now().Add(-time.Minute)
	check(phone, "pair", expired, false)
	check(laptop, "invite", "", true)
	code := l.invite.code
	l.publish(nil, "")
	for c := range l.clients {
		msg := <-c.out
		if (msg.PairQR != "") != (c == laptop) {
			t.Fatal("only laptop should receive the QR image")
		}
	}
	check(player, "pair", code, false)
	check(phone, "pair", code, true)
	check(other, "pair", code, false)
	check(laptop, "invite", "", false)
	check(phone, "revoke", "", false)
	check(phone, "remove", "Sam", true)
	check(player, "join", "Sam", true)
	check(phone, "format", "full", true)
	check(phone, "start", "", true)
	l.publish(nil, "")
	token := l.remoteToken
	if token == "" || token == code {
		t.Fatal("expected distinct remote credential")
	}
	for c := range l.clients {
		msg := <-c.out
		if !msg.Locked || msg.PairQR != "" || (msg.RemoteToken == token) != (c == phone) {
			t.Fatal("incorrect paired state")
		}
	}
	delete(l.clients, phone)
	check(other, "restore", code, false)
	check(other, "restore", token, true)
	check(other, "end", "", true)
	check(tv, "end", "", false)
	check(player, "end", "", false)
	l.publish(nil, "")
	if !(<-tv.out).Double {
		t.Fatal("display did not receive round")
	}
	check(laptop, "revoke", "", true)
	check(other, "end", "", false)
	check(other, "restore", token, false)
	check(laptop, "end", "", true)
	check(laptop, "invite", "", true)
	replacement := l.invite.code
	check(laptop, "cancel", "", true)
	check(other, "pair", replacement, false)
}
