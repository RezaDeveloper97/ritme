package cycletips

import (
	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/messages/rules"
)

// TTCDefs are the TTC home's messages as engine rules (D-216, goose 00138). tip.ttc.lh_test is «take an LH test
// today»: trying to conceive, in the fertile window, and no LH result logged today — the card the home used to
// decide by itself (LhTipCard). It outranks the symptom and combination tips on such a day: the test only helps
// inside the window.
var TTCDefs = []Def{{
	Key: KeyPrefix + "ttc.lh_test", Name: "TTC smart tip: take an LH test today", Prio: prioLHTest,
	Groups: all(cond("mode", "eq", "ttc"), cond("main_phase", "eq", "fertile"), cond(facts.LHLoggedToday, "eq", false)),
	Topics: []string{rules.TopicFertileWindow},
	titles: map[string]string{"fa": "امروز تست LH بزن", "en": "Take an LH test today"},
	bodies: map[string]string{
		"fa": "بین ساعت ۱۰ صبح تا ۸ شب، وقتی چند ساعت ادرار نکرده\u200cای. تست مثبت یعنی تخمک\u200cگذاری در ۲۴ تا ۳۶ ساعت آینده.",
		"en": "Between 10 am and 8 pm, after a few hours without urinating. A positive result means ovulation within the next 24–36 hours.",
	},
}}

// prioLHTest is above every combination tip (prioCorrelation + 10·n) and inside the clinical band (≤ 799).
const prioLHTest = 790
