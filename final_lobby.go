package main

import (
	"strconv"
	"strings"
	"time"
)

const (
	finalWager          = "finalWager"
	finalWrite          = "finalWrite"
	finalReady          = "finalReady"
	finalReveal         = "finalReveal"
	sampleFinalCategory = "World Geography"
)

var sampleFinalClue = clue{
	Text:   "Istanbul straddles this strait connecting the Black Sea to the Sea of Marmara.",
	Answer: "The Bosphorus",
}

type finalWagerStatus struct {
	Name      string `json:"name"`
	Submitted bool   `json:"submitted"`
}

type finalPersonalView struct {
	MaxWager int    `json:"maxWager"`
	Wager    int    `json:"wager"`
	Wagered  bool   `json:"wagered"`
	Response string `json:"response"`
}

type finalRevealView struct {
	Name     string `json:"name"`
	Response string `json:"response"`
	Wager    *int   `json:"wager,omitempty"`
	Correct  bool   `json:"correct"`
	Score    int    `json:"score"`
}

type finalView struct {
	Category   string             `json:"category"`
	Clue       string             `json:"clue,omitempty"`
	Answer     string             `json:"answer,omitempty"`
	Variants   []string           `json:"variants,omitempty"`
	Remaining  int64              `json:"remaining"`
	Statuses   []finalWagerStatus `json:"statuses"`
	Personal   *finalPersonalView `json:"personal,omitempty"`
	Reveal     *finalRevealView   `json:"reveal,omitempty"`
	LastReveal bool               `json:"lastReveal"`
}

func (l *lobby) beginFinal() bool {
	round := newFinalRound(l.seats)
	if len(round.entries) == 0 {
		return false
	}
	l.final = round
	l.last = nil
	l.game = game{}
	l.game.transition(finalWager)
	return true
}

func (l *lobby) playFinal(c *client, m command) string {
	round := l.final
	if round == nil || m.Turn != l.game.Turn {
		return ""
	}
	now := time.Now()
	switch m.Action {
	case "finalWager":
		amount, err := strconv.Atoi(m.Value)
		if err != nil {
			return "Enter a whole-dollar wager."
		}
		return round.setWager(c.seat, amount)
	case "finalResponse":
		return round.saveResponse(c.seat, m.Value, now)
	}
	if !l.controls(c) {
		return "Only the host can do that."
	}
	switch m.Action {
	case "finalStart":
		if l.game.Phase == finalWager && round.startResponses(now) {
			l.game.transition(finalWrite)
			l.scheduleFinalTimeout(round)
			return ""
		}
	case "finalReveal":
		if l.game.Phase == finalReady {
			l.game.transition(finalReveal)
			return ""
		}
	case "finalJudge":
		if l.game.Phase == finalReveal && (m.Value == "correct" || m.Value == "incorrect") &&
			round.judge(m.Value == "correct", now) {
			if round.entries[round.revealIndex].correct {
				l.playSound("correct")
			} else {
				l.playSound("incorrect")
			}
			l.game.transition(finalReveal)
			return ""
		}
	case "finalNext":
		if l.game.Phase == finalReveal && round.advanceReveal(now) {
			if round.revealIndex == len(round.entries) {
				l.finishGame()
			} else {
				l.game.transition(finalReveal)
			}
			return ""
		}
	}
	return "That action is unavailable."
}

func (l *lobby) scheduleFinalTimeout(round *finalRound) {
	time.AfterFunc(time.Until(round.deadline), func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.final == round && l.expireFinal(time.Now()) {
			l.playSound("timeout")
			l.updateRecovery()
			l.publish(nil, "")
		}
	})
}

func (l *lobby) expireFinal(now time.Time) bool {
	if l.game.Phase != finalWrite || now.Before(l.final.deadline) {
		return false
	}
	l.game.transition(finalReady)
	return true
}

func (l *lobby) finalView(c *client, now time.Time) *finalView {
	round := l.final
	content := l.content().Final
	host := l.controls(c)
	view := &finalView{Category: content.Category}
	for _, entry := range round.entries {
		view.Statuses = append(view.Statuses, finalWagerStatus{entry.player.Name, entry.wagered})
	}
	if entry := round.entry(c.seat); entry != nil {
		view.Personal = &finalPersonalView{entry.balance, entry.wager, entry.wagered, entry.response}
	}
	if l.game.Phase != finalWager {
		view.Clue = content.Clue.Text
	}
	if l.game.Phase == finalWrite {
		view.Remaining = max(0, round.deadline.Sub(now).Milliseconds())
	}
	if l.game.Phase == finalReady && host {
		view.Answer = content.Clue.Answer
	}
	if l.game.Phase == finalReveal {
		entry := &round.entries[round.revealIndex]
		view.Reveal = &finalRevealView{Name: entry.player.Name, Response: strings.TrimSpace(entry.response)}
		if entry.judged {
			wager := entry.wager
			view.Reveal.Wager = &wager
			view.Reveal.Correct = entry.correct
			view.Reveal.Score = entry.player.Score
		}
		if entry.judged || host {
			view.Answer = content.Clue.Answer
		}
		view.LastReveal = round.revealIndex == len(round.entries)-1
	}
	if host && view.Answer != "" {
		view.Variants = content.Clue.Variants
	}
	return view
}
