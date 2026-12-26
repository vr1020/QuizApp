package main

import (
	"encoding/json"
	"slices"
	"testing"
)

func saveEditedContent(s *table, draft gameContent) {
	s.t.Helper()
	s.do(s.host, "edit", "")
	payload, err := json.Marshal(draft)
	if err != nil {
		s.t.Fatal(err)
	}
	s.do(s.host, "save", string(payload))
}

func TestEditedFinalCluePrivacy(t *testing.T) {
	s := setupTable(t)
	s.do(s.host, "format", "full")
	draft := sampleContent
	draft.Final = finalClue{Category: "Books", Clue: clue{
		Text:   "Elizabeth Bennet confronts this aristocrat about his first proposal.",
		Answer: "Fitzwilliam Darcy", Variants: []string{"Mr. Darcy"},
	}}
	saveEditedContent(s, draft)
	s.do(s.host, "start", "")
	s.do(s.host, "end", "")
	s.do(s.host, "adjust", `{"name":"Alice","delta":200}`)
	s.do(s.host, "end", "")
	tv := &client{view: "display"}
	public := s.finalView(tv, s.final.deadline)
	if public.Category != "Books" || public.Clue != "" || public.Answer != "" || len(public.Variants) != 0 {
		t.Fatal("wager view should contain only the edited category")
	}
	s.game.transition(finalWrite)
	public = s.finalView(tv, s.final.deadline)
	if public.Clue != draft.Final.Clue.Text || public.Answer != "" || len(public.Variants) != 0 {
		t.Fatal("response view should disclose the edited clue without the answers")
	}
	s.game.transition(finalReady)
	host := s.finalView(s.host, s.final.deadline)
	public = s.finalView(tv, s.final.deadline)
	if host.Answer != draft.Final.Clue.Answer || !slices.Equal(host.Variants, draft.Final.Clue.Variants) ||
		public.Answer != "" || len(public.Variants) != 0 {
		t.Fatal("the answer and variants should be visible only to the host before reveals")
	}
}

func TestQuickGameUsesEditedTiebreaker(t *testing.T) {
	s := setupTable(t)
	draft := sampleContent
	draft.Final = finalClue{}
	draft.Tiebreakers[0] = clue{
		Text:   "The fictional detective Hercule Poirot was born in this country.",
		Answer: "Belgium", Variants: []string{"Kingdom of Belgium"},
	}
	saveEditedContent(s, draft)
	s.do(s.host, "start", "")
	s.do(s.host, "end", "")
	var host, public update
	s.gameView(s.host, &host)
	s.gameView(&client{view: "display"}, &public)
	if host.Answer != "Belgium" || !slices.Equal(host.Variants, draft.Tiebreakers[0].Variants) ||
		public.Game.Text != draft.Tiebreakers[0].Text || public.Answer != "" || len(public.Variants) != 0 {
		t.Fatal("tiebreaker did not use the edited clue or exposed a private answer")
	}
	s.do(s.host, "close", "")
	s.gameView(&client{view: "display"}, &public)
	if public.Answer != "Belgium" || len(public.Variants) != 0 {
		t.Fatal("the tiebreaker should reveal the expected answer without host-only variants")
	}
}

func TestRejectRepeatedEndgameClues(t *testing.T) {
	draft := sampleContent
	draft.Tiebreakers[2] = draft.Final.Clue
	if err := draft.validate(true); err != "Tiebreaker 3 repeats a clue." {
		t.Fatalf("expected the repeated clue to be rejected, got %q", err)
	}
	if err := draft.validate(false); err != "" {
		t.Fatalf("Quick should ignore the inactive final, got %q", err)
	}
}
