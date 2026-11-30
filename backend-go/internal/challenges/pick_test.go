package challenges

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

func raw(s string) db.NullRawJSON { return db.NullRawJSON{V: []byte(s), Valid: true} }

func TestParseConditions(t *testing.T) {
	assert.Equal(t, Conditions{}, ParseConditions(db.NullRawJSON{}))
	assert.Equal(t, Conditions{}, ParseConditions(raw("null")))
	assert.Equal(t, Conditions{}, ParseConditions(raw("{}")))
	c := ParseConditions(raw(`{"modes":["cycle"],"phases":["pms","luteal"],"symptoms":[]}`))
	assert.Equal(t, []string{"cycle"}, c.Modes)
	assert.Equal(t, []string{"pms", "luteal"}, c.Phases)
	assert.Equal(t, 2, c.Specificity(), "an empty list does not count")
	assert.True(t, ParseConditions(raw(`{"modes":"cycle"}`)).Broken)
	assert.True(t, ParseConditions(raw(`oops`)).Broken)
	assert.Equal(t, Conditions{Modes: []string{"a"}, Phases: []string{}, Symptoms: []string{"x", "y"}},
		Conditions{Modes: []string{"a", "a"}, Symptoms: []string{"x", "y", "x"}}.Normalized())
}

func TestConditionsMatch(t *testing.T) {
	cycle := User{Mode: "cycle", Phase: "luteal", PMS: true, Symptoms: []string{"cramps", "fatigue"}}
	cases := []struct {
		name string
		c    Conditions
		u    User
		want bool
	}{
		{"no conditions: everyone", Conditions{}, User{}, true},
		{"broken never matches", Conditions{Broken: true}, cycle, false},
		{"mode in list", Conditions{Modes: []string{"ttc", "cycle"}}, cycle, true},
		{"mode not in list", Conditions{Modes: []string{"pregnancy"}}, cycle, false},
		{"phase", Conditions{Phases: []string{"luteal"}}, cycle, true},
		{"other phase", Conditions{Phases: []string{"menstrual"}}, cycle, false},
		{"pms while in the PMS window", Conditions{Phases: []string{"pms"}}, User{Mode: "ttc", Phase: "luteal", PMS: true}, true},
		{"pms outside the window", Conditions{Phases: []string{"pms"}}, User{Mode: "cycle", Phase: "luteal"}, false},
		{"pms with an unknown phase", Conditions{Phases: []string{"pms"}}, User{Mode: "teen", Phase: "unknown", PMS: true}, false},
		{"phase never matches unknown", Conditions{Phases: []string{"luteal", "menstrual"}}, User{Mode: "cycle", Phase: "unknown"}, false},
		{"phase needs a cycle mode", Conditions{Phases: []string{"luteal"}}, User{Mode: "pregnancy", Phase: "luteal"}, false},
		{"no phase", Conditions{Phases: []string{"luteal"}}, User{Mode: "cycle"}, false},
		{"one of the symptoms logged today", Conditions{Symptoms: []string{"headache", "fatigue"}}, cycle, true},
		{"none logged", Conditions{Symptoms: []string{"headache"}}, cycle, false},
		{"AND across lists", Conditions{Modes: []string{"cycle"}, Phases: []string{"pms"}, Symptoms: []string{"cramps"}}, cycle, true},
		{"AND fails on one list", Conditions{Modes: []string{"cycle"}, Phases: []string{"menstrual"}, Symptoms: []string{"cramps"}}, cycle, false},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, tc.c.Matches(tc.u), tc.name)
	}
}

func TestUserOf(t *testing.T) {
	u := UserOf(rules.Facts{FactMode: "ttc", FactLifeMode: "cycle", FactMainPhase: "fertile", FactPMS: true,
		FactSymptoms: []string{"acne"}})
	assert.Equal(t, User{Mode: "ttc", Phase: "fertile", PMS: true, Symptoms: []string{"acne"}}, u, "the engine mode wins")
	u = UserOf(rules.Facts{FactLifeMode: "teen", FactSymptoms: []any{"cramps", 3}})
	assert.Equal(t, User{Mode: "teen", Symptoms: []string{"cramps"}}, u, "life mode without an engine mode")
	assert.Equal(t, User{}, UserOf(nil))
}

