package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type generationRequest struct {
	VerifyOnline bool     `json:"verifyOnline,omitempty"`
	Kind         string   `json:"kind"`
	Count        int      `json:"count"`
	Category     string   `json:"category"`
	Difficulty   string   `json:"difficulty"`
	Instructions string   `json:"instructions"`
	Exclude      []string `json:"exclude"`
}

type generatedClue struct {
	Text     string   `json:"text"`
	Answer   string   `json:"answer"`
	Variants []string `json:"variants"`
}

type generationResult struct {
	Sources    []string        `json:"sources,omitempty"`
	Categories []string        `json:"categories,omitempty"`
	Clues      []generatedClue `json:"clues,omitempty"`
}

type service struct {
	key      string
	token    [sha256.Size]byte
	model    string
	upstream *http.Client
	mu       sync.Mutex
	window   time.Time
	calls    int
}

func main() {
	key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	token := strings.TrimSpace(os.Getenv("QUIZ_NIGHT_TOKEN"))
	if key == "" || len(token) < 32 {
		log.Fatal("Set OPENAI_API_KEY and a QUIZ_NIGHT_TOKEN of at least 32 characters.")
	}
	model := os.Getenv("OPENAI_MODEL")
	if model == "" {
		model = "gpt-6-luna"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	app := &service{
		key: key, token: sha256.Sum256([]byte(token)), model: model,
		upstream: &http.Client{Timeout: 80 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/generate", app.generate)
	server := &http.Server{
		Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 90 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func failure(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}

func (s *service) reserve(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Sub(s.window) >= time.Minute {
		s.window = now
		s.calls = 0
	}
	if s.calls >= 30 {
		return false
	}
	s.calls++
	return true
}

func (s *service) generate(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	provided := sha256.Sum256([]byte(token))
	if !ok || subtle.ConstantTimeCompare(s.token[:], provided[:]) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		failure(w, http.StatusUnauthorized, "Enter a valid Quiz Night access token.")
		return
	}
	var req generationRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 48<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		failure(w, http.StatusBadRequest, "Send one valid generation request.")
		return
	}
	req.Category = strings.TrimSpace(req.Category)
	if err := req.validate(); err != nil {
		failure(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.reserve(time.Now()) {
		w.Header().Set("Retry-After", "60")
		failure(w, http.StatusTooManyRequests, "Generation limit reached. Try again in a minute.")
		return
	}
	result, err := s.callOpenAI(r.Context(), req)
	if err != nil {
		log.Printf("generation failed: %v", err)
		if errors.Is(err, errAnswerLeak) {
			failure(w, http.StatusUnprocessableEntity, "A generated clue gives away its answer. Try this category again.")
			return
		}
		failure(w, http.StatusBadGateway, "Generation failed. Please try again.")
		return
	}
	respond(w, http.StatusOK, result)
}

func (r generationRequest) validate() error {
	if r.Difficulty != "easy" && r.Difficulty != "normal" && r.Difficulty != "hard" {
		return errors.New("Choose easy, normal or hard difficulty.")
	}
	if len(r.Instructions) > 2000 || len(r.Exclude) > 70 {
		return errors.New("The instructions or exclusion list are too long.")
	}
	for _, value := range r.Exclude {
		if len(value) > 1600 {
			return errors.New("An exclusion is too long.")
		}
	}
	switch r.Kind {
	case "categories":
		if !r.VerifyOnline && r.Count >= 1 && r.Count <= 13 {
			return nil
		}
	case "clues":
		if len(r.Category) > 0 && len(r.Category) <= 192 &&
			(r.Count == 1 || r.Count == 3 || r.Count == 5) {
			return nil
		}
	}
	return errors.New("Request 1–13 categories or 1, 3 or 5 clues for a named category.")
}
