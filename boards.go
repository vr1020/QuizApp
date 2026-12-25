package main

import (
	"encoding/json"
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
	Text   string `json:"text"`
	Answer string `json:"answer"`
}
type category struct {
	Name  string     `json:"name"`
	Clues [rows]clue `json:"clues"`
}
type board [columns]category
type boards [2]board

func (l *lobby) edit(c *client, m command) string {
	if c.view != "host" || !l.controls(c) || l.locked || l.invite.code != "" {
		return "Edit on the laptop before pairing."
	}
	switch m.Action {
	case "edit":
		c.editing = true
	case "discard":
		c.editing = false
	case "save":
		var draft boards
		if !c.editing || json.Unmarshal([]byte(m.Value), &draft) != nil {
			return "Reopen the board editor and try again."
		}
		if err := draft.validate(); err != "" {
			return err
		}
		l.boards = &draft
		c.editing = false
	}
	return ""
}

func (b *boards) validate() string {
	seen := map[string]bool{}
	for r := range b {
		for col := range b[r] {
			cat := &b[r][col]
			cat.Name = strings.TrimSpace(cat.Name)
			where := fmt.Sprintf("Round %d, category %d", r+1, col+1)
			if cat.Name == "" || utf8.RuneCountInString(cat.Name) > 48 {
				return where + " needs a title of 1–48 characters."
			}
			for i := range cat.Clues {
				q := &cat.Clues[i]
				q.Text = strings.TrimSpace(q.Text)
				q.Answer = strings.TrimSpace(q.Answer)
				if q.Text == "" || q.Answer == "" || utf8.RuneCountInString(q.Text) > 400 || utf8.RuneCountInString(q.Answer) > 160 {
					return fmt.Sprintf("%s, row %d needs a clue and answer within the length limits.", where, i+1)
				}
				key := strings.ToLower(strings.Join(strings.Fields(q.Text), " "))
				if seen[key] {
					return fmt.Sprintf("%s, row %d repeats a clue.", where, i+1)
				}
				seen[key] = true
			}
		}
	}
	return ""
}

var sampleBoards = boards{
	{
		{"Capitals", [rows]clue{
			{"The Eiffel Tower stands in this capital on the Seine.", "Paris"},
			{"This Canadian capital sits across the river from Gatineau.", "Ottawa"},
			{"This planned capital lies between Sydney and Melbourne.", "Canberra"},
			{"Hallgrímskirkja church towers over this Icelandic capital.", "Reykjavík"},
			{"This Bhutanese capital sits in the valley of the Wang Chhu river.", "Thimphu"},
		}},
		{"Animals", [rows]clue{
			{"A cub grows up to be this striped big cat.", "Tiger"},
			{"This Australian marsupial eats mainly eucalyptus leaves.", "Koala"},
			{"This African animal has the longest neck of any living land mammal.", "Giraffe"},
			{"This tusked Arctic whale is nicknamed the unicorn of the sea.", "Narwhal"},
			{"This egg-laying mammal has a duck-like bill and webbed feet.", "Platypus"},
		}},
		{"In the Kitchen", [rows]clue{
			{"Mash this green fruit to make guacamole.", "Avocado"},
			{"These legumes form the base of traditional hummus.", "Chickpeas or garbanzo beans"},
			{"This yellow spice gives many curry powders their colour.", "Turmeric"},
			{"Whisk egg whites with sugar to make this airy pie topping.", "Meringue"},
			{"This Japanese stock often combines kombu and dried bonito flakes.", "Dashi"},
		}},
		{"Space", [rows]clue{
			{"Earth takes about a year to orbit this star.", "The Sun"},
			{"This red planet is home to Olympus Mons.", "Mars"},
			{"This force keeps the Moon in orbit around Earth.", "Gravity"},
			{"This galaxy is home to our solar system.", "The Milky Way"},
			{"This largest moon of Saturn has lakes of liquid methane and ethane.", "Titan"},
		}},
		{"Music", [rows]clue{
			{"A standard modern piano has this many keys.", "88"},
			{"This instrument family includes the trumpet and trombone.", "Brass"},
			{"A group of four performers is called this.", "Quartet"},
			{"This composer wrote the orchestral suite The Planets.", "Gustav Holst"},
			{"This Italian tempo marking means at a walking pace.", "Andante"},
		}},
		{"Numbers", [rows]clue{
			{"A dozen plus half a dozen makes this many.", "18"},
			{"This is the only even prime number.", "2"},
			{"A triangle with sides 3 and 4 meeting at a right angle has this hypotenuse.", "5"},
			{"This is the sum of the interior angles of a hexagon in degrees.", "720"},
			{"This smallest perfect number equals the sum of its positive divisors other than itself.", "6"},
		}},
	},
	{
		{"Rivers", [rows]clue{
			{"This river flows through London and past the Houses of Parliament.", "Thames"},
			{"The Aswan High Dam spans this river.", "Nile"},
			{"This river carved the Grand Canyon.", "Colorado River"},
			{"This river flows through Vienna, Bratislava and Budapest.", "Danube"},
			{"Cambodia’s capital Phnom Penh lies on this river that reaches the sea in Vietnam.", "Mekong"},
		}},
		{"The Elements", [rows]clue{
			{"The chemical symbol Au represents this metal.", "Gold"},
			{"This element has atomic number one.", "Hydrogen"},
			{"This halogen is added to many table salts to prevent goitre.", "Iodine"},
			{"This noble gas takes its name from the Greek word for stranger.", "Xenon"},
			{"This metal with symbol W has the highest melting point of any pure metal.", "Tungsten"},
		}},
		{"On the Shelf", [rows]clue{
			{"This detective shares rooms at 221B Baker Street with Dr Watson.", "Sherlock Holmes"},
			{"This author introduced Elizabeth Bennet in Pride and Prejudice.", "Jane Austen"},
			{"This whale gives a Herman Melville novel its title.", "Moby Dick"},
			{"This author created the fictional village of Macondo in One Hundred Years of Solitude.", "Gabriel García Márquez"},
			{"This Nigerian author wrote Things Fall Apart.", "Chinua Achebe"},
		}},
		{"Canada", [rows]clue{
			{"This leaf appears on the Canadian flag.", "Maple leaf"},
			{"This province is home to Banff National Park.", "Alberta"},
			{"This territory was created from part of the Northwest Territories in 1999.", "Nunavut"},
			{"This bay between Nova Scotia and New Brunswick is known for its extreme tides.", "Bay of Fundy"},
			{"This Yukon city was the centre of the Klondike gold rush.", "Dawson City"},
		}},
		{"Wordplay", [rows]clue{
			{"This five-letter word for a narrow paddled boat reads the same backwards.", "Kayak"},
			{"Rearrange LISTEN to get this word meaning quiet.", "Silent"},
			{"Add one letter to LATE to get a flat dinner dish.", "Plate"},
			{"This seven-letter word for a fast vehicle reads the same backwards.", "Racecar"},
			{"Rearrange DORMITORY into two words describing a messy space.", "Dirty room"},
		}},
		{"Art & Design", [rows]clue{
			{"This artist painted the Mona Lisa.", "Leonardo da Vinci"},
			{"This Dutch painter created The Starry Night in 1889.", "Vincent van Gogh"},
			{"This Spanish artist painted Guernica.", "Pablo Picasso"},
			{"This Japanese artist created the woodblock print The Great Wave off Kanagawa.", "Katsushika Hokusai"},
			{"This architect founded the Bauhaus school in Weimar.", "Walter Gropius"},
		}},
	},
}
