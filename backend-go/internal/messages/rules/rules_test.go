package rules_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

func rule(id uint64, kind string, prio int) rules.Rule {
	return rules.Rule{
		ID: id, Level: rules.LevelInfo, Kind: kind, Priority: prio, Placement: "smart_tip",
		Content: rules.Content{A: rules.Variant{Title: "t", Body: "b"}}, ABSplit: 50,
		HoursFrom: -1, HoursTo: -1, AudiencePercent: 100, Status: rules.StatusApproved, IsActive: true,
	}
}

var noon = time.Date(2026, 10, 11, 12, 0, 0, 0, civildate.Tehran)

func TestABStableAndSplit(t *testing.T) {
	r := rule(42, rules.KindProduct, 30)
	r.VariantsEnabled = true
	r.Content.B = &rules.Variant{Title: "tb", Body: "bb"}
	r.ABSplit = 50
	counts := map[string]int{}
	for u := uint64(1); u <= 2000; u++ {
		v := r.Assign(u)
		assert.Equal(t, v, r.Assign(u), "stable per user")
		counts[v]++
	}
	assert.InDelta(t, 1000, counts["a"], 150)
	r.ABSplit = 100
	// split is a percent of A; at 99 almost everyone is A and the assignment of a user that stays A is monotonic.
	r.VariantsEnabled = false
	assert.Equal(t, "a", r.Assign(5), "variants off → always A")
}

func TestAudienceMonotonic(t *testing.T) {
	r := rule(7, rules.KindProduct, 30)
	r.AudiencePercent = 10
	in10 := map[uint64]bool{}
	for u := uint64(1); u <= 1000; u++ {
		in10[u] = r.InAudience(u)
	}
	r.AudiencePercent = 50
	n := 0
	for u := uint64(1); u <= 1000; u++ {
		if in10[u] {
			assert.True(t, r.InAudience(u), "a user inside 10% stays inside at 50%")
		}
		if r.InAudience(u) {
			n++
		}
	}
	assert.InDelta(t, 500, n, 80)
}

func TestConditionsGroupsAndExceptions(t *testing.T) {
	r := rule(1, rules.KindClinical, 60)
	r.Groups = []rules.Group{
		{Op: "and", Items: []rules.Condition{
			{Fact: "mode", Op: "in", Value: []any{"cycle", "ttc"}},
			{Fact: "days_to_period", Op: "between", Value: []any{1.0, 4.0}},
		}},
		{Op: "or", Items: []rules.Condition{
			{Fact: "subphase", Op: "eq", Value: "late_luteal"},
			{Fact: "is_pms_window", Op: "eq", Value: true},
		}},
	}
	r.Exceptions = []rules.Condition{{Fact: "requires_user_input", Op: "eq", Value: true}}
	f := rules.Facts{"mode": "cycle", "days_to_period": 3.0, "subphase": "early_follicular", "is_pms_window": true}
	assert.True(t, rules.MatchRule(&r, f))
	f["is_pms_window"] = false
	assert.False(t, rules.MatchRule(&r, f), "neither OR branch holds")
	f["is_pms_window"], f["days_to_period"] = true, 9.0
	assert.False(t, rules.MatchRule(&r, f), "between fails")
	f["days_to_period"], f["requires_user_input"] = 3.0, true
	assert.False(t, rules.MatchRule(&r, f), "the exception removes the rule")
	assert.False(t, rules.Match(rules.Condition{Fact: "missing", Op: "gt", Value: 1.0}, f), "a missing fact matches nothing")
	assert.True(t, rules.Match(rules.Condition{Fact: "missing", Op: "ne", Value: 1.0}, f))
	assert.True(t, rules.Match(rules.Condition{Fact: "symptoms", Op: "contains", Value: "nausea"}, rules.Facts{"symptoms": []string{"nausea"}}))
}

func TestWindowAndHours(t *testing.T) {
	r := rule(1, rules.KindProduct, 30)
	r.HoursFrom, r.HoursTo = 8, 22
	r.StartsOn = civildate.MustParse("2026-10-01")
	assert.True(t, rules.InWindow(&r, noon))
	assert.False(t, rules.InWindow(&r, time.Date(2026, 10, 11, 23, 0, 0, 0, civildate.Tehran)))
	r.EndsOn = civildate.MustParse("2026-10-10")
	assert.False(t, rules.InWindow(&r, noon), "ended")
	r.EndsOn, r.HoursFrom, r.HoursTo = civildate.Date{}, 22, 6
	assert.True(t, rules.InWindow(&r, time.Date(2026, 10, 11, 1, 0, 0, 0, civildate.Tehran)), "overnight window wraps")
}

