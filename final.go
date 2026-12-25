package main

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	finalDuration      = 30 * time.Second
	finalResponseLimit = 300
)

type finalEntry struct {
	player   *player
	balance  int
	wager    int
	wagered  bool
	response string
	judged   bool
	correct  bool
}

type finalRound struct {
	entries     []finalEntry
	deadline    time.Time
	revealIndex int
}

// Freeze eligibility, wager limits and reveal order before any final scoring.
func newFinalRound(seats []*player) *finalRound {
	round := &finalRound{}
	for _, seat := range seats {
		if seat.Score > 0 {
			round.entries = append(round.entries, finalEntry{player: seat, balance: seat.Score})
		}
	}
	sort.SliceStable(round.entries, func(i, j int) bool {
		return round.entries[i].balance < round.entries[j].balance
	})
	return round
}

func (f *finalRound) entry(seat *player) *finalEntry {
	for i := range f.entries {
		if f.entries[i].player == seat {
			return &f.entries[i]
		}
	}
	return nil
}

func (f *finalRound) setWager(seat *player, amount int) string {
	if !f.deadline.IsZero() {
		return "Wagers are locked."
	}
	entry := f.entry(seat)
	if entry == nil {
		return "Only players with positive scores can wager."
	}
	if amount < 0 || amount > entry.balance {
		return "Enter a wager from zero through your score."
	}
	entry.wager = amount
	entry.wagered = true
	return ""
}

// Any missing wagers default to zero when the host starts the clue.
func (f *finalRound) startResponses(now time.Time) bool {
	if len(f.entries) == 0 || !f.deadline.IsZero() {
		return false
	}
	f.deadline = now.Add(finalDuration)
	return true
}

func (f *finalRound) saveResponse(seat *player, response string, now time.Time) string {
	if f.deadline.IsZero() || !now.Before(f.deadline) {
		return "Responses are closed."
	}
	entry := f.entry(seat)
	if entry == nil {
		return "You are not eligible for the final."
	}
	if utf8.RuneCountInString(response) > finalResponseLimit {
		return "Keep your response within 300 characters."
	}
	entry.response = response
	return ""
}

func (f *finalRound) currentReveal(now time.Time) *finalEntry {
	if f.deadline.IsZero() || now.Before(f.deadline) || f.revealIndex >= len(f.entries) {
		return nil
	}
	return &f.entries[f.revealIndex]
}

func (f *finalRound) judge(correct bool, now time.Time) bool {
	entry := f.currentReveal(now)
	if entry == nil || entry.judged {
		return false
	}
	entry.correct = correct && strings.TrimSpace(entry.response) != ""
	entry.judged = true
	if entry.correct {
		entry.player.Score += entry.wager
	} else {
		entry.player.Score -= entry.wager
	}
	return true
}

func (f *finalRound) advanceReveal(now time.Time) bool {
	entry := f.currentReveal(now)
	if entry == nil || !entry.judged {
		return false
	}
	f.revealIndex++
	return true
}
