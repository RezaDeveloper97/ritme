package vitals

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

func TestPregnancyClassification(t *testing.T) {
	day := civildate.MustParse("2026-10-21")
	bp := func(s, d float64, pregnant bool) (string, bool) {
		r := Reading{Type: TypeBP, Date: day, Systolic: s, Diastolic: d, Pregnant: pregnant}
		return r.Class(), r.Urgent()
	}
	for _, tc := range []struct {
		s, d   float64
		class  string
		urgent bool
	}{
		{139, 89, ClassNormal, false}, {140, 80, ClassStage2, false}, {120, 90, ClassStage2, false},
		{159, 109, ClassStage2, false}, {160, 80, ClassCrisis, true}, {120, 110, ClassCrisis, true},
	} {
		c, u := bp(tc.s, tc.d, true)
		assert.Equal(t, tc.class, c, "%v/%v", tc.s, tc.d)
		assert.Equal(t, tc.urgent, u, "%v/%v", tc.s, tc.d)
	}
	c, u := bp(160, 100, false)
	assert.Equal(t, ClassStage2, c, "not pregnant: ACC/AHA unchanged")
	assert.False(t, u)
	assert.Empty(t, AlertRule(Reading{Type: TypeBP, Date: day, Systolic: 165, Diastolic: 112, Pregnant: true}),
		"the severe range is the pregnancy engine's, not the vitals copy")

	g := func(v float64, ctx string, pregnant bool) string {
		return Reading{Type: TypeGlucose, Date: day, MgDl: v, Context: ctx, Pregnant: pregnant}.Class()
	}
	assert.Equal(t, ClassInRange, g(94, ContextFasting, true))
	assert.Equal(t, ClassHigh, g(95, ContextFasting, true))
	assert.Equal(t, ClassInRange, g(99, ContextFasting, false))
	assert.Equal(t, ClassInRange, g(119, ContextAfterMeal, true))
	assert.Equal(t, ClassHigh, g(120, ContextAfterMeal, true))
	assert.Equal(t, ClassVeryHigh, g(200, ContextAfterMeal, true))
	assert.Equal(t, ClassInRange, g(130, ContextRandom, true), "random keeps the ADA band")
	assert.Equal(t, ClassInRange, g(120, ContextAfterMeal, false))

	_, ok := PregnancyReading(Reading{Type: TypeHR, Pulse: 80})
	assert.False(t, ok)
	in, ok := PregnancyReading(Reading{Type: TypeGlucose, MgDl: 120, Context: ContextAfterMeal})
	assert.True(t, ok)
	assert.Equal(t, "two_hour", in.Slot)
}

func TestPregnancyModalJSON(t *testing.T) {
	cp := AlertCopy{}
	a := jsonx.Obj("rule_key", "bp_high", "level", "urgent", "title", "T", "what_we_saw", "W", "advice", "A",
		"contact", "C", "actions", []any{jsonx.Obj("key", "call", "label", "Call"), jsonx.Obj("key", "open_week", "label", "x"),
			jsonx.Obj("key", "ack", "label", "Ok")})
	m := cp.PregnancyModalJSON(a, "en", "fa").(*jsonx.OrderedMap)
	rule, _ := m.Get("rule")
	assert.Equal(t, "pregnancy_bp_high", rule)
	acts, _ := m.Get("actions")
	assert.Len(t, acts, 2)
	phone, _ := acts.([]any)[0].(*jsonx.OrderedMap).Get("phone")
	assert.Equal(t, "115", phone, "the vitals urgent copy's number")
	a.Set("level", "follow_up")
	assert.Nil(t, cp.PregnancyModalJSON(a, "en", "fa"))
}

// BE07-3 / BE07-4: a pregnant user's report averages, BP target and glucose target band use the pregnancy table.
func TestPregnancyReportAverageAndTargets(t *testing.T) {
	d1, d2 := civildate.MustParse("2026-10-20"), civildate.MustParse("2026-10-21")
	rs := []Reading{
		{Type: TypeBP, Date: d2, Systolic: 136, Diastolic: 86, Pregnant: true},
		{Type: TypeBP, Date: d1, Systolic: 132, Diastolic: 84, Pregnant: true},
	}
	assert.Equal(t, ClassNormal, ClassifyBPAverage(rs, 134, 85))
	notPreg := []Reading{{Type: TypeBP, Date: d2, Systolic: 136, Diastolic: 86}, {Type: TypeBP, Date: d1, Systolic: 132, Diastolic: 84}}
	assert.Equal(t, ClassStage1, ClassifyBPAverage(notPreg, 134, 85), "outside pregnancy ACC/AHA")
	mixed := []Reading{{Type: TypeBP, Date: d1, Systolic: 132, Diastolic: 84}, {Type: TypeBP, Date: d2, Systolic: 136, Diastolic: 86, Pregnant: true}}
	assert.Equal(t, ClassNormal, ClassifyBPAverage(mixed, 134, 85), "latest reading's day decides")
	assert.Empty(t, ClassifyBPAverage(nil, 134, 85))

	rng := Range{Key: "7d", From: d2.AddDays(-6), To: d2}
	rep := Report(TypeBP, rs, rng, "")
	b, err := json.Marshal(rep)
	require.NoError(t, err)
	var out struct {
		Average struct {
			Classification struct {
				Code string `json:"code"`
			} `json:"classification"`
		} `json:"average"`
		Target struct {
			Sys float64 `json:"systolic_max"`
			Dia float64 `json:"diastolic_max"`
		} `json:"target"`
	}
	require.NoError(t, json.Unmarshal(b, &out))
	assert.Equal(t, ClassNormal, out.Average.Classification.Code)
	assert.EqualValues(t, 140, out.Target.Sys)
	assert.EqualValues(t, 90, out.Target.Dia)

	b, err = json.Marshal(Report(TypeBP, notPreg, rng, ""))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, &out))
	assert.Equal(t, ClassStage1, out.Average.Classification.Code)
	assert.EqualValues(t, 120, out.Target.Sys)
	assert.EqualValues(t, 80, out.Target.Dia)

	th := ThresholdsOn(d2)
	gj := func(ctx string, pregnant bool) any {
		v, _ := glucoseTargetJSON(th, ctx, Reading{Type: TypeGlucose, Date: d2, Context: ctx, Pregnant: pregnant}).Get("max")
		return v
	}
	assert.EqualValues(t, 95, gj(ContextFasting, true))
	assert.EqualValues(t, 120, gj(ContextAfterMeal, true))
	assert.EqualValues(t, 100, gj(ContextFasting, false))
	assert.EqualValues(t, th.GlucoseBands[ContextRandom].TargetMax, gj(ContextRandom, true), "random keeps the ADA band")
}
