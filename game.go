package main

import (
	"crypto/rand"
	"encoding/json"
	random "math/rand/v2"
	"slices"
	"strconv"
	"time"
)

type game struct {
	Phase      string          `json:"phase"`
	Turn       string          `json:"turn"`
	Control    string          `json:"control"`
	Categories [columns]string `json:"categories"`
	Used       [squares]bool   `json:"used"`
	Category   string          `json:"category"`
	Daily      bool            `json:"daily"`
	Value      int             `json:"value"`
	Text       string          `json:"text"`
	Respondent string          `json:"respondent"`
	Result     string          `json:"result"`
	Remaining  int64           `json:"remaining"`
	Winner     string          `json:"winner,omitempty"`
	index      int
	deadline   time.Time
	tried      map[*player]bool
	exposed    bool
}

type ruling struct {
	before   game
	player   *player
	delta    int
	double   bool
	specials [squares]bool
}

func (g *game) transition(phase string) {
	g.Phase = phase
	// A fresh ID prevents stale buzzes and repeated rulings.
	g.Turn = rand.Text()
}

func (l *lobby) content() *gameContent {
	if l.customContent == nil {
		return &sampleContent
	}
	return l.customContent
}

func (l *lobby) board() *board {
	if l.double {
		return &l.content().Boards[1]
	}
	return &l.content().Boards[0]
}

func (l *lobby) currentClue() clue {
	if l.tiebreak != nil {
		return l.content().Tiebreakers[l.tiebreak.index]
	}
	i := l.game.index
	return l.board()[i/rows].Clues[i%rows]
}

func (l *lobby) lowest() *player {
	low := l.seats[0]
	for _, p := range l.seats {
		if p.Score < low.Score {
			low = p
		}
	}
	return low
}

func (l *lobby) startGame() {
	l.locked = true
	l.beginRound(false)
}

func (l *lobby) beginRound(double bool) {
	l.double = double
	g := game{}
	count := 1
	if double {
		count = 2
		g.Control = l.lowest().Name
	} else {
		g.Control = l.seats[random.IntN(len(l.seats))].Name
	}
	for i, cat := range l.board() {
		g.Categories[i] = cat.Name
	}
	l.specials = [squares]bool{}
	for _, col := range random.Perm(columns)[:count] {
		l.specials[col*rows+random.IntN(rows)] = true
	}
	g.transition("board")
	l.game = g
}

func (l *lobby) endRound() {
	if l.full && !l.double {
		l.beginRound(true)
		return
	}
	if l.full && l.beginFinal() {
		return
	}
	l.finishGame()
}

func (l *lobby) finishGame() {
	l.last = nil
	l.final = nil
	leaders := l.leaders()
	if len(leaders) > 1 {
		l.startTiebreak(leaders)
		return
	}
	l.showStandings("")
}

func (l *lobby) showStandings(winner string) {
	l.last = nil
	l.tiebreak = nil
	l.game = game{Winner: winner}
	l.game.transition("finished")
}

func (l *lobby) controls(c *client) bool {
	return c.remote || (c.view == "host" && l.remoteToken == "")
}

func (l *lobby) step() int {
	if l.double {
		return 400
	}
	return 200
}

func (l *lobby) pick(i int) {
	g := &l.game
	l.last = nil
	g.index = i
	g.Category = g.Categories[i/rows]
	g.Daily = l.specials[i]
	if g.Daily {
		g.transition("wager")
		return
	}
	g.Value = l.step() * (i%rows + 1)
	g.Text = l.currentClue().Text
	g.tried = make(map[*player]bool)
	g.transition("reading")
}

func (g *game) answer(name string) {
	g.Respondent = name
	g.deadline = time.Now().Add(5 * time.Second)
	g.transition("answering")
}

func (l *lobby) startAnswer(name string) {
	l.game.answer(name)
	l.scheduleAnswerTimeout()
}

func (l *lobby) scheduleAnswerTimeout() {
	turn := l.game.Turn
	time.AfterFunc(time.Until(l.game.deadline), func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.game.Phase == "answering" && l.game.Turn == turn {
			l.playSound("timeout")
			l.publish(nil, "")
		}
	})
}

func (l *lobby) rule(action string) {
	g := &l.game
	for _, p := range l.seats {
		if p.Name != g.Respondent {
			continue
		}
		delta := g.Value
		if action == "incorrect" {
			delta = -delta
		}
		l.last = &ruling{before: *g, player: p, delta: delta, double: l.double, specials: l.specials}
		p.Score += delta
		g.Result = action
		l.playSound(action)
		if action == "correct" {
			g.Control = p.Name
		}
		if action == "incorrect" && !g.Daily && !g.exposed && l.hasBuzzers() {
			g.transition("reading")
		} else {
			g.transition("reveal")
		}
		return
	}
}

func (l *lobby) undo() {
	last := l.last
	last.player.Score -= last.delta
	l.double, l.specials = last.double, last.specials
	g := last.before
	// Once an answer has been public, a correction cannot reopen that clue.
	g.exposed = g.exposed || l.game.Phase != "reading"
	l.game = g
	l.startAnswer(g.Respondent)
	l.last = nil
}

