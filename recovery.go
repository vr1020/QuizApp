package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const recoveryVersion = 1

type savedSeat struct {
	Name   string
	Score  int
	Tested bool
	Token  string
}

type savedGame struct {
	State    game
	Index    int
	Deadline time.Time
	Tried    []string
	Exposed  bool
}

type savedRuling struct {
	Before   savedGame
	Player   string
	Delta    int
	Double   bool
	Specials [squares]bool
}

type savedFinalEntry struct {
	Player   string
	Balance  int
	Wager    int
	Wagered  bool
	Response string
	Judged   bool
	Correct  bool
}

type savedFinal struct {
	Entries     []savedFinalEntry
	Deadline    time.Time
	RevealIndex int
}

type savedTiebreak struct {
	Players []string
	Index   int
}

type recoveryState struct {
	Version     int
	Port        string
	Address     string
	Full        bool
	Double      bool
	Content     gameContent
	Seats       []savedSeat
	RemoteToken string
	Game        savedGame
	Specials    [squares]bool
	Ruling      *savedRuling
	Final       *savedFinal
	Tiebreak    *savedTiebreak
}

func recoveryFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "QuizNight", "active-game.json"), nil
}

func readRecovery(path string) (*recoveryState, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var saved recoveryState
	decoder := json.NewDecoder(io.LimitReader(file, 4<<20))
	if decoder.Decode(&saved) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, errors.New("the checkpoint is not valid JSON")
	}
	port, err := strconv.Atoi(saved.Port)
	if saved.Version != recoveryVersion || err != nil || port < 1 || port > 65535 {
		return nil, errors.New("unsupported checkpoint version or port")
	}
	return &saved, nil
}

func saveGameState(g game) savedGame {
	saved := savedGame{State: g, Index: g.index, Deadline: g.deadline, Exposed: g.exposed}
	for seat := range g.tried {
		saved.Tried = append(saved.Tried, seat.Name)
	}
	return saved
}

func (l *lobby) snapshot() recoveryState {
	s := recoveryState{
		Version: recoveryVersion, Port: l.port, Address: l.address, Full: l.full, Double: l.double,
		Content: *l.content(), RemoteToken: l.remoteToken, Game: saveGameState(l.game), Specials: l.specials,
	}
	for _, p := range l.seats {
		s.Seats = append(s.Seats, savedSeat{p.Name, p.Score, p.Tested, p.token})
	}
	if last := l.last; last != nil {
		s.Ruling = &savedRuling{saveGameState(last.before), last.player.Name, last.delta, last.double, last.specials}
	}
	if round := l.final; round != nil {
		s.Final = &savedFinal{Deadline: round.deadline, RevealIndex: round.revealIndex}
		for _, entry := range round.entries {
			s.Final.Entries = append(s.Final.Entries, savedFinalEntry{
				entry.player.Name, entry.balance, entry.wager, entry.wagered, entry.response, entry.judged, entry.correct,
			})
		}
	}
	if tie := l.tiebreak; tie != nil {
		s.Tiebreak = &savedTiebreak{Index: tie.index}
		for _, p := range tie.players {
			s.Tiebreak.Players = append(s.Tiebreak.Players, p.Name)
		}
	}
	return s
}

func restoreGameState(saved savedGame, seats map[string]*player) (game, error) {
	g := saved.State
	if saved.Index < 0 || saved.Index >= squares {
		return game{}, errors.New("invalid clue index")
	}
	if g.Phase == "answering" && (seats[g.Respondent] == nil || saved.Deadline.IsZero()) {
		return game{}, errors.New("invalid active response")
	}
	if g.Control != "" && seats[g.Control] == nil {
		return game{}, errors.New("invalid board control")
	}
	g.index, g.deadline, g.exposed = saved.Index, saved.Deadline, saved.Exposed
	g.tried = make(map[*player]bool)
	for _, name := range saved.Tried {
		if seats[name] == nil {
			return game{}, errors.New("invalid buzz history")
		}
		g.tried[seats[name]] = true
	}
	return g, nil
}

