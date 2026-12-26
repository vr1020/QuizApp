package main

import "crypto/rand"

type soundCue struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

func (l *lobby) playSound(kind string) {
	l.sound = &soundCue{ID: rand.Text(), Kind: kind}
}
