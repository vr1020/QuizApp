package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sampleGameFile(full bool) gameFile {
	file := gameFile{Version: gameFileVersion, Format: "quick", Tiebreakers: sampleTiebreakers[:]}
	rounds := sampleBoards[:1]
	if full {
		file.Format = "full"
		rounds = sampleBoards[:]
		final := sampleContent.Final
		file.Final = &final
	}
	for _, board := range rounds {
		var categories []fileCategory
		for _, category := range board {
			categories = append(categories, fileCategory{Name: category.Name, Clues: category.Clues[:]})
		}
		file.Boards = append(file.Boards, categories)
	}
	return file
}

func gameFileRequest(path string, body []byte) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9000/api/game-files/"+path, bytes.NewReader(body))
	r.RemoteAddr = "127.0.0.1:4010"
	r.Header.Set("Origin", "http://127.0.0.1:9000")
	return r
}

func TestNewGameDefaultsToFull(t *testing.T) {
	lobby := newLobby("9000")
	if !lobby.full {
		t.Fatal("a fresh game should default to Full")
	}
}

func TestGameFileExportImportAndPlay(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(sampleGameFile(full).Format, func(t *testing.T) {
			file := sampleGameFile(full)
			file.Boards[0][0].Clues[0] = clue{
				Text: "This island is the largest in the Mediterranean.", Answer: "Sicily", Variants: []string{"Sicilia"},
			}
			if full {
				file.Final.Category = "Islands"
			}
			body, err := json.Marshal(file)
			if err != nil {
				t.Fatal(err)
			}
			source := setupTable(t)
			source.clients = map[*client]bool{source.host: true}
			source.host.editing = true
			source.authoring.Token = "private-quiz-night-token"
			w := httptest.NewRecorder()
			source.exportGameFile(w, gameFileRequest("export", body))
			if w.Code != http.StatusOK ||
				!strings.Contains(w.Header().Get("Content-Disposition"), ".quiznight.json") ||
				w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("export failed: %d %s", w.Code, w.Body)
			}
			if strings.Contains(w.Body.String(), source.authoring.Token) || strings.Contains(w.Body.String(), "Alice") {
				t.Fatal("export contains lobby credentials or player data")
			}
			if source.content().Boards[0][0].Clues[0].Answer != "Paris" {
				t.Fatal("saving a file applied an editor draft to the current game")
			}

			destination := setupTable(t)
			destination.full = !full
			loaded := httptest.NewRecorder()
			destination.importGameFile(loaded, gameFileRequest("import", w.Body.Bytes()))
			if loaded.Code != http.StatusNoContent || destination.full != full ||
				destination.content().Boards[0][0].Clues[0].Variants[0] != "Sicilia" ||
				destination.content().Tiebreakers[2].Answer != file.Tiebreakers[2].Answer {
				t.Fatalf("saved game did not load: %d %s", loaded.Code, loaded.Body)
			}
			destination.do(destination.host, "start", "")
			destination.specials[0] = false
			destination.do(destination.host, "pick", "0")
			var view update
			destination.gameView(destination.host, &view)
			if view.Answer != "Sicily" {
				t.Fatal("gameplay used a different board")
			}
			if full && destination.content().Final.Category != "Islands" {
				t.Fatal("the imported final category was lost")
			}
		})
	}
}

func TestGameFileImportRejectsInvalidAndPublicRequests(t *testing.T) {
	file := sampleGameFile(false)
	body, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	s := setupTable(t)
	s.full = true
	remote := gameFileRequest("import", body)
	remote.RemoteAddr = "192.168.1.10:4010"
	w := httptest.NewRecorder()
	s.importGameFile(w, remote)
	if w.Code != http.StatusForbidden {
		t.Fatal("a player could load a board")
	}

	file.Boards[0][0].Clues = append(file.Boards[0][0].Clues, clue{Text: "Extra", Answer: "Extra"})
	oversizedBoard, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	for name, invalid := range map[string][]byte{
		"trailing data":  append(bytes.Clone(body), []byte("{}")...),
		"wrong version":  bytes.Replace(body, []byte(`"version":1`), []byte(`"version":2`), 1),
		"too many clues": oversizedBoard,
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.importGameFile(w, gameFileRequest("import", invalid))
			if w.Code != http.StatusBadRequest || !s.full || s.customContent != nil {
				t.Fatal("invalid import changed the current game")
			}
		})
	}
	s.remoteToken = "paired"
	w = httptest.NewRecorder()
	s.importGameFile(w, gameFileRequest("import", body))
	if w.Code != http.StatusConflict {
		t.Fatal("the game could be replaced after host pairing")
	}

	w = httptest.NewRecorder()
	s.exportGameFile(w, remote)
	if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "Paris") {
		t.Fatal("a player could export answers")
	}
}