func (l *lobby) adjust(value string) string {
	var change struct {
		Name  string
		Delta int
	}
	if json.Unmarshal([]byte(value), &change) == nil && change.Delta != 0 && change.Delta >= -1000000 && change.Delta <= 1000000 {
		for _, p := range l.seats {
			if p.Name == change.Name {
				var previousLeaders []*player
				if l.game.Phase == "finished" {
					previousLeaders = l.leaders()
				}
				p.Score += change.Delta
				if previousLeaders != nil && !slices.Equal(previousLeaders, l.leaders()) {
					l.finishGame()
					return ""
				}
				if l.double && l.game.Phase == "board" && l.game.Used == [squares]bool{} {
					l.game.Control = l.lowest().Name
				}
				l.game.transition(l.game.Phase)
				return ""
			}
		}
	}
	return "Choose a player and a whole-dollar adjustment up to $1,000,000."
}

func (l *lobby) play(c *client, m command) string {
	g := &l.game
	if !l.locked || m.Turn != g.Turn {
		return ""
	}
	if m.Action == "buzz" {
		if g.Phase == "open" && l.canBuzz(c.seat) {
			g.tried[c.seat] = true
			l.startAnswer(c.seat.Name)
			l.playSound("buzz")
		}
		return ""
	}
	if m.Action == "wager" {
		if g.Phase != "wager" || c.seat == nil || c.seat.Name != g.Control {
			return "Only the selecting player can wager."
		}
		amount, err := strconv.Atoi(m.Value)
		if err != nil || amount < 5 || amount > max(c.seat.Score, l.step()*rows) {
			return "Enter a whole-dollar wager within the limits."
		}
		g.Value = amount
		g.Text = l.currentClue().Text
		g.transition("reading")
		return ""
	}
	if !l.controls(c) {
		return "Only the host can do that."
	}
	switch m.Action {
	case "adjust":
		if l.tiebreak == nil && (g.Phase == "board" || g.Phase == "finished" || g.Phase == "reveal") {
			return l.adjust(m.Value)
		}
	case "undo":
		if l.last != nil {
			l.undo()
			return ""
		}
	case "end":
		if g.Phase == "board" {
			l.last = nil
			l.endRound()
			return ""
		}
	case "choose":
		if g.Phase == "board" && g.Used == [squares]bool{} {
			for _, p := range l.seats {
				if p.Name == m.Value && (!l.double || p.Score == l.lowest().Score) {
					g.Control = p.Name
					return ""
				}
			}
		}
	case "pick":
		i, err := strconv.Atoi(m.Value)
		if g.Phase == "board" && err == nil && i >= 0 && i < squares && !g.Used[i] {
			l.pick(i)
			return ""
		}
	case "dailyReady":
		if g.Phase == "reading" && g.Daily {
			l.startAnswer(g.Control)
			return ""
		}
	case "open":
		if g.Phase == "reading" && !g.Daily && l.hasBuzzers() {
			l.last = nil
			g.Respondent = ""
			g.Result = ""
			g.transition("open")
			return ""
		}
	case "correct", "incorrect":
		if g.Phase == "answering" {
			l.rule(m.Action)
			return ""
		}
	case "close":
		if !g.Daily && (g.Phase == "reading" || g.Phase == "open") {
			g.transition("reveal")
			return ""
		}
	case "next":
		if g.Phase == "reveal" {
			if l.tiebreak != nil {
				l.nextTiebreak()
				return ""
			}
			g.Used[g.index] = true
			*g = game{Control: g.Control, Used: g.Used, Categories: g.Categories}
			for _, used := range g.Used {
				if !used {
					g.transition("board")
					return ""
				}
			}
			l.endRound()
			return ""
		}
	}
	return "That action is unavailable."
}

func (l *lobby) gameView(c *client, msg *update) {
	if l.final != nil {
		msg.Game = &game{Phase: l.game.Phase, Turn: l.game.Turn}
		msg.Final = l.finalView(c, time.Now())
		return
	}
	g := l.game
	if g.Phase == "answering" {
		g.Remaining = max(0, time.Until(g.deadline).Milliseconds())
	}
	if g.Phase == "wager" && c.seat != nil && c.seat.Name == g.Control {
		msg.MaxWager = max(c.seat.Score, l.step()*rows)
	}
	msg.Game = &g
	msg.CanUndo = l.controls(c) && l.last != nil
	msg.CanBuzz = g.Phase == "open" && l.canBuzz(c.seat)
	if l.tiebreak != nil {
		msg.Tiebreak = l.tiebreak.index + 1
		msg.TiebreakEligible = slices.Contains(l.tiebreak.players, c.seat)
		msg.LastTiebreak = msg.Tiebreak == tiebreakerCount
	}
	if g.Phase == "reveal" || (l.controls(c) && g.Text != "") {
		clue := l.currentClue()
		msg.Answer = clue.Answer
		if l.controls(c) {
			msg.Variants = clue.Variants
		}
	}
}
