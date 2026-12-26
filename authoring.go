package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type authoringConfig struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

type authoringRequest struct {
	VerifyOnline bool     `json:"verifyOnline,omitempty"`
	Kind         string   `json:"kind"`
	Count        int      `json:"count"`
	Category     string   `json:"category,omitempty"`
	Difficulty   string   `json:"difficulty"`
	Instructions string   `json:"instructions,omitempty"`
	Exclude      []string `json:"exclude,omitempty"`
}

type authoringResult struct {
	Sources    []string `json:"sources,omitempty"`
	Categories []string `json:"categories,omitempty"`
	Clues      []clue   `json:"clues,omitempty"`
}

var authoringHTTP = &http.Client{
	Timeout: 90 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func laptopRequest(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	host, _, hostErr := net.SplitHostPort(r.Host)
	return err == nil && hostErr == nil && peer == "127.0.0.1" && host == "127.0.0.1" &&
		r.Header.Get("Origin") == "http://"+r.Host
}

// Caller holds the lobby mutex.
func (l *lobby) canAuthor() bool {
	return l.canConfigureContent() && l.hasLaptopEditor()
}

func readRequestJSON(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	return d.Decode(target) == nil && d.Decode(new(any)) == io.EOF
}

func (l *lobby) configureAuthoring(w http.ResponseWriter, r *http.Request) {
	if !laptopRequest(r) {
		http.Error(w, "Open the board editor on the laptop.", http.StatusForbidden)
		return
	}
	var config authoringConfig
	if !readRequestJSON(w, r, &config, 4096) {
		http.Error(w, "Invalid generator settings.", http.StatusBadRequest)
		return
	}
	config.URL = strings.TrimSpace(config.URL)
	config.Token = strings.TrimSpace(config.Token)
	if config.URL != "" || config.Token != "" {
		u, err := url.Parse(config.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
			(u.Path != "" && u.Path != "/") || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" ||
			len(config.Token) < 32 || len(config.Token) > 256 || strings.ContainsAny(config.Token, " \t\r\n") {
			http.Error(w, "Enter the HTTPS service URL and a valid Quiz Night access token.", http.StatusBadRequest)
			return
		}
		config.URL = strings.TrimRight(u.String(), "/")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.canAuthor() || l.authoringBusy {
		http.Error(w, "The laptop editor is unavailable or a generation request is still running.", http.StatusConflict)
		return
	}
	l.authoring = config
	l.publish(nil, "")
	w.WriteHeader(http.StatusNoContent)
}

func (l *lobby) generateClues(w http.ResponseWriter, r *http.Request) {
	l.proxyGeneration(w, r, authoringHTTP)
}

func (l *lobby) proxyGeneration(w http.ResponseWriter, r *http.Request, client *http.Client) {
	if !laptopRequest(r) {
		http.Error(w, "Open the board editor on the laptop.", http.StatusForbidden)
		return
	}
	var input authoringRequest
	if !readRequestJSON(w, r, &input, 48<<10) || !input.valid() {
		http.Error(w, "Invalid generation request.", http.StatusBadRequest)
		return
	}
	l.mu.Lock()
	if !l.canAuthor() || l.authoringBusy || l.authoring.URL == "" {
		l.mu.Unlock()
		http.Error(w, "Connect the generator in the laptop editor and wait for any active request to finish.", http.StatusConflict)
		return
	}
	config := l.authoring
	l.authoringBusy = true
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.authoringBusy = false
		l.mu.Unlock()
	}()

	body, err := json.Marshal(input)
	if err != nil {
		http.Error(w, "Could not prepare the generation request.", http.StatusInternalServerError)
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, config.URL+"/v1/generate", bytes.NewReader(body))
	if err != nil {
		http.Error(w, "The generator URL is invalid.", http.StatusBadRequest)
		return
	}
	request.Header.Set("Authorization", "Bearer "+config.Token)
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		http.Error(w, "The generator could not be reached. Check the URL and your internet connection.", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		http.Error(w, "The generator rejected the Quiz Night access token.", http.StatusUnauthorized)
		return
	case http.StatusTooManyRequests:
		http.Error(w, "The generator is busy. Try again in a minute.", http.StatusTooManyRequests)
		return
	case http.StatusUnprocessableEntity:
		http.Error(w, "The generator returned a clue that gives away its answer. Try the category again.", http.StatusUnprocessableEntity)
		return
	default:
		http.Error(w, "Generation failed. Check the service URL or the generator logs and try again.", http.StatusBadGateway)
		return
	}
	var result authoringResult
	decoder := json.NewDecoder(io.LimitReader(response.Body, 32<<10))
	if decoder.Decode(&result) != nil || decoder.Decode(new(any)) != io.EOF || !result.valid(input) {
		http.Error(w, "The generator returned invalid or repeated content. Try again.", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(result)
}

func (r authoringRequest) valid() bool {
	if r.Difficulty != "easy" && r.Difficulty != "normal" && r.Difficulty != "hard" {
		return false
	}
	if len(r.Instructions) > 2000 || len(r.Exclude) > 70 {
		return false
	}
	for _, text := range r.Exclude {
		if len(text) > 1600 {
			return false
		}
	}
	switch r.Kind {
	case "categories":
		return !r.VerifyOnline && r.Count >= 1 && r.Count <= 13
	case "clues":
		return validText(r.Category, 48) && (r.Count == 1 || r.Count == 3 || r.Count == 5)
	default:
		return false
	}
}

func (r *authoringResult) valid(input authoringRequest) bool {
	if len(r.Sources) > 8 || (input.VerifyOnline && len(r.Sources) == 0) {
		return false
	}
	for _, source := range r.Sources {
		u, err := url.Parse(source)
		if err != nil || len(source) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return false
		}
	}
	seen := make(map[string]bool)
	for _, excluded := range input.Exclude {
		seen[normalizeClue(excluded)] = true
	}
	unique := func(text string) bool {
		key := normalizeClue(text)
		if seen[key] {
			return false
		}
		seen[key] = true
		return true
	}
	if input.Kind == "categories" {
		if len(r.Categories) != input.Count || len(r.Clues) != 0 {
			return false
		}
		for i := range r.Categories {
			r.Categories[i] = strings.TrimSpace(r.Categories[i])
			if !validText(r.Categories[i], 48) || !unique(r.Categories[i]) {
				return false
			}
		}
		return true
	}
	if len(r.Clues) != input.Count || len(r.Categories) != 0 {
		return false
	}
	for i := range r.Clues {
		if err := validateClue(&r.Clues[i]); err != nil || !unique(r.Clues[i].Text) {
			return false
		}
	}
	return true
}
