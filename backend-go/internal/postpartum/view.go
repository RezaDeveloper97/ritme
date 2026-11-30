package postpartum

import (
	"context"
	"math"

	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/messages/ppmessages"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/postpartum/guide"
	"github.com/ritme/backend-go/internal/postpartum/store"
)

// National lines of the urgent safety path (existing app copy uses the same: 115 emergency, 123 social emergency,
// 1480 counselling line «صدای مشاور»). The labels are admin copy (guide.SafetyGroup / urgent).
const (
	EmergencyNumber       = "115"
	SocialEmergencyNumber = "123"
	CounselNumber         = "1480"
)

// Alert levels.
const (
	LevelUrgent   = "urgent"
	LevelWarning  = "warning"
	LevelInfo     = "info"
	LevelAdvice   = "advice"
	LevelFollowUp = "follow_up"
)

func strOrNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func listOrEmpty(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

func labelOr(key, locale string) any { return strOrNil(line(key, locale)) }

// ProfileJSON is the stored birth.
func ProfileJSON(p *store.PostpartumProfile, locale string) any {
	if p == nil {
		return nil
	}
	dt := p.DeliveryType.String
	var closed, breastfeeding any
	if p.PregnancyClosedAt.Valid {
		closed = jsonx.DateTime(p.PregnancyClosedAt.Time)
	}
	if p.Breastfeeding.Valid { // I-04: null = not asked yet
		breastfeeding = p.Breastfeeding.Bool
	}
	return jsonx.Obj(
		"birth_date", p.BirthDate.String(),
		"delivery_type", strOrNil(dt),
		"delivery_type_label", labelOr("delivery_types."+dt, locale),
		"baby_count", int(p.BabyCount),
		"source", p.Source,
		"pregnancy_closed_at", closed,
		"breastfeeding", breastfeeding,
		"updated_at", jsonx.DateTime(p.UpdatedAt.Time),
	)
}

// StatusJSON is the time since the birth.
func StatusJSON(s guide.Status, locale string) *jsonx.OrderedMap {
	return jsonx.Obj(
		"days_since_birth", s.DaysSinceBirth,
		"weeks", s.Weeks,
		"days", s.Days,
		"week", s.Week,
		"phase", s.Phase,
		"phase_label", labelOr("phases."+s.Phase, locale),
		"puerperium_days", guide.PuerperiumDays,
		"puerperium_days_left", s.PuerperiumDaysLeft,
		"progress", jsonx.Float(math.Round(s.Progress*100)/100),
	)
}

// CheckJSON is one stored check (totals only, never the answers). birth (nil = unknown) adds the week since the
// birth the check was taken in.
func CheckJSON(c Check, birth *civildate.Date, locale string) *jsonx.OrderedMap {
	var week any
	if birth != nil {
		week = guide.StatusOn(*birth, c.TakenOn).Week
	}
	var selfHarm any
	if c.SelfHarm != nil {
		selfHarm = *c.SelfHarm > 0
	}
	band := c.Band()
	return jsonx.Obj(
		"id", c.ID,
		"kind", c.Kind,
		"taken_on", c.TakenOn.String(),
		"week", week,
		"total", c.Total,
		"max", c.Max(),
		"band", band,
		"band_label", labelOr("epds.bands."+band, locale),
		"urgent", c.Urgent,
		"self_harm", selfHarm,
	)
}

// ScheduleJSON is the check-in schedule with the latest check.
func ScheduleJSON(s Schedule, last *Check, birth *civildate.Date, locale string) *jsonx.OrderedMap {
	var lastJSON any
	if last != nil {
		lastJSON = CheckJSON(*last, birth, locale)
	}
	return jsonx.Obj(
		"due", strOrNil(s.Due),
		"next_due_on", s.NextDueOn.String(),
		"last", lastJSON,
	)
}

// RecoveryJSON is one day of the recovery log.
func RecoveryJSON(date civildate.Date, r Recovery, alerts []any) *jsonx.OrderedMap {
	var feeds, sleep, breasts, temp any
	if r.TemperatureC != nil {
		temp = jsonx.Float(*r.TemperatureC)
	}
	if r.FeedsCount != nil {
		feeds = *r.FeedsCount
	}
	if r.SleepHours != nil {
		sleep = jsonx.Float(*r.SleepHours)
	}
	if r.Breasts != nil {
		breasts = r.Breasts
	}
	return jsonx.Obj(
		"date", date.String(),
		"lochia_amount", strOrNil(r.LochiaAmount),
		"lochia_color", strOrNil(r.LochiaColor),
		"pain_level", strOrNil(r.PainLevel),
		"pain_locations", listOrEmpty(r.PainLocations),
		"breasts", breasts,
		"feeds_count", feeds,
		"sleep_hours", sleep,
		"temperature_c", temp,
		"pad_soaked_within_hour", boolOrNil(r.PadSoakedWithinHour),
		"severe_pain", boolOrNil(r.SeverePain),
		"breathless", boolOrNil(r.Breathless),
		"postpartum_visit", boolOrNil(r.PostpartumVisit),
		"alerts", alerts,
	)
}

func boolOrNil(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}

// VisitsJSON are the postpartum visits (contact, 6-week reminder, comprehensive) with their due day and status.
func VisitsJSON(visits []Visit) []*jsonx.OrderedMap {
	out := make([]*jsonx.OrderedMap, 0, len(visits))
	for _, v := range visits {
		var doneOn any
		if v.DoneOn != nil {
			doneOn = v.DoneOn.String()
		}
		out = append(out, jsonx.Obj("kind", v.Kind, "due_on", v.DueOn.String(), "done", v.Done, "done_on", doneOn,
			"status", v.Status))
	}
	return out
}

func callAction(number string) *jsonx.OrderedMap {
	return jsonx.Obj("type", "call", "number", number)
}

// AlertsJSON are the postpartum alerts the message engine raised (ppmessages, D-216), in its display order: the red
// flags (urgent) and the lochia warnings (warning) with a call to 115, the due check-in (info) opening its check. The
// words are the rule's; the action is the screen's.
func AlertsJSON(list []ppmessages.Alert) []any {
	out := make([]any, 0, len(list))
	for _, a := range list {
		action := callAction(EmergencyNumber)
		if a.PageLevel == ppmessages.LevelInfo {
			kind := KindShort
			if a.Item == guide.AlertCheckinFull {
				kind = KindFull
			}
			action = jsonx.Obj("type", "open_check", "kind", kind)
		}
		out = append(out, jsonx.Obj(
			"key", a.Item,
			"level", a.PageLevel,
			"title", a.Title,
			"body", a.Body,
			"action_label", strOrNil(a.Action),
			"action", action,
		))
	}
	return out
}

// RecoveryOnly are the alerts of the recovery log (the check-in prompt left out).
func RecoveryOnly(list []ppmessages.Alert) []ppmessages.Alert {
	out := make([]ppmessages.Alert, 0, len(list))
	for _, a := range list {
		if a.PageLevel != ppmessages.LevelInfo {
			out = append(out, a)
		}
	}
	return out
}

// AlertInputOf is the pp.* facts input of a recovery log and a check-in schedule on day.
func AlertInputOf(r Recovery, day civildate.Date, s Schedule) *facts.PostpartumAlertInput {
	return &facts.PostpartumAlertInput{Flags: r.AlertsOn(day), CheckinDue: s.Due}
}

// PureRecoveryAlerts are the recovery alerts of r on day in locale over the code-held rules and the seed copy (the
// safety path scenarios, no database).
func PureRecoveryAlerts(r Recovery, day civildate.Date, locale string) []any {
	return AlertsJSON(ppmessages.PureRender(AlertInputOf(r, day, Schedule{}), locale))
}

// SafetyJSON is the result message of a scored check (nil for a low result): urgent with the call actions (EPDS item
// 10 > 0 or total ≥ epds.urgent_total), «talk to your doctor soon» (full ≥ the likely cut-off when the total does not
// open the urgent path, H-01), advice (full 10–12), or a follow-up to the full check (short ≥ cutoff).
func SafetyJSON(ctx context.Context, cp *guide.Copy, r Result) (any, error) {
	switch {
	case r.Urgent:
		// Copy.Urgent: an admin row with an empty title or body falls back to the embedded copy, so the urgent path
		// never goes blank.
		t, err := cp.Urgent(ctx, guide.SafetyGroup, guide.SafetyUrgent)
		if err != nil {
			return nil, err
		}
		return jsonx.Obj(
			"level", LevelUrgent,
			"reasons", r.Reasons,
			"title", t["title"],
			"body", t["body"],
			"actions", []*jsonx.OrderedMap{
				jsonx.Obj("type", "call", "number", EmergencyNumber, "label", t["emergency_label"]),
				jsonx.Obj("type", "call", "number", SocialEmergencyNumber, "label", t["social_label"]),
				jsonx.Obj("type", "call", "number", CounselNumber, "label", t["counsel_label"]),
			},
		), nil
	case r.Band == BandLikely:
		t, err := cp.Text(ctx, guide.SafetyGroup, guide.SafetyLikely)
		if err != nil {
			return nil, err
		}
		return jsonx.Obj("level", LevelAdvice, "reasons", []string{}, "title", t["title"], "body", t["body"],
			"actions", []any{}), nil
	case r.Band == BandPossible:
		t, err := cp.Text(ctx, guide.SafetyGroup, guide.SafetyAdvice)
		if err != nil {
			return nil, err
		}
		return jsonx.Obj("level", LevelAdvice, "reasons", []string{}, "title", t["title"], "body", t["body"],
			"actions", []any{}), nil
	case r.FollowUp == KindFull:
		t, err := cp.Text(ctx, guide.SafetyGroup, guide.SafetyShortElevated)
		if err != nil {
			return nil, err
		}
		return jsonx.Obj("level", LevelFollowUp, "reasons", []string{}, "title", t["title"], "body", t["body"],
			"actions", []*jsonx.OrderedMap{jsonx.Obj("type", "open_check", "kind", KindFull, "label", t["action"])}), nil
	}
	return nil, nil
}

// QuestionsJSON is a check's questionnaire in locale: every item with its options and their scores, in
// questionnaire order (the client sends the score of the chosen option).
func QuestionsJSON(ctx context.Context, cp *guide.Copy, kind, locale string) (*jsonx.OrderedMap, error) {
	disc, err := cp.Text(ctx, guide.SafetyGroup, guide.SafetyDisclaimer)
	if err != nil {
		return nil, err
	}
	items := []*jsonx.OrderedMap{}
	for _, it := range ItemsOf(kind) {
		labels := optionLabels(it.Code, locale)
		opts := make([]*jsonx.OrderedMap, 0, len(it.Scores))
		for i, sc := range it.Scores {
			label := ""
			if i < len(labels) {
				label = labels[i]
			}
			opts = append(opts, jsonx.Obj("score", sc, "label", label))
		}
		items = append(items, jsonx.Obj(
			"code", it.Code,
			"number", itemNumber(it.Code),
			"text", line("epds.items."+it.Code+".text", locale),
			"options", opts,
		))
	}
	return jsonx.Obj(
		"kind", kind,
		"intro", line("epds.intro", locale),
		"disclaimer", disc["body"],
		"max", len(ItemsOf(kind))*ItemMax,
		"items", items,
	), nil
}

func itemNumber(code string) int {
	for i, it := range Items {
		if it.Code == code {
			return i + 1
		}
	}
	return 0
}
