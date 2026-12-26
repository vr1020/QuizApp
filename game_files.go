package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

const (
	gameFileVersion = 1
	gameFileLimit   = 1 << 20
)

type fileCategory struct {
	Name  string `json:"name"`
	Clues []clue `json:"clues"`
}

type gameFile struct {
	Version     int              `json:"version"`
	Format      string           `json:"format"`
	Boards      [][]fileCategory `json:"boards"`
	Final       *finalClue       `json:"final,omitempty"`
	Tiebreakers []clue           `json:"tiebreakers"`
}

func (file *gameFile) decodeContent() (gameContent, error) {
	var content gameContent
	if file.Version != gameFileVersion {
		return content, fmt.Errorf("Unsupported Quiz Night game file version %d.", file.Version)
	}
	rounds := 1
	switch file.Format {
	case "quick":
		if file.Final != nil {
			return content, errors.New("A Quick game file cannot include a final clue.")
		}
	case "full":
		rounds = 2
		if file.Final == nil {
			return content, errors.New("A Full game file needs a final category and clue.")
		}
	default:
		return content, errors.New("Choose a Quick or Full Quiz Night game file.")
	}
	if len(file.Boards) != rounds || len(file.Tiebreakers) != tiebreakerCount {
		return content, fmt.Errorf("The game file needs %d board(s) and %d tiebreaker clues.", rounds, tiebreakerCount)
	}

	// Fill the inactive content of a Quick game with sample data so it can still
	// be expanded in the editor after loading.
	content = sampleContent
	for r, board := range file.Boards {
		if len(board) != columns {
			return gameContent{}, fmt.Errorf("Round %d needs exactly %d categories.", r+1, columns)
		}
		for c, category := range board {
			if len(category.Clues) != rows {
				return gameContent{}, fmt.Errorf("Round %d, category %d needs exactly %d clues.", r+1, c+1, rows)
			}
			content.Boards[r][c].Name = category.Name
			copy(content.Boards[r][c].Clues[:], category.Clues)
		}
	}
	if file.Final != nil {
		content.Final = *file.Final
	}
	copy(content.Tiebreakers[:], file.Tiebreakers)
	if message := content.validate(file.Format == "full"); message != "" {
		return gameContent{}, errors.New(message)
	}
	return content, nil
}

func (l *lobby) exportGameFile(w http.ResponseWriter, r *http.Request) {
	if !laptopRequest(r) {
		http.Error(w, "Save game files from the laptop editor.", http.StatusForbidden)
		return
	}

	l.mu.Lock()
	editing := l.canAuthor()
	l.mu.Unlock()
	if !editing {
		http.Error(w, "Open the laptop editor before pairing or starting the game.", http.StatusConflict)
		return
	}

	var file gameFile
	if !readRequestJSON(w, r, &file, gameFileLimit) {
		http.Error(w, "The board could not be saved as a game file.", http.StatusBadRequest)
		return
	}
	if _, err := file.decodeContent(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="quiz-night-%s.quiznight.json"`, file.Format))
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(file)
}

func (l *lobby) importGameFile(w http.ResponseWriter, r *http.Request) {
	if !laptopRequest(r) {
		http.Error(w, "Load game files from the laptop lobby.", http.StatusForbidden)
		return
	}

	var file gameFile
	if !readRequestJSON(w, r, &file, gameFileLimit) {
		http.Error(w, "Choose a valid Quiz Night game file under 1 MB.", http.StatusBadRequest)
		return
	}
	content, err := file.decodeContent()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.canConfigureContent() || l.hasLaptopEditor() || l.authoringBusy {
		http.Error(w, "Return to the laptop lobby before pairing or starting the game to load a file.", http.StatusConflict)
		return
	}
	l.customContent = &content
	l.full = file.Format == "full"
	l.publish(nil, "")
	w.WriteHeader(http.StatusNoContent)
}
