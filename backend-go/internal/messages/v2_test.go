package messages

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/messages/events"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/messages/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
	pstore "github.com/ritme/backend-go/internal/pregnancy/store"
	pregv2 "github.com/ritme/backend-go/internal/pregnancy/v2"
)

func lmpProfile(lmp civildate.Date) *pstore.PregnancyProfile {
	return &pstore.PregnancyProfile{
		AgeSource: sql.NullString{String: "lmp", Valid: true},
		LmpDate:   civildate.NullDate{Date: lmp, Valid: true},
	}
}

// T-M9-03: pregnancy_week is the gestational week of the pregnancy screens (it used to be negative: DiffDays is
// other − d).
func TestPregnancyWeek_FromDating(t *testing.T) {
	today := civildate.MustParse("2026-10-21")

	week, ok := pregnancyWeek(lmpProfile(today.AddDays(-70)), today)
	require.True(t, ok)
	assert.InDelta(t, 11.0, week, 0)

	week, ok = pregnancyWeek(lmpProfile(today), today)
	require.True(t, ok)
	assert.InDelta(t, 1.0, week, 0)

	// The same number the pregnancy v2 screens show.
	p := lmpProfile(today.AddDays(-100))
	d, ok := pregv2.Resolve(p, today)
	require.True(t, ok)
	week, ok = pregnancyWeek(p, today)
	require.True(t, ok)
	assert.InDelta(t, float64(d.CurrentWeek()), week, 0)

	_, ok = pregnancyWeek(nil, today)
	assert.False(t, ok)
	_, ok = pregnancyWeek(&pstore.PregnancyProfile{AgeSource: sql.NullString{String: "lmp", Valid: true}}, today)
	assert.False(t, ok, "no LMP → no fact")
}

func TestPregnancyWeek_V2RuleBetweenMatches(t *testing.T) {
	today := civildate.MustParse("2026-10-21")
	week, ok := pregnancyWeek(lmpProfile(today.AddDays(-70)), today)
	require.True(t, ok)
	facts := rules.Facts{"mode": "pregnancy", "pregnancy_week": week}
	r := rules.Rule{Groups: []rules.Group{{Op: "and", Items: []rules.Condition{
		{Fact: "pregnancy_week", Op: "between", Value: []any{10.0, 12.0}},
	}}}}
	assert.True(t, rules.MatchRule(&r, facts))
}

// BE02-7: without Redis the duplicate-impression check is per slot, like the Redis mark: a shown row of the rule in
// another slot (or another rule, or an older day) does not make a client impression a duplicate.
func TestShownToday_PerSlot(t *testing.T) {
	rows := []store.ListUserMessageEventStatsRow{
		{RuleID: 7, Event: events.Shown, Slot: "daily_advice", DayCount: 1},
		{RuleID: 7, Event: events.Clicked, Slot: "smart_tip", DayCount: 3},
		{RuleID: 7, Event: events.Shown, Slot: "home_banner", DayCount: 0, WeekCount: 2},
		{RuleID: 8, Event: events.Shown, Slot: "smart_tip", DayCount: 1},
	}
	assert.True(t, shownToday(rows, 7, "daily_advice"))
	assert.False(t, shownToday(rows, 7, "smart_tip"), "another slot / another event")
	assert.False(t, shownToday(rows, 7, "home_banner"), "not today")
	assert.False(t, shownToday(rows, 9, "smart_tip"), "another rule")
	assert.False(t, shownToday(nil, 7, "daily_advice"))
}
