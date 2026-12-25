package main

import (
	"crypto/rand"
	random "math/rand/v2"
	"strconv"
	"time"
)

type clue struct{ text, answer string }

var capitals = [...]clue{
	{"The Eiffel Tower stands in this capital on the Seine.", "Paris"},
	{"Queen Victoria selected this city as the capital of the Province of Canada in 1857.", "Ottawa"},
	{"This planned capital lies between Sydney and Melbourne.", "Canberra"},
	{"The Hallgrímskirkja church towers over this northernmost national capital of a sovereign state.", "Reykjavík"},
	{"This Bhutanese capital sits in the valley of the Wang Chhu river.", "Thimphu"},
}

type game struct {
	Phase      string              `json:"phase"`
	Turn       string              `json:"turn"`
	Control    string              `json:"control"`
	Used       [len(capitals)]bool `json:"used"`
	Value      int                 `json:"value"`
	Text       string              `json:"text"`
	Respondent string              `json:"respondent"`
	Result     string              `json:"result"`
	Remaining  int64               `json:"remaining"`
	index      int
	deadline   time.Time
	tried      map[*player]bool
}

func (g *game) transition(phase string) {
	g.Phase = phase
	// A new ID for every transition also distinguishes successive buzz windows.
	g.Turn = rand.Text()
}

func (l *lobby) startGame() {
	l.locked = true
	l.game.Control = l.seats[random.IntN(len(l.seats))].Name
	l.game.transition("board")
}

func (l *lobby) controls(c *client) bool {
	return c.remote || (c.view == "host" && l.remoteToken == "")
}

func (l *lobby) play(c *client, m command) string {
	g := &l.game
	if !l.locked || m.Turn != g.Turn {
		return ""
	}
	if m.Action == "buzz" {
		if g.Phase == "open" && c.seat != nil && !g.tried[c.seat] {
			g.tried[c.seat] = true
			g.Respondent = c.seat.Name
			g.deadline = time.Now().Add(5 * time.Second)
			g.transition("answering")
		}
		return ""
	}
	if !l.controls(c) {
		return "Only the host can do that."
	}
	switch m.Action {
	case "choose":
		if g.Phase == "board" && g.Used == [len(capitals)]bool{} {
			for _, p := range l.seats {
				if p.Name == m.Value {
					g.Control = p.Name
					return ""
				}
			}
		}
	case "pick":
		i, err := strconv.Atoi(m.Value)
		if g.Phase == "board" && err == nil && i >= 0 && i < len(capitals) && !g.Used[i] {
			g.index = i
			g.Value = 200 * (i + 1)
			if l.double {
				g.Value *= 2
			}
			g.Text = capitals[i].text
			g.tried = make(map[*player]bool)
			g.transition("reading")
			return ""
		}
	case "open":
		if g.Phase == "reading" && len(g.tried) < len(l.seats) {
			g.Respondent = ""
			g.Result = ""
			g.transition("open")
			return ""
		}
	case "correct", "incorrect":
		if g.Phase != "answering" {
			break
		}
		for _, p := range l.seats {
			if p.Name != g.Respondent {
				continue
			}
			g.Result = m.Action
			if m.Action == "correct" {
				p.Score += g.Value
				g.Control = p.Name
			} else {
				p.Score -= g.Value
				if len(g.tried) < len(l.seats) {
					g.transition("reading")
					return ""
				}
			}
			g.transition("reveal")
			return ""
		}
	case "close":
		if g.Phase == "reading" || g.Phase == "open" {
			g.transition("reveal")
			return ""
		}
	case "next":
		if g.Phase == "reveal" {
			g.Used[g.index] = true
			*g = game{Control: g.Control, Used: g.Used}
			for _, used := range g.Used {
				if !used {
					g.transition("board")
					return ""
				}
			}
			g.transition("finished")
			return ""
		}
	}
	return "That action is unavailable."
}

func (l *lobby) gameView(c *client, msg *update) {
	g := l.game
	if g.Phase == "answering" {
		g.Remaining = max(0, time.Until(g.deadline).Milliseconds())
	}
	msg.Game = &g
	msg.CanBuzz = g.Phase == "open" && c.seat != nil && !g.tried[c.seat]
	if g.Phase == "reveal" || (l.controls(c) && g.Text != "") {
		msg.Answer = capitals[g.index].answer
	}
}
