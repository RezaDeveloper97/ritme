package projections

import (
	"context"
	"time"

	"github.com/ritme/backend-go/internal/cycle/engine"
	"github.com/ritme/backend-go/internal/cycle/metrics"
	"github.com/ritme/backend-go/internal/cycle/resolver"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/family"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// PeriodForecastMaxDays caps how far ahead a member may look (about three cycles).
const PeriodForecastMaxDays = 92

// PeriodForecast is the period_forecast DTO: the days in [from, to] her period is likely to fall on, today onwards
// only. It exists only behind the owner's own «روزهای احتمالی پریود» consent on the link (companion
// preferences.period_days) on top of a readable cycle_phase grant, for the partner role. Never logged or past days
// (history), cycle day or length, lateness, confidence or fertility; while she is late the list is empty, because a
// late period has no honest prediction to show.
type PeriodForecast struct {
	Days []string `json:"days"`
}

// FertileForecast is the fertile_forecast DTO: the days in [from, to] of her likely fertile window and, among them, the
// likely ovulation day(s), today onwards only. It exists only behind her separate «روزهای احتمالی تخمک‌گذاری»
// consent on the link (companion preferences.fertile_days) on top of the same cycle_phase read; dates only, empty
// while she is late.
type FertileForecast struct {
	FertileDays   []string `json:"fertile_days"`
	OvulationDays []string `json:"ovulation_days"`
}

// ForecastDays are the predicted days of a window, by kind. Ovulation days are fertile days too.
type ForecastDays struct {
	Period, Fertile, Ovulation []civildate.Date
}

// ForecastSource classifies the days of a window of the owner's cycle prediction. late reports whether the owner is
// late on today (then days is ignored).
type ForecastSource interface {
	ForecastDays(ctx context.Context, ownerID uint64, today, from, to civildate.Date) (days ForecastDays, late bool, err error)
}

// ForecastWindow clamps a requested window to [today, today+PeriodForecastMaxDays]; ok is false when nothing is left.
func ForecastWindow(from, to, today civildate.Date) (civildate.Date, civildate.Date, bool) {
	if from.Before(today) {
		from = today
	}
	if last := today.AddDays(PeriodForecastMaxDays); to.After(last) {
		to = last
	}
	return from, to, !to.Before(from)
}

// forecast decides the cycle_phase read for the partner role (a denied, paused or out-of-mode grant is ErrDenied and
// nothing is loaded) and classifies the clamped window. The caller checks the owner's per-link consents.
func (b *Builder) forecast(ctx context.Context, s family.Snapshot, from, to civildate.Date, now time.Time) (ForecastDays, error) {
	if s.Role != family.RolePartner {
		return ForecastDays{}, ErrDenied
	}
	if family.Decide(s, family.Subject{}, family.DomainCyclePhase, family.ActionRead, now).Outcome != family.Allow {
		return ForecastDays{}, ErrDenied
	}
	src, ok := b.cycle.(ForecastSource)
	if !ok {
		return ForecastDays{}, nil
	}
	today := civildate.InTehran(now)
	from, to, ok = ForecastWindow(from, to, today)
	if !ok {
		return ForecastDays{}, nil
	}
	days, late, err := src.ForecastDays(ctx, s.OwnerID, today, from, to)
	if err != nil || late {
		return ForecastDays{}, err
	}
	return days, nil
}

// PeriodForecast is the member's period_forecast of s.OwnerID over [from, to]. It refuses every role but the partner
// and a cycle_phase read that is not allowed (ErrDenied). The caller checks the owner's per-link consent.
func (b *Builder) PeriodForecast(ctx context.Context, s family.Snapshot, from, to civildate.Date, now time.Time) (PeriodForecast, error) {
	days, err := b.forecast(ctx, s, from, to, now)
	return PeriodForecast{Days: civilStrings(days.Period)}, err
}

// CycleForecast is both forecasts from one pass over the window (the companion calendar and home ask for both).
func (b *Builder) CycleForecast(ctx context.Context, s family.Snapshot, from, to civildate.Date, now time.Time) (PeriodForecast, FertileForecast, error) {
	days, err := b.forecast(ctx, s, from, to, now)
	return PeriodForecast{Days: civilStrings(days.Period)},
		FertileForecast{FertileDays: civilStrings(days.Fertile), OvulationDays: civilStrings(days.Ovulation)}, err
}

func civilStrings(ds []civildate.Date) []string {
	out := make([]string, 0, len(ds))
	for _, d := range ds {
		out = append(out, d.String())
	}
	return out
}

// ForecastDays (v1 resolver): each day of the window resolved on its own.
func (s v1) ForecastDays(ctx context.Context, ownerID uint64, today, from, to civildate.Date) (ForecastDays, bool, error) {
	var out ForecastDays
	sn, err := s.svc.Load(ctx, ownerID, from, to, today)
	if err != nil {
		return out, false, err
	}
	if len(sn.Histories) == 0 && sn.Profile == nil {
		return out, false, nil
	}
	profile := sn.EngineProfile()
	m := metrics.Calculate(sn.Histories, profile)
	if st := resolver.Resolve(sn.Histories, profile, today, today, m); st.DaysLate != nil && *st.DaysLate > 0 {
		return out, true, nil
	}
	for d := from; !d.After(to); d = d.AddDays(1) {
		st := resolver.Resolve(sn.Histories, profile, d, today, m)
		switch st.MainPhase {
		case enums.MainPhaseMenstrual:
			out.Period = append(out.Period, d)
		case enums.MainPhaseFertile:
			out.Fertile = append(out.Fertile, d)
			if st.DaysToOvulation != nil && *st.DaysToOvulation == 0 {
				out.Ovulation = append(out.Ovulation, d)
			}
		}
	}
	return out, false, nil
}

// ForecastDays (v6 engine): one Range over the window.
func (s v6Cycle) ForecastDays(ctx context.Context, ownerID uint64, today, from, to civildate.Date) (ForecastDays, bool, error) {
	var out ForecastDays
	es, err := s.states.ForUser(ctx, ownerID, today)
	if err != nil {
		return out, false, err
	}
	t := engine.DayOf(today)
	if es.Resolve(t, t).DaysLate.Or(0) > 0 {
		return out, true, nil
	}
	for _, d := range es.Range(engine.DayOf(from), engine.DayOf(to), t) {
		switch d.MainPhase {
		case engine.MainPhaseMenstrual:
			out.Period = append(out.Period, d.Date.Civil())
		case engine.MainPhaseFertile:
			out.Fertile = append(out.Fertile, d.Date.Civil())
			if v, ok := d.DaysToOvulation.Get(); ok && v == 0 {
				out.Ovulation = append(out.Ovulation, d.Date.Civil())
			}
		}
	}
	return out, false, nil
}
