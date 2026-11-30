// Package ppmessages is the postpartum part of the message engine (D-216 follow-up, route 2): the alerts of the
// postpartum screens as message rules (rule_key pp.<name>, seeded by goose 00137). Detection stays the postpartum
// screens' own — the day's recovery log raises its red flags with the clinical config (postpartum.Recovery.AlertsOn)
// and the check-in schedule says which mood check is due (postpartum.ScheduleOn) — and becomes the pp.* facts
// (messages/facts/postpartum.go). The rules decide what is said: their texts are the ones an admin edits under the
// engine's messages (text only, D-217), and every alert also lands in the alerts inbox (one row per rule, resolved
// when the day no longer raises it), so the alert centre and the home's urgent modal see it too.
//
// Rules, in display order:
//
//   - pp.fever, pp.pad_per_hour, pp.severe_pain, pp.breathless: the red flags — safety, follow_soon (urgent, call
//     115), locked: a missing or switched-off row runs the code-held rule, so the urgent path never goes silent;
//   - pp.heavy_bleeding, pp.large_clots: the lochia warnings — clinical, worth_followup, locked;
//   - pp.checkin_short, pp.checkin_full: the mood check-in that is due — product, suggestion, with its «start» button.
//
// GET /postpartum keeps its answer (alerts[] with key, level urgent | warning | info, title, body, action_label,
// action): the action is the screen's (a call to 115, or opening the check), the words are the rule's.
package ppmessages

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/postpartum/guide"
)

// KeyPrefix is the rule_key prefix of the postpartum message rules.
const KeyPrefix = "pp."

// EmergencyPhone is the number the red flags and the lochia warnings call (content.contact_phone).
const EmergencyPhone = "115"

// LinkCheckin is the check-in prompts' button target (the postpartum mood screen).
const LinkCheckin = "/postpartum/mood"

// Page levels of GET /postpartum's alerts.
const (
	LevelUrgent  = "urgent"
	LevelWarning = "warning"
	LevelInfo    = "info"
)

// Def is one seeded postpartum message rule (goose 00137 is generated from these and the copy; its int test pins them).
type Def struct {
	Key  string // rule_key
	Item string // the GET answer's alert key (guide.Alert*) and the fact value that raises it
	Name string // admin title
	// Kind / Level / Prio are the rule's (rules.Kind*, stored rules.Level*).
	Kind, Level string
	Prio        int
	Locked      bool
	Groups      []rules.Group
	// CapDaily: once a day (the product check-in prompts; product messages need a cap).
	CapDaily bool
	// PageLevel is the GET answer's level.
	PageLevel string
}

func all(items ...rules.Condition) []rules.Group { return []rules.Group{{Op: "and", Items: items}} }

func flagged(item string) []rules.Group {
	return all(rules.Condition{Fact: facts.PostpartumRecoveryFlags, Op: "contains", Value: item})
}

func checkin(kind string) []rules.Group {
	return all(rules.Condition{Fact: facts.PostpartumCheckinDue, Op: "eq", Value: kind})
}

// SafetyPriority is the priority band of safety rules (one value: the order among them is the rule id).
const SafetyPriority = 1000

func redFlag(item, name string) Def {
	return Def{Key: KeyPrefix + item, Item: item, Name: "Postpartum: " + name, Kind: rules.KindSafety,
		Level: rules.LevelFollowSoon, Prio: SafetyPriority, Locked: true, Groups: flagged(item), PageLevel: LevelUrgent}
}

func warning(item, name string, prio int) Def {
	return Def{Key: KeyPrefix + item, Item: item, Name: "Postpartum: " + name, Kind: rules.KindClinical,
		Level: rules.LevelWorthFollowUp, Prio: prio, Locked: true, Groups: flagged(item), PageLevel: LevelWarning}
}

// Defs are the postpartum message rules in display order (the red flags, the lochia warnings, the check-ins).
var Defs = []Def{
	redFlag(guide.AlertFever, "fever"),
	redFlag(guide.AlertPadPerHour, "a pad soaked within an hour"),
	redFlag(guide.AlertSeverePain, "severe pain"),
	redFlag(guide.AlertBreathless, "short of breath"),
	warning(guide.AlertHeavyBleeding, "heavy bleeding logged", 700),
	warning(guide.AlertLargeClots, "large clots logged", 690),
	{Key: KeyPrefix + guide.AlertCheckinShort, Item: guide.AlertCheckinShort, Name: "Postpartum: weekly mood check-in due",
		Kind: rules.KindProduct, Level: rules.LevelSuggestion, Prio: 60, Groups: checkin("short"), PageLevel: LevelInfo, CapDaily: true},
	{Key: KeyPrefix + guide.AlertCheckinFull, Item: guide.AlertCheckinFull, Name: "Postpartum: full mood check-in due",
		Kind: rules.KindProduct, Level: rules.LevelSuggestion, Prio: 50, Groups: checkin("full"), PageLevel: LevelInfo, CapDaily: true},
}

