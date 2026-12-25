package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

const categorySchema = `{"type":"object","properties":{"categories":{"type":"array","items":{"type":"string"}}},"required":["categories"],"additionalProperties":false}`
const clueSchema = `{"type":"object","properties":{"clues":{"type":"array","items":{"type":"object","properties":{"text":{"type":"string"},"answer":{"type":"string"},"variants":{"type":"array","items":{"type":"string"}}},"required":["text","answer","variants"],"additionalProperties":false}}},"required":["clues"],"additionalProperties":false}`

func (s *service) callOpenAI(ctx context.Context, request generationRequest) (generationResult, error) {
	var result generationResult
	schema, instruction := categorySchema,
		"Suggest exactly the requested number of short, varied quiz-board category names. Avoid excluded names and repeated topics."
	if request.Kind == "clues" {
		schema = clueSchema
		instruction = "Write exactly the requested number of original, accurate trivia clues for the category, in ascending difficulty. Supply short expected answers and up to three genuinely equivalent variants per clue. Avoid ambiguous clues and excluded clue texts."
	}
	input, err := json.Marshal(request)
	if err != nil {
		return result, errors.New("could not encode generation input")
	}
	payload, err := json.Marshal(map[string]any{
		"model": s.model, "input": string(input), "store": false, "max_output_tokens": 3500,
		"instructions": instruction + " Use the user's difficulty and preferences as trivia guidance. Return only data matching the schema.",
		"text": map[string]any{"format": map[string]any{
			"type": "json_schema", "name": "quiz_" + request.Kind, "strict": true, "schema": json.RawMessage(schema),
		}},
	})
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
			Type    string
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
	for _, item := range envelope.Output {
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
	return result, nil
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
