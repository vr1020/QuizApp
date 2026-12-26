package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type authoringTransport func(*http.Request) (*http.Response, error)

func (f authoringTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAuthoringForwardsOnlyFromLaptopEditor(t *testing.T) {
	host := &client{view: "host", editing: true, out: make(chan update, 2)}
	display := &client{view: "display", out: make(chan update, 2)}
	room := &lobby{clients: map[*client]bool{host: true, display: true}}
	const token = "local-test-token-0123456789abcdef"
	request := func(path, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9000"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Origin", "http://127.0.0.1:9000")
		return r
	}
	config := request("/api/authoring/config", `{"url":"https://generator.example/","token":"`+token+`"}`)
	w := httptest.NewRecorder()
	room.configureAuthoring(w, config)
	if w.Code != 204 || strings.Contains(w.Body.String(), token) {
		t.Fatalf("configuration failed: %d %s", w.Code, w.Body)
	}
	if msg := <-display.out; msg.AuthoringURL != "" || msg.Draft != nil {
		t.Fatal("the TV received private authoring data")
	}
	if msg := <-host.out; msg.AuthoringURL != "https://generator.example" {
		t.Fatal("the editor did not receive the configured URL")
	}

	calls := 0
	upstream := &http.Client{Transport: authoringTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://generator.example/v1/generate" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatal("incorrect upstream URL or token")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(
			`{"categories":["First Flights"]}`))}, nil
	})}
	const body = `{"kind":"categories","count":1,"difficulty":"normal","exclude":["Capitals"]}`
	remote := request("/api/authoring/generate", body)
	remote.RemoteAddr = "192.168.1.5:1234"
	w = httptest.NewRecorder()
	room.proxyGeneration(w, remote, upstream)
	if w.Code != 403 || calls != 0 {
		t.Fatal("a LAN client reached the upstream generator")
	}
	w = httptest.NewRecorder()
	room.proxyGeneration(w, request("/api/authoring/generate", body), upstream)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "First Flights") || calls != 1 {
		t.Fatalf("authorized generation failed: %d %s", w.Code, w.Body)
	}
	room.remoteToken = "paired"
	w = httptest.NewRecorder()
	room.proxyGeneration(w, request("/api/authoring/generate", body), upstream)
	if w.Code != 409 || calls != 1 {
		t.Fatal("generator remained available after host pairing")
	}
}
