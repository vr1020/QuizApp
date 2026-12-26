package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	columns = 6
	rows    = 5
	squares = columns * rows
)

type clue struct {
	Text     string   `json:"text"`
	Answer   string   `json:"answer"`
	Variants []string `json:"variants,omitempty"`
}
type category struct {
	Name  string     `json:"name"`
	Clues [rows]clue `json:"clues"`
}
type board [columns]category
type boards [2]board

type finalClue struct {
	Category string `json:"category"`
	Clue     clue   `json:"clue"`
}

const tiebreakerCount = 3

type gameContent struct {
	Boards      boards                `json:"boards"`
	Final       finalClue             `json:"final"`
	Tiebreakers [tiebreakerCount]clue `json:"tiebreakers"`
}

var sampleContent = gameContent{
	Boards:      sampleBoards,
	Final:       finalClue{Category: sampleFinalCategory, Clue: sampleFinalClue},
	Tiebreakers: sampleTiebreakers,
}

// Caller holds the lobby mutex.
func (l *lobby) canConfigureContent() bool {
	return !l.locked && l.remoteToken == "" && l.invite.code == ""
}

func (l *lobby) hasLaptopEditor() bool {
	for c := range l.clients {
		if c.view == "host" && c.editing {
			return true
		}
	}
	return false
}

func (l *lobby) edit(c *client, m command) string {
	if c.view != "host" || !l.canConfigureContent() {
		return "Edit on the laptop before pairing."
	}
	switch m.Action {
	case "edit":
		c.editing = true
	case "discard":
		c.editing = false
	case "save":
		var draft gameContent
		if !c.editing || json.Unmarshal([]byte(m.Value), &draft) != nil {
			return "Reopen the board editor and try again."
		}
		if !l.full {
			draft.Boards[1] = l.content().Boards[1]
			draft.Final = l.content().Final
		}
		if err := draft.validate(l.full); err != "" {
			return err
		}
		l.customContent = &draft
		c.editing = false
	}
	return ""
}

func (content *gameContent) validate(full bool) string {
	seen := map[string]bool{}
	checkClue := func(q *clue, where string) string {
		if err := validateClue(q); err != nil {
			return where + " " + err.Error() + "."
		}
		key := normalizeClue(q.Text)
		if seen[key] {
			return where + " repeats a clue."
		}
		seen[key] = true
		return ""
	}
	rounds := content.Boards[:1]
	if full {
		rounds = content.Boards[:]
	}
	for r := range rounds {
		for col := range rounds[r] {
			cat := &rounds[r][col]
			cat.Name = strings.TrimSpace(cat.Name)
			where := fmt.Sprintf("Round %d, category %d", r+1, col+1)
			if !validText(cat.Name, 48) {
				return where + " needs a title of 1–48 characters."
			}
			for i := range cat.Clues {
				if err := checkClue(&cat.Clues[i], fmt.Sprintf("%s, row %d", where, i+1)); err != "" {
					return err
				}
			}
		}
	}
	if full {
		content.Final.Category = strings.TrimSpace(content.Final.Category)
		if !validText(content.Final.Category, 48) {
			return "Final Jeopardy needs a category of 1–48 characters."
		}
		if err := checkClue(&content.Final.Clue, "Final Jeopardy"); err != "" {
			return err
		}
	}
	for i := range content.Tiebreakers {
		if err := checkClue(&content.Tiebreakers[i], fmt.Sprintf("Tiebreaker %d", i+1)); err != "" {
			return err
		}
	}
	return ""
}

func validText(text string, limit int) bool {
	return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= limit
}

