package registry

// AlertGroup holds the level legend of the pregnancy Alerts screen. The alert rules themselves are preg.* message
// rules (goose 00113; their texts are edited on the rule); goose 00136 removed the old per-rule rows.
const AlertGroup = "pregnancy_alert"

// LegendKey is the one item of AlertGroup (the level legend of the Alerts screen).
const LegendKey = "legend"

// AlertLevels are the four v2 levels (info → urgent), the legend's entries.
var AlertLevels = []string{"info", "suggestion", "follow_up", "urgent"}

// LogSymptoms are the symptom toggles of the Log screen (severity mild|moderate|severe).
var LogSymptoms = []string{
	"nausea", "vomiting", "fatigue", "headache", "back_pain", "breast_pain", "heartburn", "constipation", "spotting",
}

func legendFields() []Field {
	level := Field{Kind: KindObject, Fields: []Field{text("label", 60), text("description", 500)}}
	levels := make([]Field, 0, len(AlertLevels))
	for _, l := range AlertLevels {
		f := level
		f.Key = l
		levels = append(levels, f)
	}
	return []Field{
		text("window_note", 255),
		text("title", 255),
		{Key: "levels", Kind: KindObject, Fields: levels},
		text("disclaimer", 1000),
	}
}

func alertGroup() Group {
	return Group{Name: AlertGroup, Items: []Item{{
		Group: AlertGroup, Key: LegendKey, Fields: legendFields(), Placeholders: []string{"days"}, Typed: true,
	}}}
}
