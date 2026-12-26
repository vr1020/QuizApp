package main

import (
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestGeneratorAuthenticatesAndValidatesResults(t *testing.T) {
	const token = "test-token-for-quiz-night-generator"
	output := `{"categories":["Bridge Engineering","Sea Creatures"]}`
	calls := 0
	app := &service{key: "test-provider-key", token: sha256.Sum256([]byte(token)), model: "test-model"}
	app.upstream = &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://api.openai.com/v1/responses" ||
			r.Header.Get("Authorization") != "Bearer test-provider-key" {
			t.Fatal("unexpected provider request")
		}
		var body struct {
			Text struct {
				Format struct {
					Strict bool
				}
			}
			Store bool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !body.Text.Format.Strict || body.Store {
			t.Fatal("wrong provider settings")
		}
		envelope, err := json.Marshal(map[string]any{
			"status": "completed", "output": []any{map[string]any{
				"type": "message", "content": []any{map[string]any{"type": "output_text", "text": output}},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(envelope)))}, nil
	})}

	request := func(token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/generate", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		app.generate(w, r)
		return w
	}
	const body = `{"kind":"categories","count":2,"difficulty":"normal","exclude":["Space"]}`
	if got := request("wrong", body); got.Code != 401 || calls != 0 {
		t.Fatal("unauthorized request reached the provider")
	}
	if got := request(token, body+"{}"); got.Code != 400 || calls != 0 {
		t.Fatal("invalid request reached the provider")
	}
	if got := request(token, body); got.Code != 200 || !strings.Contains(got.Body.String(), "Sea Creatures") {
		t.Fatalf("valid request failed: %d %s", got.Code, got.Body.String())
	}

	output = `{"categories":["Bridge Engineering","  space  "]}`
	if got := request(token, body); got.Code != 502 || strings.Contains(got.Body.String(), "Engineering") {
		t.Fatal("unvalidated or excluded provider content was returned")
	}

	output = `{"clues":[{"text":"This planet is closest to the Sun.","answer":"Mercury","variants":[]}]}`
	if got := request(token, `{"kind":"clues","count":1,"category":"Space","difficulty":"easy"}`); got.Code != 200 {
		t.Fatalf("valid clue failed: %d %s", got.Code, got.Body.String())
	}
}

func TestCheckedCluesUseWebSearchAndRejectAnswerLeaks(t *testing.T) {
	const token = "test-token-for-quiz-night-generator"
	answer := "Brazil"
	text := "Most of the Amazon rainforest is in this country."
	app := &service{key: "test-key", token: sha256.Sum256([]byte(token)), model: "test-model"}
	app.upstream = &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Tools        []struct{ Type string }
			ToolChoice   string `json:"tool_choice"`
			MaxToolCalls int    `json:"max_tool_calls"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Tools) != 1 ||
			body.Tools[0].Type != "web_search" || body.ToolChoice != "required" || body.MaxToolCalls != 1 {
			t.Fatal("expected the opt-in bounded web search")
		}
		const source = "https://www.britannica.com/place/Amazon-Rainforest"
		output, err := json.Marshal(generationResult{Clues: []generatedClue{{Text: text, Answer: answer, Variants: []string{"Brasil"}}}})
		if err != nil {
			t.Fatal(err)
		}
		envelope, err := json.Marshal(map[string]any{"status": "completed", "output": []any{
			map[string]any{"type": "web_search_call", "action": map[string]any{
				"sources": []any{map[string]string{"url": source}, map[string]string{"url": "https://example.invalid/"}},
			}},
			map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": string(output)}}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(envelope)))}, nil
	})}
	request := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/generate", strings.NewReader(
			`{"kind":"clues","count":1,"category":"Forests","difficulty":"normal","verifyOnline":true}`))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		app.generate(w, r)
		return w
	}
	if got := request(); got.Code != 200 || !strings.Contains(got.Body.String(), "britannica.com") ||
		strings.Contains(got.Body.String(), "example.invalid") {
		t.Fatalf("valid checked clue failed: %d %s", got.Code, got.Body.String())
	}
	for _, leak := range []string{"Most of the forest is in Brazil.", "This forest is found in Brasil."} {
		text = leak
		if got := request(); got.Code != 422 || strings.Contains(got.Body.String(), answer) {
			t.Fatal("the generator should reject the exact answer and its alternate spelling")
		}
	}
}
