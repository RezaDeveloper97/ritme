package view

import (
	"embed"
	"strconv"

	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/phpround"
)

// Port of DailyCardBuilder.php / DailyCard.php. The copy is data: lang/<code>/daily_card.json, editable by the admin
// (Languages → Translations → server texts) without a deploy. The shipped fa/en text is PHP's, so a locale without
// its own file reads English, as in PHP (domain-inventory §8.7); numbers are Persian digits for "fa" only.
//
//go:embed lang/*/*.json
var langFS embed.FS

var cardLang = lang.Package(langFS, "lang")

const (
	actionLogSymptoms        = "log_symptoms"
	actionLogPeriodEnd       = "log_period_end"
	actionLogPeriodStart     = "log_period_start"
	actionConfirmPeriodStart = "confirm_period_start"
	actionPeriodNotStarted   = "period_not_started"
	actionStillBleeding      = "still_bleeding"
	actionViewDetails        = "view_details"
	actionSetReminder        = "set_reminder"
	actionCompleteDay        = "complete_day"
)

// Action is a `{type, label}` call to action.
type Action struct {
	Type  string `json:"type"`
	Label string `json:"label"`
}

// DailyCard is DailyCard::toApiArray() (fields in PHP key order).
type DailyCard struct {
	Title            string               `json:"title"`
	Subtitle         string               `json:"subtitle"`
	DataStatus       enums.DataStatus     `json:"data_status"`
	FertilityLevel   enums.FertilityLevel `json:"fertility_level"`
	FertilityLabel   string               `json:"fertility_label"`
	Badges           []string             `json:"badges"`
	PrimaryAction    *Action              `json:"primary_action"`
	SecondaryActions []Action             `json:"secondary_actions"`
}

// CardInput is the argument list of DailyCardBuilder::build.
type CardInput struct {
	Selected           civildate.Date
	Today              civildate.Date
	CycleDay           int
	Subphase           enums.CycleSubphase
	PredictedNextStart civildate.Date
	OpenPeriod         OpenPeriodState
	LoggedPeriodDay    *int
	LoggedPeriodClosed bool
	// EstimatedOvulation is the zero Date for PHP null.
	EstimatedOvulation civildate.Date
	Locale             string
	// NoFertilityCopy (teen, menopause — B-N2-11b) keeps the predicted-day title and subtitle off the
	// fertile window / ovulation: those days read as plain cycle days or the period countdown.
	NoFertilityCopy bool
}

// cardBuilder carries the locale for one build (PHP $currentLocale).
type cardBuilder struct{ locale string }

// t is the daily_card line key in the card's locale, with :params replaced (numbers in the locale's digits).
func (b cardBuilder) t(key string, params ...any) string {
	var p map[string]string
	if len(params) > 0 {
		p = make(map[string]string, len(params)/2)
		for i := 0; i+1 < len(params); i += 2 {
			p[params[i].(string)] = b.num(params[i+1].(int))
		}
	}
	return cardLang().Trans("daily_card."+key, p, b.locale)
}

func (b cardBuilder) num(v int) string {
	if b.locale != "fa" {
		return strconv.Itoa(v)
	}
	return phpround.PersianDigits(strconv.Itoa(v))
}

func (b cardBuilder) action(typ, key string) *Action {
	return &Action{Type: typ, Label: b.t("actions." + key)}
}

// BuildDailyCard is DailyCardBuilder::build: title chain actual > incomplete > needs_confirmation > predicted.
// With NoFertilityCopy the card's fertility read-out is `unknown` (CB-TEEN-04b): no «اوج» / "Peak" label.
func BuildDailyCard(in CardInput) DailyCard {
	card := buildDailyCard(in)
	if in.NoFertilityCopy {
		card.FertilityLevel = enums.FertilityLevelUnknown
		card.FertilityLabel = enums.FertilityLevelUnknown.Label(in.Locale)
	}
	return card
}

