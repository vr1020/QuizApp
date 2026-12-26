package main

import (
	"crypto/rand"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"github.com/skip2/go-qrcode"
)

type player struct {
	Score  int    `json:"score"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
	Tested bool   `json:"tested"`
	token  string
}
type state struct {
	Players []player `json:"players"`
	Locked  bool     `json:"locked"`
	Address string   `json:"address"`
	Double  bool     `json:"double"`
}
type update struct {
	Recovered        bool         `json:"recovered,omitempty"`
	RecoveryWarning  string       `json:"recoveryWarning,omitempty"`
	Sound            *soundCue    `json:"sound,omitempty"`
	AuthoringURL     string       `json:"authoringURL,omitempty"`
	Variants         []string     `json:"variants,omitempty"`
	Tiebreak         int          `json:"tiebreak,omitempty"`
	TiebreakEligible bool         `json:"tiebreakEligible,omitempty"`
	LastTiebreak     bool         `json:"lastTiebreak,omitempty"`
	Final            *finalView   `json:"final,omitempty"`
	Draft            *gameContent `json:"draft,omitempty"`
	Full             bool         `json:"full"`
	CanUndo          bool         `json:"canUndo"`
	MaxWager         int          `json:"maxWager,omitempty"`
	state
	Game         *game    `json:"game,omitempty"`
	CanBuzz      bool     `json:"canBuzz"`
	Answer       string   `json:"answer,omitempty"`
	Addresses    []string `json:"addresses,omitempty"`
	You          string   `json:"you,omitempty"`
	Token        string   `json:"token,omitempty"`
	Error        string   `json:"error,omitempty"`
	PairQR       string   `json:"pairQR,omitempty"`
	Paired       bool     `json:"paired,omitempty"`
	RemoteOnline bool     `json:"remoteOnline,omitempty"`
	RemoteToken  string   `json:"remoteToken,omitempty"`
}
type command struct {
	Turn   string `json:"turn"`
	Action string `json:"action"`
	Value  string `json:"value"`
}
type client struct {
	editing bool
	view    string
	seat    *player
	remote  bool
	out     chan update
}
type lobby struct {
	port            string
	recoveryPath    string
	recovered       bool
	recoveryWarning string
	sound           *soundCue
	authoring       authoringConfig
	authoringBusy   bool
	tiebreak        *tiebreak
	final           *finalRound
	customContent   *gameContent
	full            bool
	specials        [squares]bool
	last            *ruling
	game            game
	mu              sync.Mutex
	clients         map[*client]bool
	seats           []*player
	addresses       []string
	address         string
	locked          bool
	double          bool
	invite          invitation
	remoteToken     string
}

func newLobby(port string) *lobby {
	l := &lobby{clients: make(map[*client]bool), full: true, port: port}
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err == nil && ip.To4() != nil && ip.IsPrivate() {
				l.addresses = append(l.addresses, "http://"+net.JoinHostPort(ip.String(), port)+"/")
			}
		}
	}
	if len(l.addresses) > 0 {
		l.address = l.addresses[0]
	}
	return l
}

func (l *lobby) qr(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	address := l.address
	l.mu.Unlock()
	if address == "" {
		http.NotFound(w, r)
		return
	}
	png, err := qrcode.Encode(address, qrcode.Medium, 480)
	if err != nil {
		http.Error(w, "QR unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

// All state changes run under mu. Socket writes happen outside it.
func (l *lobby) apply(c *client, m command) string {
	controller := l.controls(c)
	switch m.Action {
	case "newGame":
		if c.view == "host" && l.locked {
			return l.newGame()
		}
	case "invite", "cancel", "revoke", "pair", "restore":
		return l.pairing(c, m)
	case "edit", "discard", "save":
		return l.edit(c, m)
	case "format":
		if controller && !l.locked && (m.Value == "quick" || m.Value == "full") {
			l.full = m.Value == "full"
			return ""
		}
	case "resume":
		if c.view != "player" || c.seat != nil {
			break
		}
		for _, p := range l.seats {
			if p.token == m.Value {
				c.seat = p
				return ""
			}
		}
		return "Your previous seat is no longer available."
	case "join":
		if c.view != "player" || c.seat != nil {
			break
		}
		if l.locked {
			return "The roster is locked."
		}
		name := strings.TrimSpace(m.Value)
		if name == "" || utf8.RuneCountInString(name) > 24 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return "Enter a name of 1 to 24 characters."
		}
		for _, p := range l.seats {
			if strings.EqualFold(p.Name, name) {
				return "That name is taken. Try another."
			}
		}
		c.seat = &player{Name: name, token: rand.Text()}
		l.seats = append(l.seats, c.seat)
		return ""
	case "test":
		if c.seat != nil && !l.locked {
			if !c.seat.Tested {
				l.playSound("buzz")
			}
			c.seat.Tested = true
			return ""
		}
	case "remove":
		if !controller || l.locked {
			break
		}
		for i, p := range l.seats {
			if p.Name == m.Value {
				l.seats = append(l.seats[:i], l.seats[i+1:]...)
				for other := range l.clients {
					if other.seat == p {
						other.seat = nil
					}
				}
				return ""
			}
		}
	case "start":
		if controller && len(l.seats) > 0 && !l.locked {
			content := *l.content()
			if err := content.validate(l.full); err != "" {
				return err + " Update the game in the laptop editor before starting."
			}
			l.startGame()
			return ""
		}
	case "adjust", "undo", "end", "wager", "dailyReady", "choose", "pick", "open", "buzz", "correct", "incorrect", "close", "next":
		return l.play(c, m)
	case "finalWager", "finalStart", "finalResponse", "finalReveal", "finalJudge", "finalNext":
		return l.playFinal(c, m)
	case "address":
		if c.view == "host" && !l.locked && len(l.seats) == 0 && l.remoteToken == "" && l.invite.code == "" {
			for _, a := range l.addresses {
				if a == m.Value {
					l.address = a
					return ""
				}
			}
		}
	}
	return "That action is unavailable."
}

func (l *lobby) publish(sender *client, err string) {
	online := map[*player]bool{}
	remoteOnline := false
	for c := range l.clients {
		online[c.seat] = true
		remoteOnline = remoteOnline || c.remote
	}
	snapshot := state{Players: []player{}, Locked: l.locked, Address: l.address, Double: l.double}
	for _, p := range l.seats {
		p.Online = online[p]
		snapshot.Players = append(snapshot.Players, *p)
	}
	for c := range l.clients {
		msg := update{state: snapshot, Full: l.full}
		if c.view == "host" || c.view == "display" {
			msg.Sound = l.sound
		}
		if c.editing && c.view == "host" && l.controls(c) && !l.locked && l.invite.code == "" {
			msg.Draft = l.content()
			msg.AuthoringURL = l.authoring.URL
		}
		if l.locked {
			l.gameView(c, &msg)
		}
		if c == sender {
			msg.Error = err
		}
		if c.view == "host" {
			msg.Recovered = l.recovered
			msg.RecoveryWarning = l.recoveryWarning
			msg.Addresses = l.addresses
			msg.PairQR = l.invite.qr
			msg.Paired = l.remoteToken != ""
			msg.RemoteOnline = remoteOnline
		}
		if c.remote {
			msg.RemoteToken = l.remoteToken
		}
		if c.seat != nil {
			msg.You = c.seat.Name
			msg.Token = c.seat.token
		}
		select {
		case c.out <- msg:
		default:
			delete(l.clients, c)
			close(c.out)
		}
	}
}

func (l *lobby) socket(w http.ResponseWriter, r *http.Request) {
	view := r.URL.Query().Get("view")
	remote, _, _ := net.SplitHostPort(r.RemoteAddr)
	host, _, _ := net.SplitHostPort(r.Host)
	if net.ParseIP(host) == nil || r.Header.Get("Origin") != "http://"+r.Host ||
		(view == "host" && (remote != "127.0.0.1" || host != "127.0.0.1")) ||
		(view != "host" && view != "display" && view != "player" && view != "remote") {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	var upgrade websocket.Upgrader
	ws, err := upgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	c := &client{view: view, out: make(chan update, 32)}
	l.mu.Lock()
	l.clients[c] = true
	l.publish(nil, "")
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.clients[c] {
			delete(l.clients, c)
			close(c.out)
		}
		l.publish(nil, "")
	}()
	go writeUpdates(ws, c.out)
	if view == "host" {
		ws.SetReadLimit(512 << 10)
	} else {
		ws.SetReadLimit(2048)
	}
	ws.SetReadDeadline(time.Now().Add(45 * time.Second))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(45 * time.Second)) })
	for {
		var m command
		if ws.ReadJSON(&m) != nil {
			return
		}
		l.mu.Lock()
		if !l.clients[c] {
			l.mu.Unlock()
			return
		}
		previousTurn, previousRemote := l.game.Turn, l.remoteToken
		err := l.apply(c, m)
		inPlace := m.Turn == previousTurn &&
			(m.Action == "choose" || m.Action == "finalWager" || m.Action == "finalResponse")
		if err == "" && l.locked && (l.game.Turn != previousTurn || l.remoteToken != previousRemote || inPlace) {
			l.updateRecovery()
		}
		l.publish(c, err)
		l.mu.Unlock()
	}
}

func writeUpdates(ws *websocket.Conn, out <-chan update) {
	defer ws.Close()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case msg, ok := <-out:
			if !ok {
				return
			}
			ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if ws.WriteJSON(msg) != nil {
				return
			}
		case <-ticker.C:
			if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				return
			}
		}
	}
}
