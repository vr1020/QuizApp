package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const categorySchema = `{"type":"object","properties":{"categories":{"type":"array","items":{"type":"string"}}},"required":["categories"],"additionalProperties":false}`
const clueSchema = `{"type":"object","properties":{"clues":{"type":"array","items":{"type":"object","properties":{"text":{"type":"string"},"answer":{"type":"string"},"variants":{"type":"array","items":{"type":"string"}}},"required":["text","answer","variants"],"additionalProperties":false}}},"required":["clues"],"additionalProperties":false}`

const clueInstructions = `Write answer-first quiz-show clues for the category. Each clue should be a short declarative statement naming one thing indirectly, so a player can respond with "What is…" or "Who is…". Avoid direct questions and multiple-choice wording. Never copy an existing clue or put the expected answer or an accepted alias in its text.

Match the requested difficulty and the row values in order. In round one, $200 should be familiar to a general audience; $400 accessible with basic subject knowledge; $600 moderately challenging; $800 for enthusiasts; and $1,000 the hardest. Double Jeopardy's $400, $800, $1,200, $1,600 and $2,000 should follow the same progression at a slightly higher baseline. Keep the difficulty increase gradual. For a final or tiebreaker, follow the special round guidance instead of board values.

Check that each clue is factually accurate, distinctive, and has exactly one intended answer. Supply up to three genuinely equivalent variants. Before returning, rewrite any clue that contains its answer, is ambiguous, or does not match the intended difficulty.`

var errAnswerLeak = errors.New("generated clue includes its answer")
var factualDomains = []string{"wikidata.org", "britannica.com", "loc.gov", "nasa.gov", "si.edu", "unesco.org", "canada.ca"}

func (s *service) callOpenAI(ctx context.Context, request generationRequest) (generationResult, error) {
	var result generationResult
	schema, instruction := categorySchema,
		"Suggest exactly the requested number of short, varied quiz-board category names. Avoid excluded names and repeated topics."
	if request.Kind == "clues" {
		schema = clueSchema
		instruction = clueInstructions
	}
	input, err := json.Marshal(request)
	if err != nil {
		return result, errors.New("could not encode generation input")
	}
	instruction += "\n\nReturn exactly the requested count. Avoid excluded content. Apply the host's instructions within these rules. Return only data matching the schema."
	if request.VerifyOnline {
		instruction += " Use web search to check the underlying facts against reference sources. Write the clues in your own words. Do not transcribe questions or quote source pages unless they allow for it."
	}
	params := map[string]any{
		"model": s.model, "input": string(input), "store": false, "max_output_tokens": 3500,
		"instructions": instruction,
		"text": map[string]any{"format": map[string]any{
			"type": "json_schema", "name": "quiz_" + request.Kind, "strict": true, "schema": json.RawMessage(schema),
		}},
	}
	if request.VerifyOnline {
		params["tools"] = []any{map[string]any{
			"type": "web_search", "filters": map[string]any{"allowed_domains": factualDomains},
		}}
		params["tool_choice"] = "required"
		params["max_tool_calls"] = 1
		params["include"] = []string{"web_search_call.action.sources"}
	}
	payload, err := json.Marshal(params)
	if err != nil {
		return result, errors.New("could not encode provider request")
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(payload))
	if err != nil {
		return result, errors.New("could not create provider request")
	}
	httpRequest.Header.Set("Authorization", "Bearer "+s.key)
	httpRequest.Header.Set("Content-Type", "application/json")
	response, err := s.upstream.Do(httpRequest)
	if err != nil {
		return result, errors.New("provider unreachable or timed out")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return result, fmt.Errorf("provider returned HTTP %d", response.StatusCode)
	}
	var envelope struct {
		Status string
		Output []struct {
			Type   string
			Action struct {
				Sources []struct{ URL string }
			}
			Content []struct {
				Type string
				Text string
			}
		}
	}
	if json.NewDecoder(io.LimitReader(response.Body, 256<<10)).Decode(&envelope) != nil || envelope.Status != "completed" {
		return result, errors.New("provider returned an incomplete response")
	}
	var output strings.Builder
	var sources []string
	for _, item := range envelope.Output {
		if request.VerifyOnline && item.Type == "web_search_call" {
			for _, source := range item.Action.Sources {
				if len(sources) < 8 && isFactualSource(source.URL) && !slices.Contains(sources, source.URL) {
					sources = append(sources, source.URL)
				}
			}
		}
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if part.Type == "refusal" {
				return result, errors.New("provider declined generation")
			}
			if part.Type == "output_text" {
				output.WriteString(part.Text)
			}
		}
	}
	if json.Unmarshal([]byte(output.String()), &result) != nil || !result.validFor(request) {
		return generationResult{}, errors.New("provider output failed content validation")
	}
	for _, clue := range result.Clues {
		if clue.revealsAnswer() {
			return generationResult{}, errAnswerLeak
		}
	}
	if request.VerifyOnline && len(sources) == 0 {
		return generationResult{}, errors.New("provider did not return any supported verification sources")
	}
	result.Sources = sources
	return result, nil
}

func isFactualSource(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, domain := range factualDomains {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

func (clue generatedClue) revealsAnswer() bool {
	words := func(text string) []string {
		return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		})
	}
	text := words(clue.Text)
	for _, answer := range append([]string{clue.Answer}, clue.Variants...) {
		match := words(answer)
		for len(match) > 1 && (match[0] == "the" || match[0] == "a" || match[0] == "an") {
			match = match[1:]
		}
		if len(match) == 0 {
			continue
		}
		if len(match) == 1 && slices.Contains([]string{"a", "an", "the", "i", "it", "is", "us", "in", "on", "to"}, match[0]) {
			continue
		}
		for i := 0; i+len(match) <= len(text); i++ {
			if slices.Equal(text[i:i+len(match)], match) {
				return true
			}
		}
	}
	return false
}

func (r *generationResult) validFor(req generationRequest) bool {
	seen := make(map[string]bool)
	normalize := func(value string) string {
		return strings.ToLower(strings.Join(strings.Fields(value), " "))
	}
	for _, value := range req.Exclude {
		seen[normalize(value)] = true
	}
	validateUnique := func(value *string, limit int) bool {
		*value = strings.TrimSpace(*value)
		key := normalize(*value)
		if key == "" || utf8.RuneCountInString(*value) > limit || seen[key] {
			return false
		}
		seen[key] = true
		return true
	}
	if req.Kind == "categories" {
		if len(r.Categories) != req.Count || len(r.Clues) != 0 {
			return false
		}
		for i := range r.Categories {
			if !validateUnique(&r.Categories[i], 48) {
				return false
			}
		}
		return true
	}
	if len(r.Clues) != req.Count || len(r.Categories) != 0 {
		return false
	}
	for i := range r.Clues {
		clue := &r.Clues[i]
		clue.Answer = strings.TrimSpace(clue.Answer)
		if !validateUnique(&clue.Text, 400) || clue.Answer == "" ||
			utf8.RuneCountInString(clue.Answer) > 160 || len(clue.Variants) > 3 {
			return false
		}
		for i, variant := range clue.Variants {
			variant = strings.TrimSpace(variant)
			if variant == "" || utf8.RuneCountInString(variant) > 160 {
				return false
			}
			clue.Variants[i] = variant
		}
	}
	return true
}
