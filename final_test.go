package main

import (
	"strings"
	"testing"
	"time"
)

func TestFinalRound(t *testing.T) {
	leader := &player{Name: "Taylor", Score: 800}
	eligible := &player{Name: "Sam", Score: 400}
	zeroWager := &player{Name: "Jules", Score: 600}
	ineligible := &player{Name: "Alex", Score: 0}
	round := newFinalRound([]*player{leader, eligible, zeroWager, ineligible})
	now := time.Now()
	if len(round.entries) != 3 || round.entry(ineligible) != nil {
		t.Fatal("incorrect eligibility")
	}
	if round.setWager(ineligible, 0) == "" || round.setWager(eligible, -1) == "" || round.setWager(eligible, 401) == "" {
		t.Fatal("accepted an invalid wager")
	}
	if round.setWager(eligible, 0) != "" || round.setWager(eligible, 400) != "" ||
		round.setWager(leader, 500) != "" || !round.startResponses(now) {
		t.Fatal("could not start the final with valid wagers")
	}
	if round.setWager(eligible, 100) == "" || round.startResponses(now.Add(time.Second)) {
		t.Fatal("wager lock or deadline could be reset")
	}
	if round.saveResponse(eligible, "First draft", now) != "" ||
		round.saveResponse(eligible, "Latest draft", now.Add(29*time.Second)) != "" ||
		round.saveResponse(leader, "  ", now) != "" {
		t.Fatal("could not autosave during the response window")
	}
	if round.saveResponse(zeroWager, strings.Repeat("x", 301), now) == "" ||
		round.saveResponse(ineligible, "Attempt", now) == "" ||
		round.saveResponse(eligible, "Late draft", now.Add(finalDuration)) == "" {
		t.Fatal("accepted an invalid or late response")
	}
	if round.currentReveal(now) != nil || round.judge(true, now) {
		t.Fatal("revealed or judged before the deadline")
	}
	revealAt := now.Add(finalDuration)
	first := round.currentReveal(revealAt)
	if first == nil || first.player != eligible || first.response != "Latest draft" {
		t.Fatal("incorrect first reveal or saved draft")
	}
	if round.advanceReveal(revealAt) || !round.judge(true, revealAt) || round.judge(false, revealAt) ||
		eligible.Score != 800 || !round.advanceReveal(revealAt) {
		t.Fatal("incorrect scoring or reveal advancement")
	}
	second := round.currentReveal(revealAt)
	if second.player != zeroWager || second.wager != 0 || !round.judge(false, revealAt) || !round.advanceReveal(revealAt) {
		t.Fatal("missing wager should default to zero, with the original reveal order preserved")
	}
	if !round.judge(true, revealAt) || leader.Score != 300 ||
		!round.advanceReveal(revealAt) || round.currentReveal(revealAt) != nil {
		t.Fatal("blank response was not deducted or the round did not end")
	}
}

func TestFinalSkippedWithoutEligiblePlayers(t *testing.T) {
	round := newFinalRound([]*player{{Score: -200}, {Score: 0}})
	if round.startResponses(time.Now()) {
		t.Fatal("started the final with no eligible players")
	}
}
