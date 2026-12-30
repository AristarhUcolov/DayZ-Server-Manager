// Copyright (c) 2026 Aristarh Ucolov.
//
// Holidays. DayZ ships everything for them — Christmas trees with gifts under
// them, Santa's sleighs, reindeer, spooky infected, bonfires, costumes — and
// leaves it switched off in the mission's files: the events are not active and
// the things have nothing on the map (nominal 0). A holiday switches its part
// on and, when it is over, puts every value back as it was (sync.go).
//
// Nothing is downloaded and nothing of the game is copied: the panel only
// changes numbers in the server's own files.
package season

import (
	"fmt"
	"strings"
	"time"
)

// Item is a thing a holiday puts on the map: how many of them at the usual
// amount, and the category it gets when its entry names none.
type Item struct {
	Class string
	N     int
	Cat   string
}

// Part is one thing a holiday brings; the admin can leave it out.
type Part struct {
	ID string
	// Event is switched on, With along with it (the infected at the sleighs).
	Event string
	With  []string
	Zones bool // the event needs places in env/zombie_territories.xml
	Items []Item
	Deer  bool // reindeer in the place of the deer
	Goats bool // black goats
}

// Season is one holiday.
type Season struct {
	ID string
	// From and To are its usual days, "MM-DD"; "" when only the admin knows
	// them (the server's birthday) or they move every year (Easter).
	From, To string
	Parts    []Part
}

func many(n int, cat, format string, names ...string) []Item {
	out := make([]Item, 0, len(names))
	for _, s := range names {
		out = append(out, Item{fmt.Sprintf(format, s), n, cat})
	}
	return out
}

func join(lists ...[]Item) []Item {
	var out []Item
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func giftBoxes(n int) []Item {
	var out []Item
	for _, size := range []string{"Large", "Medium", "Small"} {
		out = append(out, many(n, "containers", "GiftBox_"+size+"_%s", "1", "2", "3", "4")...)
	}
	return out
}

func witches(crown string) []Item {
	return join(
		many(12, "clothes", "%s", "WitchHat", "EyeMask_Dead", "CrookedNose", crown),
		many(8, "clothes", "WitchHood_%s", "Black", "Brown", "Red"),
		[]Item{{"Broom_Birch", 18, "tools"}, {"Cauldron", 12, "containers"}},
	)
}

var fireworks = []Item{{"FireworksLauncher", 18, "tools"}, {"Anniversary_FireworksLauncher", 12, "tools"}}

// All lists the holidays in the order of the year, the server's own one last.
var All = []Season{
	{ID: "newyear", From: "12-15", To: "01-10", Parts: []Part{
		{ID: "trees", Event: "StaticChristmasTree"},
		{ID: "sleighs", Event: "StaticSantaCrash", With: []string{"InfectedSanta"}},
		{ID: "gifts", Items: join(giftBoxes(12), many(12, "food", "Candycane_%s", "Green", "Red", "RedGreen", "Yellow"),
			[]Item{{"XmasBaseballBat", 30, "tools"}, {"XmasLights", 80, "tools"}})},
		{ID: "clothes", Items: join(
			[]Item{{"SantasHat", 20, "clothes"}, {"SantasBeard", 25, "clothes"}, {"MorozkoHat", 15, "clothes"}},
			many(12, "clothes", "ChristmasHeadband_%s", "Antlers", "Gingerbread", "Trees"),
			many(12, "clothes", "Sweater_Christmas%s", "Blue", "Green", "Red"),
			many(6, "clothes", "WoolGloves%s", "_ChristmasBlue", "_ChristmasRed", "Fingerless_ChristmasBlue", "Fingerless_ChristmasRed"),
			many(10, "clothes", "EyeMask_%s", "Christmas", "NewYears"))},
		{ID: "deer", Deer: true},
		{ID: "fireworks", Items: fireworks},
	}},
	{ID: "valentines", From: "02-10", To: "02-17", Parts: []Part{
		{ID: "love", Items: []Item{{"Ammo_CupidsBolt", 30, "weapons"}, {"EyeMask_Valentines", 25, "clothes"}, {"Bear_Pink", 50, "containers"}}},
	}},
	{ID: "easter", Parts: []Part{
		{ID: "eggs", Items: []Item{{"EasterEgg", 40, "tools"}}},
	}},
	{ID: "walpurgis", From: "04-25", To: "05-03", Parts: []Part{
		{ID: "bonfires", Event: "StaticBonfire"},
		{ID: "witches", Items: witches("LeafCrown_Spring")},
		{ID: "goats", Goats: true},
	}},
	{ID: "halloween", From: "10-20", To: "11-05", Parts: []Part{
		{ID: "spooky", Event: "InfectedSpooky", Zones: true},
		{ID: "witches", Items: append(witches("LeafCrown_Autumn"), Item{"PumpkinHelmet", 15, "clothes"})},
		{ID: "goats", Goats: true},
	}},
	{ID: "birthday", Parts: []Part{
		{ID: "boxes", Items: giftBoxes(12)},
		{ID: "party", Items: []Item{{"HipPack_Party", 15, "containers"}, {"EyeMask_NewYears", 15, "clothes"}, {"Tshirt_10thAnniversary", 15, "clothes"}, {"PartyTent_Lunapark", 20, "containers"}}},
		{ID: "fireworks", Items: fireworks},
	}},
}

// Find returns a holiday by its id, or nil.
func Find(id string) *Season {
	for i := range All {
		if All[i].ID == id {
			return &All[i]
		}
	}
	return nil
}

// ValidDay reports a day of the year written "MM-DD" (February has 29).
func ValidDay(s string) bool {
	_, err := time.Parse("2006-01-02", "2024-"+s)
	return err == nil && len(s) == 5
}

// InDays reports whether a day falls into from…to, both days included; the
// span may go over the turn of the year.
func InDays(t time.Time, from, to string) bool {
	if !ValidDay(from) || !ValidDay(to) {
		return false
	}
	d := t.Format("01-02")
	if from <= to {
		return from <= d && d <= to
	}
	return d >= from || d <= to
}

// NextDay is the next time a day comes, today included: midnight in t's zone.
func NextDay(t time.Time, day string) time.Time {
	if !ValidDay(day) {
		return time.Time{}
	}
	for y := t.Year(); y <= t.Year()+8; y++ { // 29 February takes a few
		d, err := time.ParseInLocation("2006-01-02", fmt.Sprintf("%04d-%s", y, day), t.Location())
		if err == nil && !d.Before(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())) {
			return d
		}
	}
	return time.Time{}
}

// Amounts the admin can choose, in percent of the usual number of things.
const (
	AmountFew    = 50
	AmountNormal = 100
	AmountMany   = 200
)

func scaled(n, percent int) int {
	if percent <= 0 {
		percent = AmountNormal
	}
	if n = (n*percent + 50) / 100; n < 1 {
		n = 1
	}
	return n
}

func hasFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}