func TestValidate(t *testing.T) {
	cap := 1
	ok := rules.Input{Title: "x", Level: rules.LevelInfo, Kind: rules.KindProduct, Priority: 30, Placement: "daily_challenge",
		Content: rules.Content{A: rules.Variant{Title: "{name} hi", Body: "b"}}, CapCount: &cap, CapPeriod: "day"}
	assert.Empty(t, ok.Validate())

	bad := ok
	bad.Priority = 500
	assert.Contains(t, bad.Validate(), "priority", "product outside 1-99")
	bad = ok
	bad.Placement = "urgent_modal"
	assert.Contains(t, bad.Validate(), "placement", "product never on urgent paths")
	bad = ok
	bad.Level = rules.LevelWorthFollowUp
	e := bad.Validate()
	assert.Contains(t, e, "content.seen")
	assert.Contains(t, e, "content.confidence")
	bad = ok
	bad.Level, bad.Kind, bad.Priority = rules.LevelFollowSoon, rules.KindProduct, 30
	assert.Contains(t, bad.Validate(), "level", "follow up soon is safety / clinical only")
	bad = ok
	bad.Content.A.Body = "{bogus}"
	assert.Contains(t, bad.Validate(), "content.a")
	bad = ok
	bad.CapCount = nil
	assert.Contains(t, bad.Validate(), "caps", "product needs a daily or weekly cap")
	bad = ok
	bad.VariantsEnabled = true
	assert.Contains(t, bad.Validate(), "content.b")

	safety := rules.Input{Title: "bp", Level: rules.LevelFollowSoon, Kind: rules.KindSafety, Priority: 1000, Placement: "urgent_modal",
		Content: rules.Content{A: rules.Variant{Title: "t", Body: "b"}, Seen: "s", Confidence: "c", Contact: "tel"}}
	assert.Empty(t, safety.Validate())
	assert.True(t, rules.NeedsMedicalApproval(safety.Level, safety.Kind))
	assert.False(t, rules.NeedsMedicalApproval(rules.LevelInfo, rules.KindProduct))
}

func TestConflictsAndRender(t *testing.T) {
	a := rule(1, rules.KindClinical, 60)
	a.Groups = []rules.Group{{Op: "and", Items: []rules.Condition{{Fact: "mode", Op: "eq", Value: "cycle"}}}}
	b := rule(2, rules.KindClinical, 55)
	b.Groups = []rules.Group{{Op: "and", Items: []rules.Condition{{Fact: "mode", Op: "eq", Value: "cycle"}}}}
	c := rule(3, rules.KindSafety, 1000)
	c.Groups = []rules.Group{{Op: "and", Items: []rules.Condition{{Fact: "bp", Op: "gt", Value: 180.0}}}}
	d := rule(4, rules.KindClinical, 40)
	d.Placement = "push"
	cs := rules.FindConflicts(&a, []rules.Rule{a, b, c, d})
	require.Len(t, cs, 1, "same placement + shared fact only")
	assert.Equal(t, "this", cs[0].Winner)

	out, ok := rules.Render("{name}، {days_to_period} روز", rules.Facts{"name": "سارا", "days_to_period": 3.0})
	assert.True(t, ok)
	assert.Equal(t, "سارا، 3 روز", out)
	_, ok = rules.Render("{name}", rules.Facts{})
	assert.False(t, ok)
}

// T-M9-38: every allowed {variable} is a fact the engine supplies; pms_start_day and top_symptoms (never filled) are
// rejected by the editor, and a text using one never renders.
func TestValidate_VariablesAreSuppliedFacts(t *testing.T) {
	cap := 1
	in := rules.Input{Title: "x", Level: rules.LevelInfo, Kind: rules.KindProduct, Priority: 30, Placement: "daily_challenge",
		CapCount: &cap, CapPeriod: "day"}
	for _, v := range []string{"pms_start_day", "top_symptoms"} {
		assert.NotContains(t, rules.Variables, v)
		in.Content = rules.Content{A: rules.Variant{Title: "{" + v + "}", Body: "b"}}
		assert.Contains(t, in.Validate(), "content.a", v)
	}
	for _, v := range []string{"days_late", "days_to_period", "cycle_day", "phase", "subphase", "preg_labor_minutes", "meno_hrt_name"} {
		in.Content = rules.Content{A: rules.Variant{Title: "{" + v + "}", Body: "b"}}
		assert.Empty(t, in.Validate(), v)
	}
	out, ok := rules.Render("{days_late}", rules.Facts{"days_late": 8.0})
	assert.True(t, ok)
	assert.Equal(t, "8", out)
}
