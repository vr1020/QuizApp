package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecoveryRestoresRosterAndRulingOnce(t *testing.T) {
	s := setupTable(t)
	s.port = "33171"
	s.address = "http://192.168.0.2:33171/"
	s.recoveryPath = filepath.Join(t.TempDir(), "active-game.json")
	s.authoring.Token = "external-generator-token"
	s.do(s.host, "start", "")
	s.specials[0] = false
	s.do(s.host, "pick", "0")
	s.do(s.host, "open", "")
	s.do(s.a, "buzz", "")
	oldTurn := s.game.Turn
	s.do(s.host, "correct", "")
	s.updateRecovery()

	raw, err := os.ReadFile(s.recoveryPath)
	if err != nil || strings.Contains(string(raw), s.authoring.Token) {
		t.Fatalf("checkpoint missing or included the generator token: %v", err)
	}
	checkpoint, err := readRecovery(s.recoveryPath)
	if err != nil || checkpoint == nil || checkpoint.Port != s.port {
		t.Fatalf("could not read checkpoint on the original port: %v", err)
	}

	room := &lobby{port: checkpoint.Port, recoveryPath: s.recoveryPath, addresses: []string{s.address}}
	if err := room.restore(*checkpoint); err != nil {
		t.Fatal(err)
	}
	alice := &client{view: "player"}
	if err := room.apply(alice, command{Action: "resume", Value: s.a.seat.token}); err != "" {
		t.Fatal(err)
	}
	room.apply(s.host, command{Action: "correct", Turn: oldTurn})
	if alice.seat.Score != 200 || room.game.Phase != "reveal" || room.address != s.address {
		t.Fatal("score, phase, or join address changed after restoring")
	}
	if err := room.apply(s.host, command{Action: "undo", Turn: room.game.Turn}); err != "" ||
		alice.seat.Score != 0 || room.game.Phase != "answering" || !room.game.tried[alice.seat] {
		t.Fatal("undo did not return to the recovered attempt")
	}
	if err := room.apply(s.host, command{Action: "newGame"}); err != "" {
		t.Fatal(err)
	}
	if room.locked || len(room.seats) != 0 {
		t.Fatal("starting a new game did not reset the roster")
	}
	if _, err := os.Stat(s.recoveryPath); !os.IsNotExist(err) {
		t.Fatal("starting over did not clear the saved session")
	}
}

func TestRecoveryLocksExpiredFinalResponses(t *testing.T) {
	s := setupTable(t)
	s.port = "33171"
	s.full = true
	s.do(s.host, "start", "")
	s.do(s.host, "end", "")
	s.do(s.host, "adjust", `{"name":"Alice","delta":500}`)
	s.do(s.host, "end", "")
	s.do(s.a, "finalWager", "100")
	if !s.final.startResponses(time.Now().Add(-time.Minute)) {
		t.Fatal("could not start final responses")
	}
	s.final.entries[0].response = "My saved response"
	s.game.transition(finalWrite)

	recovered := &lobby{}
	if err := recovered.restore(s.snapshot()); err != nil {
		t.Fatal(err)
	}
	recovered.resumeTimers()
	view := recovered.finalView(&client{seat: recovered.seats[0]}, time.Now())
	if recovered.game.Phase != finalReady || view.Personal.Response != "My saved response" || view.Personal.Wager != 100 {
		t.Fatal("recovery did not lock submissions with their saved response and wager")
	}
}
