package cycletips

import (
	"strconv"

	"github.com/ritme/backend-go/internal/messages/rules"
)

// PregnancyDefs are the pregnancy home's messages as engine rules (D-216, goose 00135):
//   - smart_tip (clinical): a symptom logged today (tip.preg.symptom.*, the legacy pregnancy_override copy) and a
//     combination of today's symptoms (tip.preg.corr.*, correlation_pregnancy + correlation_common). A quiet day has
//     no rule: the card shows the week's tip, which is weekly content (pregnancy_week_tip), not a message.
//   - daily_advice (content): this trimester's nutrition, sleep and exercise line (advice.preg.<topic>.t<n>), shown
//     under the card.
//
// The legacy fallbacks (pregnancy_base, pregnancy_week milestones, pregnancy_trimester) only filled an empty week
// tip; every week 1–42 has one (goose 00005), so they are retired with the rest (registry.Retired, goose 00135).
var PregnancyDefs = buildPregnancyDefs()

var pregnant = cond("mode", "eq", "pregnancy")

func buildPregnancyDefs() []Def {
	var out []Def
	corr := []struct {
		group, item string
		when        []rules.Condition
		fa, en      string
	}{
		{"correlation_pregnancy", "first_trimester_combo", []rules.Condition{cond("pregnancy_trimester", "eq", 1), has("nausea"),
			has("fatigue")}, "تهوع و خستگی با هم", "Nausea and tiredness together"},
		{"correlation_pregnancy", "third_trimester_discomfort", []rules.Condition{cond("pregnancy_trimester", "eq", 3),
			oneOf("backache", "fatigue")}, "ناراحتی\u200cهای سه\u200cماههٔ سوم", "Third-trimester discomfort"},
		{"correlation_pregnancy", "pregnancy_mood", []rules.Condition{cond("is_premium", "eq", true),
			oneOf("mood_sad", "mood_anxious")}, "حال روحی در بارداری", "Mood in pregnancy"},
		{"correlation_common", "dehydration_indicator", []rules.Condition{has("headache"), has("fatigue")},
			"شاید کم\u200cآبی", "Possibly dehydration"},
		{"correlation_common", "sleep_deprivation", []rules.Condition{has("poor_sleep"), has("low_energy")},
			"کم\u200cخوابی", "Short on sleep"},
	}
	for i, c := range corr {
		out = append(out, Def{
			Key: KeyPrefix + "preg.corr." + c.item, Name: "Pregnancy smart tip: " + c.item,
			Prio: prioCorrelation + 10*(len(corr)-i), Groups: all(append([]rules.Condition{pregnant}, c.when...)...),
			group: c.group, item: c.item, titles: map[string]string{"fa": c.fa, "en": c.en},
		})
	}
	sym := []struct {
		item string
		when rules.Condition
	}{
		{"nausea", oneOf("nausea", "vomiting")},
		{"fatigue", oneOf("fatigue", "low_energy")},
		{"backache", has("backache")},
		{"anxiety", oneOf("mood_anxious", "mood_sad")},
	}
	for i, x := range sym {
		out = append(out, Def{
			Key: KeyPrefix + "preg.symptom." + x.item, Name: "Pregnancy smart tip: " + x.item + " logged today",
			Prio: prioSymptom + 10*(len(sym)-i), Groups: all(pregnant, x.when),
			group: "pregnancy_override", item: x.item,
		})
	}
	topics := []struct {
		group, name string
		prio        int
		fa, en      string
	}{
		{"nutrition_trimester", "nutrition", 130, "تغذیه", "Nutrition"},
		{"sleep_trimester", "sleep", 120, "خواب", "Sleep"},
		{"exercise_trimester", "exercise", 110, "ورزش", "Exercise"},
	}
	for _, tp := range topics {
		for tri := 1; tri <= 3; tri++ {
			n := strconv.Itoa(tri)
			out = append(out, Def{
				Key: AdvicePrefix + "preg." + tp.name + ".t" + n, Name: "Pregnancy advice: " + tp.name + " · trimester " + n,
				Prio: tp.prio, Groups: all(pregnant, cond("pregnancy_trimester", "eq", tri)),
				Slot: "daily_advice", Kind: rules.KindContent,
				group: tp.group, item: n, titles: map[string]string{"fa": tp.fa, "en": tp.en},
			})
		}
	}
	return out
}

// AdvicePrefix starts the rule_key of the daily_advice rules of this package.
const AdvicePrefix = "advice."
