package registry

import (
	"slices"
	"strconv"

	"github.com/ritme/backend-go/internal/messages/content"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
	"github.com/ritme/backend-go/internal/postpartum/guide"
)

// Item is one registered (group, item_key) with its payload schema.
type Item struct {
	Group        string
	Key          string
	Fields       []Field
	Placeholders []string // `{name}` placeholders the consumer fills (documentation for editors)
	// Typed is true for explicit schemas (pregnancy v2): PUT /messages/:id validates the merged
	// payload against Fields instead of the legacy shape-keeping merge, which would flatten
	// objects and lists of objects.
	Typed bool
}

// Group is a registered group and its items in order.
type Group struct {
	Name  string
	Items []Item
}

// Groups returns every registered group: the pregnancy v2 groups first, then the smart-message
// groups of the code fallback in export order.
func Groups() []Group { return groups }

// Lookup finds a registered item.
func Lookup(group, key string) (Item, bool) {
	for _, g := range groups {
		if g.Name != group {
			continue
		}
		for _, it := range g.Items {
			if it.Key == key {
				return it, true
			}
		}
		return Item{}, false
	}
	return Item{}, false
}

// GroupNames lists the registered group names.
func GroupNames() []string {
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.Name)
	}
	return out
}

// Keys lists a group's item keys (nil for an unknown group).
func Keys(group string) []string {
	for _, g := range groups {
		if g.Name == group {
			out := make([]string, 0, len(g.Items))
			for _, it := range g.Items {
				out = append(out, it.Key)
			}
			return out
		}
	}
	return nil
}

// Retired are the message_contents groups whose messages moved into the message engine (D-216, one decision layer):
// the cycle home's smart tip is the tip.* rules, the menopause messages are meno.*, the condition nudges cond.*. They
// are no longer listed, created or edited here — their texts are edited on the rule — and goose 00134 / 00135 removed
// their rows. The nutrition / sleep / exercise cycle modules and the pattern layer were never reached by a screen.
var Retired = []string{
	"cycle_base_non_ttc", "cycle_base_ttc", "cycle_override", "correlation_cycle", "pattern",
	"nutrition_cycle", "nutrition_ttc", "nutrition_symptom", "sleep_cycle", "sleep_symptom",
	"exercise_cycle", "exercise_symptom", "exercise_ttc",
	"menopause_message", "condition_nudge",
	// The pregnancy smart tip (goose 00135): tip.preg.* / advice.preg.* rules; the fallbacks of an empty week tip.
	"pregnancy_override", "correlation_pregnancy", "correlation_common", "nutrition_trimester", "sleep_trimester",
	"exercise_trimester", "pregnancy_trimester", "pregnancy_week", "pregnancy_base",
}

var groups = buildGroups()

func buildGroups() []Group {
	out := []Group{weekTipGroup(), alertGroup(), setupGroup(), companionTipGroup()}
	out = append(out, postpartumGroups()...)
	defaults, _ := phpval.Decode(content.DefaultsJSON())
	for _, name := range content.Groups() {
		if slices.ContainsFunc(out, func(g Group) bool { return g.Name == name }) || slices.Contains(Retired, name) {
			continue
		}
		g := Group{Name: name}
		for _, key := range content.Items(name) {
			g.Items = append(g.Items, Item{Group: name, Key: key, Fields: derive(exampleOf(defaults, name, key))})
		}
		out = append(out, g)
	}
	return out
}

// exampleOf is the first language's copy of a code-fallback entry (the export's shape; the
// language itself does not matter, every copy has the same keys).
func exampleOf(defaults any, group, key string) any {
	entry, _ := phpval.Get(defaults, group+"."+key)
	_, copies := phpval.Entries(entry)
	if len(copies) == 0 {
		return nil
	}
	return copies[0]
}

