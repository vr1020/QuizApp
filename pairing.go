package main

import (
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/skip2/go-qrcode"
)

const inviteLifetime = 2 * time.Minute

type invitation struct {
	code    string
	qr      string
	expires time.Time
}

// Called with the lobby locked, including when two phones scan simultaneously.
func (l *lobby) pairing(c *client, m command) string {
	if c.view == "remote" && !c.remote {
		switch m.Action {
		case "pair":
			if l.invite.code == "" || m.Value != l.invite.code || !time.Now().Before(l.invite.expires) {
				return "This pairing code is invalid or expired. Request another on the laptop."
			}
			l.invite = invitation{}
			l.remoteToken = rand.Text()
			c.remote = true
			return ""
		case "restore":
			if l.remoteToken == "" || m.Value != l.remoteToken {
				return "This remote is no longer paired."
			}
			c.remote = true
			return ""
		}
	}
	if c.view != "host" {
		return "Only the laptop can manage pairing."
	}
	switch m.Action {
	case "invite":
		if l.address == "" || l.remoteToken != "" {
			return "Check the network address or disconnect the paired phone first."
		}
		code := rand.Text()
		// A URL fragment keeps the invitation out of HTTP requests.
		png, err := qrcode.Encode(l.address+"?remote#"+code, qrcode.Medium, 480)
		if err != nil {
			return "Unable to create pairing code."
		}
		l.invite = invitation{code: code, qr: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), expires: time.Now().Add(inviteLifetime)}
		time.AfterFunc(inviteLifetime, func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.invite.code == code {
				l.invite = invitation{}
				l.publish(nil, "")
			}
		})
	case "cancel":
		l.invite = invitation{}
	case "revoke":
		l.remoteToken = ""
		l.invite = invitation{}
		for other := range l.clients {
			other.remote = false
		}
	default:
		return "That action is unavailable."
	}
	return ""
}