func TestSeedIsPHPCrc32(t *testing.T) {
	// php -r 'echo crc32("1018:2026-09-23");'
	assert.Equal(t, uint32(2956981644), Seed(1018, civildate.MustParse("2026-09-23")))
}

func TestPick_TiersAndSeed(t *testing.T) {
	day := civildate.MustParse("2026-09-23")
	general := []Suggestion{{ID: 1}, {ID: 2}, {ID: 3}}
	u := User{Mode: "cycle", Phase: "luteal", PMS: true, Symptoms: []string{"cramps"}}

	_, ok := Pick(nil, u, 1018, day)
	assert.False(t, ok, "empty pool")

	// general only: crc32 % 3 over the pool in admin order
	s, ok := Pick(general, u, 1018, day)
	assert.True(t, ok)
	assert.Equal(t, general[2956981644%3].ID, s.ID)
	again, _ := Pick(general, u, 1018, day)
	assert.Equal(t, s.ID, again.ID, "stable for the day")
	seen := map[uint64]bool{}
	for d := range 30 {
		p, _ := Pick(general, u, 1018, day.AddDays(d))
		seen[p.ID] = true
	}
	assert.Len(t, seen, 3, "rotates across days")

	// a fitting phase suggestion beats the general ones; a two-list match beats a one-list match
	pms := Suggestion{ID: 10, Conditions: Conditions{Phases: []string{PhasePMS}}}
	pmsCramps := Suggestion{ID: 11, Conditions: Conditions{Phases: []string{PhasePMS}, Symptoms: []string{"cramps"}}}
	s, _ = Pick(append(general, pms), u, 1018, day)
	assert.Equal(t, uint64(10), s.ID)
	s, _ = Pick(append([]Suggestion{pmsCramps}, append(general, pms)...), u, 1018, day)
	assert.Equal(t, uint64(11), s.ID)

	// a specific suggestion that does not match never wins; the general tier answers
	preg := Suggestion{ID: 12, Conditions: Conditions{Modes: []string{"pregnancy"}, Symptoms: []string{"nausea"}}}
	s, _ = Pick(append(general, preg), u, 1018, day)
	assert.LessOrEqual(t, s.ID, uint64(3))

	// several in the top tier: the seed picks among them only
	tier := []Suggestion{{ID: 20}, {ID: 21, Conditions: Conditions{Modes: []string{"cycle"}}}, {ID: 22, Conditions: Conditions{Symptoms: []string{"cramps"}}}}
	s, _ = Pick(tier, u, 1018, day)
	assert.Equal(t, []uint64{21, 22}[2956981644%2], s.ID)

	// nothing matches at all
	_, ok = Pick([]Suggestion{preg}, u, 1018, day)
	assert.False(t, ok)
}

func TestNeed(t *testing.T) {
	assert.Empty(t, Need([]Suggestion{{ID: 1}}), "general suggestions read no fact")
	assert.Equal(t, []string{FactMode, FactLifeMode}, Need([]Suggestion{{Conditions: Conditions{Modes: []string{"ttc"}}}}))
	assert.Equal(t, []string{FactMode, FactLifeMode, FactMainPhase, FactPMS, FactSymptoms},
		Need([]Suggestion{{Conditions: Conditions{Phases: []string{"pms"}}}, {Conditions: Conditions{Symptoms: []string{"acne"}}}}))
}

func TestOptionsAreKnownCodes(t *testing.T) {
	assert.Contains(t, Symptoms(), "cramps")
	assert.Contains(t, Symptoms(), "poor_sleep")
	assert.Equal(t, PhasePMS, Phases[len(Phases)-1])
}