func buildDailyCard(in CardInput) DailyCard {
	b := cardBuilder{locale: in.Locale}
	sel, ref := in.Selected, in.Today
	isFuture := sel.After(ref)
	isToday := sel == ref

	if in.LoggedPeriodDay != nil {
		if in.LoggedPeriodClosed {
			return b.actualPeriodDay(in.CycleDay, *in.LoggedPeriodDay)
		}
		return b.openPeriodDay(in.CycleDay, *in.LoggedPeriodDay, in.OpenPeriod, isToday)
	}

	daysUntilPeriod := sel.DiffDays(in.PredictedNextStart)

	if !isFuture {
		if daysUntilPeriod == 0 {
			return b.periodDue(in.CycleDay)
		}
		if daysUntilPeriod < 0 {
			return b.periodOverdue(-daysUntilPeriod)
		}
		if isMenstrualSubphase(in.Subphase) {
			return b.predictedPeriodDay(in.CycleDay, isToday)
		}
	}

	return b.predictedDay(in.CycleDay, in.Subphase, daysUntilPeriod, isFuture, isToday, sel, in.EstimatedOvulation, !in.NoFertilityCopy)
}

func (b cardBuilder) card(title, subtitle string, status enums.DataStatus, fertility enums.FertilityLevel, badges []string, primary *Action, secondary ...*Action) DailyCard {
	sec := make([]Action, 0, len(secondary))
	for _, a := range secondary {
		sec = append(sec, *a)
	}
	return DailyCard{
		Title:            title,
		Subtitle:         subtitle,
		DataStatus:       status,
		FertilityLevel:   fertility,
		FertilityLabel:   fertility.Label(b.locale),
		Badges:           badges,
		PrimaryAction:    primary,
		SecondaryActions: sec,
	}
}

func (b cardBuilder) actualPeriodDay(cycleDay, periodDay int) DailyCard {
	return b.card(
		b.t("titles.period_day", "day", periodDay),
		b.t("subtitles.period_logged"),
		enums.DataStatusActual, enums.FertilityLevelLow,
		b.badges(cycleDay, enums.DataStatusActual),
		b.action(actionLogSymptoms, "log_symptoms"),
		b.detailsAction(true, true),
	)
}

func (b cardBuilder) openPeriodDay(cycleDay, periodDay int, open OpenPeriodState, isToday bool) DailyCard {
	if isToday && open.EndOverdue {
		return b.card(
			b.t("titles.period_end_missing"),
			b.t("subtitles.period_end_missing"),
			enums.DataStatusIncomplete, enums.FertilityLevelLow,
			b.badges(cycleDay, enums.DataStatusIncomplete),
			b.action(actionLogPeriodEnd, "log_period_end"),
			b.action(actionStillBleeding, "still_bleeding"),
			b.detailsAction(false, true),
		)
	}

	return b.card(
		b.t("titles.period_day", "day", periodDay),
		b.t("subtitles.period_open"),
		enums.DataStatusIncomplete, enums.FertilityLevelLow,
		b.badges(cycleDay, enums.DataStatusIncomplete),
		b.action(actionLogSymptoms, "log_symptoms"),
		b.action(actionLogPeriodEnd, "log_period_end"),
		b.detailsAction(!isToday, isToday),
	)
}

func (b cardBuilder) periodDue(cycleDay int) DailyCard {
	return b.card(
		b.t("titles.period_due"),
		b.t("subtitles.period_due"),
		enums.DataStatusNeedsConfirmation, enums.FertilityLevelLow,
		b.badges(cycleDay, enums.DataStatusNeedsConfirmation),
		b.action(actionConfirmPeriodStart, "confirm_period_start"),
		b.action(actionPeriodNotStarted, "period_not_started"),
		b.detailsAction(false, true),
	)
}

func isMenstrualSubphase(s enums.CycleSubphase) bool {
	return s == enums.CycleSubphaseMenstruation || s == enums.CycleSubphaseMenstrual || s == enums.CycleSubphaseMenstrualPossible
}

func (b cardBuilder) predictedPeriodDay(cycleDay int, isToday bool) DailyCard {
	return b.card(
		b.t("titles.predicted_period_day", "day", cycleDay),
		b.t("subtitles.predicted_period_day"),
		enums.DataStatusNeedsConfirmation, enums.FertilityLevelLow,
		b.badges(cycleDay, enums.DataStatusNeedsConfirmation),
		b.action(actionConfirmPeriodStart, "period_started_this_day"),
		b.action(actionPeriodNotStarted, "period_did_not_start"),
		b.detailsAction(!isToday, isToday),
	)
}

func (b cardBuilder) periodOverdue(daysSince int) DailyCard {
	title := b.t("titles.period_start_missing")
	if daysSince <= 2 {
		title = b.t("titles.past_predicted_date", "days", daysSince)
	}
	return b.card(
		title,
		b.t("subtitles.period_overdue"),
		enums.DataStatusNeedsConfirmation, enums.FertilityLevelLow,
		[]string{enums.DataStatusNeedsConfirmation.Label(b.locale)},
		b.action(actionLogPeriodStart, "log_period_start"),
		b.action(actionPeriodNotStarted, "period_not_started"),
		b.detailsAction(true, false),
	)
}