func normalizeClue(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

func validateClue(q *clue) error {
	q.Text = strings.TrimSpace(q.Text)
	q.Answer = strings.TrimSpace(q.Answer)
	if !validText(q.Text, 400) || !validText(q.Answer, 160) {
		return errors.New("needs a clue and answer within the length limits")
	}
	if len(q.Variants) > 3 {
		return errors.New("can have up to three alternative answers")
	}
	variants := make([]string, len(q.Variants))
	for i := range q.Variants {
		variants[i] = strings.TrimSpace(q.Variants[i])
		if !validText(variants[i], 160) {
			return errors.New("needs alternative answers of 1–160 characters each")
		}
	}
	q.Variants = variants
	return nil
}

var sampleBoards = boards{
	{
		{"Capitals", [rows]clue{
			{Text: "The Eiffel Tower stands in this capital on the Seine.", Answer: "Paris"},
			{Text: "This Canadian capital sits across the river from Gatineau.", Answer: "Ottawa"},
			{Text: "This planned capital lies between Sydney and Melbourne.", Answer: "Canberra"},
			{Text: "Hallgrímskirkja church towers over this Icelandic capital.", Answer: "Reykjavík"},
			{Text: "This Bhutanese capital sits in the valley of the Wang Chhu river.", Answer: "Thimphu"},
		}},
		{"Animals", [rows]clue{
			{Text: "A cub grows up to be this striped big cat.", Answer: "Tiger"},
			{Text: "This Australian marsupial eats mainly eucalyptus leaves.", Answer: "Koala"},
			{Text: "This African animal has the longest neck of any living land mammal.", Answer: "Giraffe"},
			{Text: "This tusked Arctic whale is nicknamed the unicorn of the sea.", Answer: "Narwhal"},
			{Text: "This egg-laying mammal has a duck-like bill and webbed feet.", Answer: "Platypus"},
		}},
		{"In the Kitchen", [rows]clue{
			{Text: "Mash this green fruit to make guacamole.", Answer: "Avocado"},
			{Text: "These legumes form the base of traditional hummus.", Answer: "Chickpeas or garbanzo beans"},
			{Text: "This yellow spice gives many curry powders their colour.", Answer: "Turmeric"},
			{Text: "Whisk egg whites with sugar to make this airy pie topping.", Answer: "Meringue"},
			{Text: "This Japanese stock often combines kombu and dried bonito flakes.", Answer: "Dashi"},
		}},
		{"Space", [rows]clue{
			{Text: "Earth takes about a year to orbit this star.", Answer: "The Sun"},
			{Text: "This red planet is home to Olympus Mons.", Answer: "Mars"},
			{Text: "This force keeps the Moon in orbit around Earth.", Answer: "Gravity"},
			{Text: "This galaxy is home to our solar system.", Answer: "The Milky Way"},
			{Text: "This largest moon of Saturn has lakes of liquid methane and ethane.", Answer: "Titan"},
		}},
		{"Music", [rows]clue{
			{Text: "A standard modern piano has this many keys.", Answer: "88"},
			{Text: "This instrument family includes the trumpet and trombone.", Answer: "Brass"},
			{Text: "A group of four performers is called this.", Answer: "Quartet"},
			{Text: "This composer wrote the orchestral suite The Planets.", Answer: "Gustav Holst"},
			{Text: "This Italian tempo marking means at a walking pace.", Answer: "Andante"},
		}},
		{"Numbers", [rows]clue{
			{Text: "A dozen plus half a dozen makes this many.", Answer: "18"},
			{Text: "This is the only even prime number.", Answer: "2"},
			{Text: "A triangle with sides 3 and 4 meeting at a right angle has this hypotenuse.", Answer: "5"},
			{Text: "This is the sum of the interior angles of a hexagon in degrees.", Answer: "720"},
			{Text: "This smallest perfect number equals the sum of its positive divisors other than itself.", Answer: "6"},
		}},
	},
	{
		{"Rivers", [rows]clue{
			{Text: "This river flows through London and past the Houses of Parliament.", Answer: "Thames"},
			{Text: "The Aswan High Dam spans this river.", Answer: "Nile"},
			{Text: "This river carved the Grand Canyon.", Answer: "Colorado River"},
			{Text: "This river flows through Vienna, Bratislava and Budapest.", Answer: "Danube"},
			{Text: "Cambodia’s capital Phnom Penh lies on this river that reaches the sea in Vietnam.", Answer: "Mekong"},
		}},
		{"The Elements", [rows]clue{
			{Text: "The chemical symbol Au represents this metal.", Answer: "Gold"},
			{Text: "This element has atomic number one.", Answer: "Hydrogen"},
			{Text: "This halogen is added to many table salts to prevent goitre.", Answer: "Iodine"},
			{Text: "This noble gas takes its name from the Greek word for stranger.", Answer: "Xenon"},
			{Text: "This metal with symbol W has the highest melting point of any pure metal.", Answer: "Tungsten"},
		}},
		{"On the Shelf", [rows]clue{
			{Text: "This detective shares rooms at 221B Baker Street with Dr Watson.", Answer: "Sherlock Holmes"},
			{Text: "This author introduced Elizabeth Bennet in Pride and Prejudice.", Answer: "Jane Austen"},
			{Text: "This whale gives a Herman Melville novel its title.", Answer: "Moby Dick"},
			{Text: "This author created the fictional village of Macondo in One Hundred Years of Solitude.", Answer: "Gabriel García Márquez"},
			{Text: "This Nigerian author wrote Things Fall Apart.", Answer: "Chinua Achebe"},
		}},
		{"Canada", [rows]clue{
			{Text: "This leaf appears on the Canadian flag.", Answer: "Maple leaf"},
			{Text: "This province is home to Banff National Park.", Answer: "Alberta"},
			{Text: "This territory was created from part of the Northwest Territories in 1999.", Answer: "Nunavut"},
			{Text: "This bay between Nova Scotia and New Brunswick is known for its extreme tides.", Answer: "Bay of Fundy"},
			{Text: "This Yukon city was the centre of the Klondike gold rush.", Answer: "Dawson City"},
		}},
		{"Wordplay", [rows]clue{
			{Text: "This five-letter word for a narrow paddled boat reads the same backwards.", Answer: "Kayak"},
			{Text: "Rearrange LISTEN to get this word meaning quiet.", Answer: "Silent"},
			{Text: "Add one letter to LATE to get a flat dinner dish.", Answer: "Plate"},
			{Text: "This seven-letter word for a fast vehicle reads the same backwards.", Answer: "Racecar"},
			{Text: "Rearrange DORMITORY into two words describing a messy space.", Answer: "Dirty room"},
		}},
		{"Art & Design", [rows]clue{
			{Text: "This artist painted the Mona Lisa.", Answer: "Leonardo da Vinci"},
			{Text: "This Dutch painter created The Starry Night in 1889.", Answer: "Vincent van Gogh"},
			{Text: "This Spanish artist painted Guernica.", Answer: "Pablo Picasso"},
			{Text: "This Japanese artist created the woodblock print The Great Wave off Kanagawa.", Answer: "Katsushika Hokusai"},
			{Text: "This architect founded the Bauhaus school in Weimar.", Answer: "Walter Gropius"},
		}},
	},
}
