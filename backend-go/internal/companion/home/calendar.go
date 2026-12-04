package companionhome

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/companion"
	"github.com/ritme/backend-go/internal/family"
	"github.com/ritme/backend-go/internal/family/projections"
	"github.com/ritme/backend-go/internal/i18n"
	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/validation"
)

// CalendarMaxSpan is the widest window one GET /companion/calendar answers (a month grid with its leading and
// trailing weeks fits).
const CalendarMaxSpan = 62

// ForecastReader reads the owner's likely period / fertile / ovulation days for a link's companion
// (internal/companion/shared), each part behind its own consent on the link.
type ForecastReader interface {
	CycleForecastFor(ctx context.Context, link companion.Link, from, to civildate.Date,
		now time.Time) (projections.PeriodForecast, projections.FertileForecast, error)
}

// Calendar is GET /companion/calendar?from=Y-m-d&to=Y-m-d — the partner overlay of a male (companion) account's
// calendar: per active partner/spouse link, the days in the window her period is likely to fall on (period_days) and
// the days of her likely fertile window and ovulation (fertile_days, ovulation_days), today onwards. Each list is null
// unless she turned on its consent for this link («روزهای احتمالی پریود» / «روزهای احتمالی تخمک‌گذاری») *and* the
// cycle grant is readable (family.Decide), so «not shared» and «nothing predicted in this window» ([]) stay
// distinct. Each read is audited as a cycle read. His own medications and appointments come from /care/* as for any
// account.
func (h *Handlers) Calendar(c fiber.Ctx) error {
	companion.NoStore(c)
	u := auth.CurrentUser(c)
	if u == nil {
		return &auth.UnauthenticatedError{Code: auth.CodeUnauthenticated}
	}
	locale := i18n.Locale(c)
	ctx := c.Context()
	ok, err := h.accounts.IsCompanion(ctx, u.ID)
	if err != nil {
		return err
	}
	if !ok {
		return companion.NonCompanionForbidden(locale)
	}
	clk := clock.FromContext(c, h.base)
	ctx = family.RequestContext(c, h.conn, clk.Now) // one family loader for every link's forecast (BE09-14)
	now := clk.Now()
	from, to, err := calendarWindow(validation.Query(c), locale, now)
	if err != nil {
		return err
	}

	svc := companion.NewService(h.conn, clk, companion.Options{})
	all, err := svc.ListForCompanion(ctx, u.ID)
	if err != nil {
		return err
	}
	links := make([]companion.Link, 0, len(all))
	ownerIDs := make([]uint64, 0, len(all))
	for _, l := range all {
		if l.Type != companion.TypeParent { // a teen's parent link is never a partner (CB-TEEN-01)
			links = append(links, l)
			ownerIDs = append(ownerIDs, l.OwnerID)
		}
	}
	names, err := svc.Names(ctx, ownerIDs...)
	if err != nil {
		return err
	}
	partners := make([]*jsonx.OrderedMap, 0, len(links))
	for _, l := range links {
		f, err := h.cycleForecast(ctx, svc, l, u.ID, from, to, now)
		if err != nil {
			return err
		}
		partners = append(partners, jsonx.Obj(
			"link_id", l.ID,
			"partner_name", nullable(names[l.OwnerID]),
			"period_days", f.periodDays(),
			"fertile_days", f.fertileDays(),
			"ovulation_days", f.ovulationDays(),
		))
	}
	return httpx.OK(c, jsonx.Obj("from", from.String(), "to", to.String(), "partners", partners))
}

// linkForecast is one link's forecast as the companion may see it: each part only when shared (consent + grant).
type linkForecast struct {
	period        *projections.PeriodForecast
	fertile       *projections.FertileForecast
	periodShared  bool
	fertileShared bool
}

// periodDays is the period list, or nil (JSON null) when it is not shared.
func (f linkForecast) periodDays() any {
	if !f.periodShared || f.period == nil {
		return nil
	}
	return f.period.Days
}

// fertileDays is the fertile-window list, or nil (JSON null) when it is not shared.
func (f linkForecast) fertileDays() any {
	if !f.fertileShared || f.fertile == nil {
		return nil
	}
	return f.fertile.FertileDays
}

// ovulationDays is the likely ovulation list, or nil (JSON null) when it is not shared.
func (f linkForecast) ovulationDays() any {
	if !f.fertileShared || f.fertile == nil {
		return nil
	}
	return f.fertile.OvulationDays
}

// cycleForecast reads the link's forecast for [from, to]. The read is audited only when the owner consented to at
// least one part and the cycle grant reads, i.e. when data may actually be returned.
func (h *Handlers) cycleForecast(ctx context.Context, svc *companion.Service, l companion.Link, viewerID uint64,
	from, to civildate.Date, now time.Time) (linkForecast, error) {
	prefs := l.Preferences
	if h.forecast == nil || (!prefs.PeriodDays && !prefs.FertileDays) || !l.Grants.Of(companion.SectionCycle).CanRead() {
		return linkForecast{}, nil
	}
	if err := svc.Audit(ctx, l.OwnerID, viewerID, l.ID, companion.SectionCycle, companion.ActionRead); err != nil {
		return linkForecast{}, err
	}
	p, f, err := h.forecast.CycleForecastFor(ctx, l, from, to, now)
	if errors.Is(err, companion.ErrProjectionDenied) {
		return linkForecast{}, nil
	}
	if err != nil {
		return linkForecast{}, err
	}
	return linkForecast{period: &p, fertile: &f, periodShared: prefs.PeriodDays, fertileShared: prefs.FertileDays}, nil
}

// calendarWindow validates ?from / ?to (Y-m-d, both optional: from defaults to today, to to from + 41 days) and
// refuses a reversed or over-wide window with a 422.
func calendarWindow(query any, locale string, now time.Time) (civildate.Date, civildate.Date, error) {
	v := validation.Make(lang.Default(), locale, query, validation.Rules{
		validation.F("from", "nullable", "date_format:Y-m-d"),
		validation.F("to", "nullable", "date_format:Y-m-d"),
	}, validation.Now(now))
	if v.Fails() {
		return civildate.Date{}, civildate.Date{}, httpx.Fail(fiber.StatusUnprocessableEntity,
			companion.T("messages.validation_failed", locale), "errors", v.ErrorBag())
	}
	from := civildate.InTehran(now)
	if d, ok := queryDate(query, "from"); ok {
		from = d
	}
	to := from.AddDays(41)
	if d, ok := queryDate(query, "to"); ok {
		to = d
	}
	if to.Before(from) || from.DiffDays(to) > CalendarMaxSpan {
		return civildate.Date{}, civildate.Date{}, httpx.Fail(fiber.StatusUnprocessableEntity,
			companion.T("messages.validation_failed", locale),
			"errors", jsonx.Obj("to", []string{T("calendar.range_invalid", locale)}))
	}
	return from, to, nil
}

func queryDate(query any, key string) (civildate.Date, bool) {
	m, ok := query.(interface{ Get(string) (any, bool) })
	if !ok {
		return civildate.Date{}, false
	}
	raw, ok := m.Get(key)
	if !ok || raw == nil {
		return civildate.Date{}, false
	}
	s, ok := raw.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return civildate.Date{}, false
	}
	d, err := civildate.Parse(strings.TrimSpace(s))
	return d, err == nil
}