func (l *lobby) restore(s recoveryState) error {
	if message := s.Content.validate(s.Full); message != "" {
		return errors.New(message)
	}
	if len(s.Seats) == 0 {
		return errors.New("checkpoint has no players")
	}
	seats := make(map[string]*player)
	names, tokens := make(map[string]bool), make(map[string]bool)
	var roster []*player
	for _, item := range s.Seats {
		name := strings.ToLower(item.Name)
		if !validText(item.Name, 24) || item.Token == "" || names[name] || tokens[item.Token] {
			return errors.New("invalid player seats")
		}
		p := &player{Name: item.Name, Score: item.Score, Tested: item.Tested, token: item.Token}
		seats[p.Name] = p
		roster = append(roster, p)
		names[name], tokens[item.Token] = true, true
	}

	g, err := restoreGameState(s.Game, seats)
	if err != nil {
		return err
	}
	switch g.Phase {
	case finalWager, finalWrite, finalReady, finalReveal:
		if s.Final == nil || s.Tiebreak != nil || !s.Full || !s.Double ||
			(g.Phase != finalWager && s.Final.Deadline.IsZero()) {
			return errors.New("invalid final round")
		}
	case "board", "wager", "reading", "open", "answering", "reveal":
		if s.Final != nil || (s.Tiebreak == nil && seats[g.Control] == nil) {
			return errors.New("invalid board state")
		}
	default:
		return errors.New("invalid game phase")
	}

	var final *finalRound
	if saved := s.Final; saved != nil {
		if saved.RevealIndex < 0 || saved.RevealIndex >= len(saved.Entries) {
			return errors.New("invalid final reveal position")
		}
		final = &finalRound{deadline: saved.Deadline, revealIndex: saved.RevealIndex}
		for _, entry := range saved.Entries {
			p := seats[entry.Player]
			if p == nil || final.entry(p) != nil || entry.Balance <= 0 || entry.Wager < 0 || entry.Wager > entry.Balance {
				return errors.New("invalid final entry")
			}
			final.entries = append(final.entries, finalEntry{
				p, entry.Balance, entry.Wager, entry.Wagered, entry.Response, entry.Judged, entry.Correct,
			})
		}
	}

	var tie *tiebreak
	if saved := s.Tiebreak; saved != nil {
		if saved.Index < 0 || saved.Index >= tiebreakerCount || len(saved.Players) < 2 ||
			(g.Phase != "reading" && g.Phase != "open" && g.Phase != "answering" && g.Phase != "reveal") {
			return errors.New("invalid tiebreaker")
		}
		tie = &tiebreak{index: saved.Index}
		for _, name := range saved.Players {
			if seats[name] == nil {
				return errors.New("invalid tied player")
			}
			tie.players = append(tie.players, seats[name])
		}
	}

	var last *ruling
	if saved := s.Ruling; saved != nil {
		before, err := restoreGameState(saved.Before, seats)
		if err != nil || before.Phase != "answering" || seats[saved.Player] == nil || s.Final != nil {
			return errors.New("invalid previous ruling")
		}
		last = &ruling{before, seats[saved.Player], saved.Delta, saved.Double, saved.Specials}
	}

	g.transition(g.Phase)
	l.seats, l.game, l.final, l.tiebreak, l.last = roster, g, final, tie, last
	l.customContent, l.specials, l.remoteToken = &s.Content, s.Specials, s.RemoteToken
	l.full, l.double, l.locked, l.recovered = s.Full, s.Double, true, true
	for _, address := range l.addresses {
		if address == s.Address {
			l.address = address
			break
		}
	}
	return nil
}

func (l *lobby) resumeTimers() {
	switch l.game.Phase {
	case "answering":
		if time.Now().Before(l.game.deadline) {
			l.scheduleAnswerTimeout()
		}
	case finalWrite:
		if !l.expireFinal(time.Now()) {
			l.scheduleFinalTimeout(l.final)
		}
	}
}

func (l *lobby) updateRecovery() {
	if l.recoveryPath == "" {
		return
	}
	var err error
	if l.game.Phase == "finished" {
		err = l.clearRecovery()
	} else {
		err = writeRecovery(l.recoveryPath, l.snapshot())
	}
	if err != nil {
		l.recoveryWarning = "Could not update game recovery. Keep Quiz Night running to retain this game."
	} else {
		l.recoveryWarning = ""
	}
}

func (l *lobby) clearRecovery() error {
	if l.recoveryPath == "" {
		return nil
	}
	if err := os.Remove(l.recoveryPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (l *lobby) newGame() string {
	if err := l.clearRecovery(); err != nil {
		return "Could not clear the old game checkpoint. Check the host's storage before starting over."
	}
	l.seats, l.customContent, l.final, l.tiebreak, l.last = nil, nil, nil, nil, nil
	l.game, l.specials = game{}, [squares]bool{}
	l.locked, l.double, l.recovered = false, false, false
	l.full = true
	l.remoteToken, l.invite, l.sound = "", invitation{}, nil
	l.recoveryWarning = ""
	for c := range l.clients {
		c.seat, c.remote, c.editing = nil, false, false
	}
	return ""
}

func writeRecovery(path string, saved recoveryState) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".quiz-night-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	err = json.NewEncoder(temp).Encode(saved)
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil || closeErr != nil {
		return fmt.Errorf("could not write checkpoint: %w", errors.Join(err, closeErr))
	}
	return os.Rename(temp.Name(), path)
}
