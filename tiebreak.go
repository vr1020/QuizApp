package main

import "slices"

var sampleTiebreakers = [tiebreakerCount]clue{
	{Text: "This is the only planet in our solar system named for a Roman goddess.", Answer: "Venus"},
	{Text: "This South American country has both Caribbean and Pacific coastlines and a capital named Bogotá.", Answer: "Colombia"},
	{Text: "This is the only U.S. state whose name has one syllable.", Answer: "Maine"},
}

type tiebreak struct {
	players []*player
	index   int
}

func (l *lobby) leaders() []*player {
	if len(l.seats) == 0 {
		return nil
	}
	high := l.seats[0].Score
	var leaders []*player
	for _, seat := range l.seats {
		if seat.Score > high {
			high = seat.Score
			leaders = leaders[:0]
		}
		if seat.Score == high {
			leaders = append(leaders, seat)
		}
	}
	return leaders
}

func (l *lobby) startTiebreak(leaders []*player) {
	l.tiebreak = &tiebreak{players: leaders}
	l.readTiebreakClue()
}

func (l *lobby) readTiebreakClue() {
	l.last = nil
	l.game = game{
		Category: "Sudden death",
		Text:     l.currentClue().Text,
		tried:    make(map[*player]bool),
	}
	l.game.transition("reading")
}

func (l *lobby) nextTiebreak() {
	if l.game.Result == "correct" {
		l.showStandings(l.game.Respondent)
		return
	}
	l.tiebreak.index++
	if l.tiebreak.index == tiebreakerCount {
		l.showStandings("")
		return
	}
	l.readTiebreakClue()
}

func (l *lobby) canBuzz(seat *player) bool {
	return seat != nil && !l.game.tried[seat] &&
		(l.tiebreak == nil || slices.Contains(l.tiebreak.players, seat))
}

func (l *lobby) hasBuzzers() bool {
	players := l.seats
	if l.tiebreak != nil {
		players = l.tiebreak.players
	}
	return len(l.game.tried) < len(players)
}