// DefOf is the def of rule key.
func DefOf(key string) (Def, bool) {
	i := slices.IndexFunc(Defs, func(d Def) bool { return d.Key == key })
	if i < 0 {
		return Def{}, false
	}
	return Defs[i], true
}

// Copy is one rule's seed texts in one language.
type Copy struct {
	Title      string `json:"title"`
	Body       string `json:"body"`
	CTA        string `json:"cta,omitempty"`
	Seen       string `json:"seen,omitempty"`
	Confidence string `json:"confidence,omitempty"`
	Contact    string `json:"contact,omitempty"`
}

// The seed copy: copy/<code>.json, rule key → texts (the default language as the base, every other file as
// content.translations.<code>; the code-held rules read the fallback language's).
//
//go:embed copy/*.json
var copyFS embed.FS

var embedded = sync.OnceValue(func() map[string]map[string]Copy {
	out := map[string]map[string]Copy{}
	entries, err := copyFS.ReadDir("copy")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		b, err := copyFS.ReadFile("copy/" + e.Name())
		if err != nil {
			panic(err)
		}
		var m map[string]Copy
		if err := json.Unmarshal(b, &m); err != nil {
			panic(fmt.Errorf("ppmessages: copy %s: %w", e.Name(), err))
		}
		out[strings.TrimSuffix(e.Name(), ".json")] = m
	}
	return out
})

// CopyOf is the seed copy of key in locale (the fallback language when the locale has none).
func CopyOf(key, locale string) (Copy, bool) {
	if c, ok := embedded()[locale][key]; ok {
		return c, true
	}
	c, ok := embedded()[lang.FallbackLocale][key]
	return c, ok
}

// CopyLanguages are the codes of the seed copy files, sorted.
func CopyLanguages() []string {
	out := make([]string, 0, len(embedded()))
	for code := range embedded() {
		out = append(out, code)
	}
	slices.Sort(out)
	return out
}

func (d Def) content(c Copy, base bool) rules.Content {
	v := rules.Variant{Title: c.Title, Body: c.Body}
	if c.CTA != "" {
		v.CTALabel, v.CTATarget = c.CTA, LinkCheckin
	}
	out := rules.Content{A: v, Seen: c.Seen, Confidence: c.Confidence, Contact: c.Contact}
	if base && c.Contact != "" {
		out.ContactPhone = EmergencyPhone
	}
	return out
}

// ContentJSON is the content column of d with base the default language's code.
func (d Def) ContentJSON(base string) (string, error) {
	b, ok := CopyOf(d.Key, base)
	if !ok {
		return "", fmt.Errorf("ppmessages: no copy for %s", d.Key)
	}
	sc := struct {
		rules.Content
		Translations map[string]rules.Content `json:"translations,omitempty"`
	}{Content: d.content(b, true), Translations: map[string]rules.Content{}}
	for _, code := range CopyLanguages() {
		if t, ok := embedded()[code][d.Key]; ok && code != base {
			sc.Translations[code] = d.content(t, false)
		}
	}
	out, err := json.Marshal(sc)
	return string(out), err
}

// ConditionsJSON is the conditions column of d.
func (d Def) ConditionsJSON() string {
	b, _ := json.Marshal(d.Groups)
	return string(b)
}

// CodeRuleIDBase is the first id of a code-held postpartum rule without a row (no message_rules id is that large; the
// pregnancy rules use 9_000_000_000_000 + i, menopause 9_000_000_001_000 + i, the condition nudges
// 9_000_000_002_000 + i).
const CodeRuleIDBase uint64 = 9_000_000_003_000

// CodeRuleID is the stable id of the code-held rule of key.
func CodeRuleID(key string) uint64 {
	return CodeRuleIDBase + uint64(max(0, slices.IndexFunc(Defs, func(d Def) bool { return d.Key == key }))) //nolint:gosec // small index
}

// Rule is the code-held engine rule of d with id: the seeded row as it would be served (fallback-language copy).
func (d Def) Rule(id uint64) rules.Rule {
	cp, _ := CopyOf(d.Key, lang.FallbackLocale)
	return rules.Rule{ID: id, Level: d.Level, Kind: d.Kind, Priority: d.Prio, Placement: rules.SlotAlertsInbox,
		Content: d.content(cp, true), Groups: d.Groups, HoursFrom: -1, HoursTo: -1, AudiencePercent: 100,
		Status: rules.StatusApproved, IsActive: true, RuleKey: d.Key, Version: 1, ApprovedVersion: 1, Locked: d.Locked,
		CapCount: d.capCount(), CapPeriod: d.capPeriod()}
}

func (d Def) capCount() int {
	if d.CapDaily {
		return 1
	}
	return 0
}

func (d Def) capPeriod() string {
	if d.CapDaily {
		return "day"
	}
	return ""
}