// predictedDay is the predicted-day card. fertility false (teen, menopause — B-N2-11b) skips the fertile
// window / ovulation copy: those days read as the period countdown or a plain cycle day.
func (b cardBuilder) predictedDay(cycleDay int, sub enums.CycleSubphase, daysUntilPeriod int, isFuture, isToday bool, selected, estimatedOvulation civildate.Date, fertility bool) DailyCard {
	hasDaysToFertile := !estimatedOvulation.IsZero()
	daysToFertile := 0
	if hasDaysToFertile {
		daysToFertile = selected.DiffDays(estimatedOvulation.AddDays(-5))
	}

	var title, subtitle string
	switch {
	case daysUntilPeriod >= 3 && daysUntilPeriod <= 7:
		title = b.t("titles.about_days_to_period", "days", daysUntilPeriod)
		subtitle = b.t("subtitles.late_cycle")
	case daysUntilPeriod == 2:
		title = b.t("titles.about_days_to_period", "days", 2)
		subtitle = b.t("subtitles.period_close")
	case daysUntilPeriod == 1:
		title = b.t("titles.period_likely_near")
		subtitle = b.t("subtitles.bleeding_soon")
	case fertility && sub == enums.CycleSubphaseFertileRising:
		title = b.t("titles.fertile_rising")
		subtitle = b.fertileNote()
	case fertility && sub == enums.CycleSubphaseHighFertility:
		title = b.t("titles.high_fertility")
		subtitle = b.fertileNote()
	case fertility && sub == enums.CycleSubphaseOvulationLikely:
		title = b.t("titles.ovulation_likely")
		subtitle = b.fertileNote()
	case fertility && sub == enums.CycleSubphasePostOvulation:
		title = b.t("titles.post_ovulation")
		subtitle = b.postOvulationNote() // D-27: Laravel reuses fertileNote() ("fertility is higher") on a low day
	case fertility && hasDaysToFertile && daysToFertile > 0:
		title = b.t("titles.days_to_fertile", "days", daysToFertile)
		subtitle = b.t("subtitles.days_to_fertile", "days", daysToFertile)
	case daysUntilPeriod > 7:
		title = b.t("titles.days_to_period", "days", daysUntilPeriod)
		subtitle = b.t("subtitles.days_to_period", "days", daysUntilPeriod)
	case isFuture && daysUntilPeriod <= 0:
		title = b.t("titles.predicted_cycle_day", "day", cycleDay)
		subtitle = b.t("subtitles.predicted_cycle_day")
	default:
		title = b.t("titles.cycle_day", "day", cycleDay)
		subtitle = b.t("subtitles.cycle_day")
	}

	return b.card(
		title, subtitle,
		enums.DataStatusPredicted, sub.FertilityLevelV11(), // D-26 (T-M2-34): Laravel uses the legacy fertilityLevel()
		b.badges(cycleDay, enums.DataStatusPredicted),
		b.predictedPrimaryAction(isFuture, isToday),
		b.detailsAction(!isToday && !isFuture, isToday),
	)
}

func (b cardBuilder) predictedPrimaryAction(isFuture, isToday bool) *Action {
	switch {
	case isFuture:
		return b.action(actionSetReminder, "set_reminder")
	case isToday:
		return b.action(actionLogSymptoms, "log_symptoms")
	default:
		return b.action(actionCompleteDay, "complete_day")
	}
}

func (b cardBuilder) detailsAction(isPast, isToday bool) *Action {
	switch {
	case isPast:
		return b.action(actionViewDetails, "day_details")
	case isToday:
		return b.action(actionViewDetails, "today_details")
	default:
		return b.action(actionViewDetails, "prediction_details")
	}
}

func (b cardBuilder) badges(cycleDay int, status enums.DataStatus) []string {
	return []string{
		b.t("badges.cycle_day", "day", cycleDay),
		status.Label(b.locale),
	}
}

func (b cardBuilder) fertileNote() string { return b.t("subtitles.fertile") }

// postOvulationNote is the subtitle of the day after ovulation (fertility level low, §26). Laravel
// shows fertileNote() here, which says the chance is *higher* right under «کم» (D-27).
func (b cardBuilder) postOvulationNote() string { return b.t("subtitles.post_ovulation") }