// derive builds a schema from an example payload: strings → text (empty example → nullable),
// arrays of strings → text_list, numbers → integer, booleans → boolean, objects → object.
func derive(example any) []Field {
	keys, vals := phpval.Entries(example)
	fields := make([]Field, 0, len(keys))
	for i, k := range keys {
		switch v := vals[i].(type) {
		case string:
			fields = append(fields, Field{Key: k, Kind: KindText, Nullable: v == ""})
		case nil:
			fields = append(fields, Field{Key: k, Kind: KindText, Nullable: true})
		case bool:
			fields = append(fields, Field{Key: k, Kind: KindBool})
		case int64, float64:
			fields = append(fields, Field{Key: k, Kind: KindInt, Min: 0, Max: 1_000_000})
		case []any:
			fields = append(fields, Field{Key: k, Kind: KindTextList})
		case phpval.Map:
			fields = append(fields, Field{Key: k, Kind: KindObject, Fields: derive(v)})
		}
	}
	return fields
}

// ---------------------------------------------------------------------------
// Pregnancy v2 groups (docs/pregnancy-v2/README.md § Stored shapes)

// Weeks of pregnancy v2.
const (
	MinWeek = 1
	MaxWeek = 42
)

func text(key string, maxLen int) Field { return Field{Key: key, Kind: KindText, MaxLen: maxLen} }

func optText(key string, maxLen int) Field {
	return Field{Key: key, Kind: KindText, MaxLen: maxLen, Nullable: true}
}

// WeekTipGroup is the smart tip of each week.
const WeekTipGroup = "pregnancy_week_tip"

func weekTipGroup() Group {
	fields := []Field{
		text("title", 255),
		text("body", 2000),
		{Key: "read_minutes", Kind: KindInt, Min: 1, Max: 60},
		{Key: "article_url", Kind: KindURL, Nullable: true},
	}
	g := Group{Name: WeekTipGroup}
	for w := MinWeek; w <= MaxWeek; w++ {
		g.Items = append(g.Items, Item{Group: WeekTipGroup, Key: strconv.Itoa(w), Fields: fields, Typed: true})
	}
	return g
}

// SetupGroup is the copy of the Setup screen.
const SetupGroup = "pregnancy_setup"

func setupGroup() Group {
	source := []Field{text("label", 120), text("hint", 500)}
	items := []struct {
		key          string
		fields       []Field
		placeholders []string
	}{
		{"welcome", []Field{
			text("title", 255), text("body", 1000),
			{Key: "benefits", Kind: KindTextList, MaxLen: 255, MaxItems: 6},
			text("primary", 120), text("secondary", 120),
		}, nil},
		{"dating", []Field{text("title", 255), text("body", 1000)}, nil},
		{"source_lmp", source, nil},
		{"source_ultrasound", source, nil},
		{"source_manual", source, nil},
		{"history", []Field{text("title", 255), text("body", 1000), text("disclaimer", 1000), text("skip", 120)}, nil},
		{"result", []Field{
			text("lead", 255), text("suffix", 255), text("due_label", 255), text("confidence", 255),
			text("range", 500), text("basis_lmp", 500), text("basis_ultrasound", 500), text("basis_manual", 500),
			text("primary", 120), text("secondary", 120),
		}, []string{"confidence", "range_from", "range_to", "date"}},
		{"due_disclaimer", []Field{text("title", 255), text("body", 1000)}, []string{"range_from", "range_to"}},
		// The pregnancy calendar's source note (design audit E2): the care-plan caveat, then the
		// dating-basis sentence of the user's source (T-M7-20).
		{"calendar_note", []Field{
			text("plan_note", 500), text("basis_lmp", 500), text("basis_ultrasound", 500), text("basis_manual", 500),
		}, nil},
		// The calm pregnancy exit of the mode switcher (B-N2-03, GET /profile/life-stage/loss-copy): the confirm
		// step, then the closing note. Unseeded — the app falls back to its bundle until an admin writes it.
		{"loss_exit", []Field{
			text("title", 255), text("body", 2000), text("confirm", 120), text("cancel", 120),
			text("done_title", 255), text("done_body", 2000), text("done_action", 120),
		}, nil},
	}
	g := Group{Name: SetupGroup}
	for _, it := range items {
		g.Items = append(g.Items, Item{Group: SetupGroup, Key: it.key, Fields: it.fields, Placeholders: it.placeholders, Typed: true})
	}
	return g
}

// ---------------------------------------------------------------------------
// Companion «همدم» (bloom N4)

// CompanionTipGroup is the copy of the companion panel home (B-N4-03, internal/companion/home: TipGroup, TipKeys —
// kept equal by its tests): per phase of the partner (or her pregnancy, or general when nothing is shared) one
// `<phase>_note` line under the cycle card and three «امروز چه کار کنی؟» tips `<phase>_tip_<n>`. Unseeded: the home
// falls back to its embedded fa/en copy until an admin writes a row of that language (or the default language); a
// written row is used as is, so an empty title hides that tip and an empty body hides the note. `{name}` is the partner's name. B-N4-07 builds the dedicated admin screen.
const CompanionTipGroup = "companion_tip"

// CompanionTipPhases are the phases of CompanionTipGroup in display order.
var CompanionTipPhases = []string{"menstrual", "follicular", "fertile", "luteal", "pregnancy", "general"}

// CompanionTipsPerPhase is how many tip slots each phase has.
const CompanionTipsPerPhase = 3

func companionTipGroup() Group {
	g := Group{Name: CompanionTipGroup}
	ph := []string{"name"}
	for _, phase := range CompanionTipPhases {
		g.Items = append(g.Items, Item{
			Group: CompanionTipGroup, Key: phase + "_note", Fields: []Field{optText("body", 500)}, Placeholders: ph, Typed: true,
		})
		for i := 1; i <= CompanionTipsPerPhase; i++ {
			g.Items = append(g.Items, Item{
				Group: CompanionTipGroup, Key: phase + "_tip_" + strconv.Itoa(i),
				Fields: []Field{optText("title", 255), optText("body", 1000)}, Placeholders: ph, Typed: true,
			})
		}
	}
	return g
}

// ---------------------------------------------------------------------------
// Postpartum (bloom N5)

// postpartumGroups are the postpartum copy groups (B-N5-01, internal/postpartum/guide: TipGroup — the tip of each week
// since the birth, "1".."12" then "late" —, AlertGroup — «کی فوراً تماس بگیرم؟» and the visit notice (the recovery alerts and
// check-in prompts are pp.* message rules, D-216) — and SafetyGroup — the EPDS result messages; the urgent one's call numbers 115 / 123 / 1480 are
// fixed, its labels are copy). Unseeded: the API and the postpartum message engine fall back to the embedded fa/en copy
// until an admin writes a row of that language (or the default language); a written row is used as is.
// SuperOnlyGroups are the clinical copy groups whose rows only super admins may create or change (B-N5-09): the
// postpartum week tips, alerts and EPDS safety messages. Editors still read them.
var SuperOnlyGroups = []string{guide.TipGroup, guide.AlertGroup, guide.SafetyGroup}

// SuperOnly reports whether writes of group need a super admin.
func SuperOnly(group string) bool {
	for _, g := range SuperOnlyGroups {
		if g == group {
			return true
		}
	}
	return false
}

func postpartumGroups() []Group {
	var out []Group
	for _, s := range guide.Slots() {
		if len(out) == 0 || out[len(out)-1].Name != s.Group {
			out = append(out, Group{Name: s.Group})
		}
		fields := make([]Field, 0, len(s.Fields))
		for _, f := range s.Fields {
			if f == "body" {
				fields = append(fields, text(f, 2000))
			} else {
				fields = append(fields, text(f, 255))
			}
		}
		g := &out[len(out)-1]
		g.Items = append(g.Items, Item{Group: s.Group, Key: s.Key, Fields: fields, Typed: true})
	}
	return out
}
