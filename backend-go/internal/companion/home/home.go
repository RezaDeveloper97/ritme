// Package companionhome is the companion panel home (bloom B-N4-03, canvas nbl_Hamdam_Home): GET /api/v1/companion/home
// for a male (companion) account. Per active link it shows what the owner shared — her cycle phase, pregnancy,
// medications and appointments as the v6 member projections (internal/family/projections through the
// internal/companion/shared mapping, T-M11-06; no symptoms card, F-03), each only with an effective grant and each read
// audited (companion.Service.Audit) before it is built — plus «امروز چه کار کنی؟» tips for her phase (admin content, tips.go), reading
// suggestions and the shared children card (spouse links, bloom B-N5-02). A companion without links gets an empty state that
// points to «کد همدم را وارد کن»; a woman's account gets 403 not_companion_account.
package companionhome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/companion"
	"github.com/ritme/backend-go/internal/companion/store"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/family"
	"github.com/ritme/backend-go/internal/family/projections"
	"github.com/ritme/backend-go/internal/i18n"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// ActionEnterCode is the empty state's action: the companion code entry (B-N4-05).
const ActionEnterCode = "enter_code"

// homeSections are the sections the home reads, in card order (the artboard's shared block).
// The symptoms card is gone with its section (F-03, T-M11-06).
var homeSections = []companion.Section{
	companion.SectionCycle, companion.SectionPregnancy, companion.SectionMeds, companion.SectionAppointments,
}

// Options wires the handlers.
type Options struct {
	Reader companion.SectionReader // internal/companion/shared
	AppURL string                  // APP_URL (article image URLs)
	Logger *slog.Logger
	// Children builds the shared-children card of a spouse link (children.Service, bloom B-N5-02); nil = no card.
	Children ChildCards
	// Forecast reads the owner's likely period / fertile days for GET /companion/calendar and the home forecast line
	// (internal/companion/shared); nil = never shared.
	Forecast ForecastReader
}

// ChildCards is the shared-children card source; it audits the read itself.
type ChildCards interface {
	CompanionCard(ctx context.Context, viewerID, ownerID, companionID uint64, locale string, now time.Time) (any, error)
}

// Handlers serve GET /companion/home. Mount behind the locale middleware and auth RequireUser.
type Handlers struct {
	conn     companion.Conn
	base     clock.Clock
	reader   companion.SectionReader
	appURL   string
	accounts *companion.Accounts
	logger   *slog.Logger
	children ChildCards
	forecast ForecastReader
}

// NewHandlers wires the handlers; base is the fallback clock (tests and the contract suite pin it per request).
func NewHandlers(conn companion.Conn, base clock.Clock, opt Options) *Handlers {
	h := &Handlers{conn: conn, base: base, reader: opt.Reader, appURL: opt.AppURL,
		accounts: companion.NewAccounts(conn), logger: opt.Logger, children: opt.Children,
		forecast: opt.Forecast}
	if h.logger == nil {
		h.logger = slog.Default()
	}
	return h
}

// Show is GET /companion/home.
func (h *Handlers) Show(c fiber.Ctx) error {
	companion.NoStore(c) // member-facing (T-M9-02)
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
	// One family loader for the whole page: the member load of ListForCompanion covers every section read (BE09-14).
	ctx = family.RequestContext(c, h.conn, clk.Now)
	data, err := h.build(ctx, u, locale, i18n.LanguagesOf(c).DefaultCode(), clk)
	if err != nil {
		return err
	}
	return httpx.OK(c, data)
}

func (h *Handlers) build(ctx context.Context, u *auth.User, locale, deflt string, clk clock.Clock) (*jsonx.OrderedMap, error) {
	now := clk.Now()
	svc := companion.NewService(h.conn, clk, companion.Options{})
	q := store.New(h.conn)
	all, err := svc.ListForCompanion(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	// A parent link (CB-TEEN-01) is not a partner: its only view is the teen card (GET /teen/linked), never the
	// partner sections, phase tips or reading here.
	links := make([]companion.Link, 0, len(all))
	for _, l := range all {
		if l.Type != companion.TypeParent {
			links = append(links, l)
		}
	}
	ownerIDs := make([]uint64, 0, len(links))
	for _, l := range links {
		ownerIDs = append(ownerIDs, l.OwnerID)
	}
	names, err := svc.Names(ctx, ownerIDs...)
	if err != nil {
		return nil, err
	}
	tc, err := loadTipCopy(ctx, q, locale, deflt)
	if err != nil {
		return nil, err
	}

	// One read of today's log for every owner whose card may show a signal she consented to.
	signalOwners := make([]uint64, 0, len(links))
	for _, l := range links {
		for _, sig := range memberSignals {
			if signalsShown(l) && l.Preferences.Signals.On(sig) {
				signalOwners = append(signalOwners, l.OwnerID)
				break
			}
		}
	}
	days, err := daySignals(ctx, q, signalOwners, now)
	if err != nil {
		return nil, err
	}

	partners := make([]*jsonx.OrderedMap, 0, len(links))
	articlePhase := ""
	for _, l := range links {
		p, phase, err := h.partner(ctx, svc, tc, l, u.ID, names, days[l.OwnerID], locale, now)
		if err != nil {
			return nil, err
		}
		if articlePhase == "" && phase != PhaseGeneral {
			articlePhase = phase
		}
		partners = append(partners, p)
	}
	articles, err := h.articles(ctx, q, articlePhase, locale, deflt)
	if err != nil {
		return nil, err
	}

	var empty any
	if len(links) == 0 {
		empty = jsonx.Obj(
			"title", T("empty.title", locale),
			"body", T("empty.body", locale),
			"action", ActionEnterCode,
			"action_label", T("empty.action", locale),
		)
	}
	var viewerName any
	if u.Name.Valid && strings.TrimSpace(u.Name.String) != "" {
		viewerName = strings.TrimSpace(u.Name.String)
	}
	return jsonx.Obj(
		"mode", string(enums.LifeModeCompanion),
		"viewer", jsonx.Obj("id", u.ID, "name", viewerName),
		"has_partners", len(links) > 0,
		"partners", partners,
		"empty_state", empty,
		"articles", articles,
	), nil
}

// partner is one link's card set and its tip phase. A section is read only with a view/edit grant on the link
// (loaded in the same request), and the read is audited before the view is built.
func (h *Handlers) partner(ctx context.Context, svc *companion.Service, tc *tipCopy, l companion.Link, viewerID uint64,
	names map[uint64]string, day DaySignals, locale string, now time.Time) (*jsonx.OrderedMap, string, error) {
	views := map[companion.Section]any{}
	for _, s := range homeSections {
		if !l.Grants.Of(s).CanRead() {
			continue
		}
		if err := svc.Audit(ctx, l.OwnerID, viewerID, l.ID, s, companion.ActionRead); err != nil {
			return nil, "", err
		}
		v, err := h.reader.ReadFor(ctx, l, s, locale, now)
		if errors.Is(err, companion.ErrProjectionDenied) {
			continue // decided away since the grants were loaded: no card, no data
		}
		if err != nil {
			return nil, "", err
		}
		views[s] = v
	}
	phase := tipPhase(views)
	name := names[l.OwnerID]
	shownName := name
	if shownName == "" {
		shownName = T("someone", locale)
	}
	tips := make([]*jsonx.OrderedMap, 0, TipsPerPhase)
	for _, t := range tc.tips(phase, shownName) {
		tips = append(tips, jsonx.Obj("key", t.Key, "title", t.Title, "body", nullable(t.Body)))
	}
	forecast, err := h.homeForecast(ctx, l, views[companion.SectionCycle] != nil, now)
	if err != nil {
		return nil, "", err
	}
	var child any
	if h.children != nil && l.Type == companion.TypeSpouse && len(l.SharedChildIDs) > 0 {
		var err error
		if child, err = h.children.CompanionCard(ctx, viewerID, l.OwnerID, l.ID, locale, now); err != nil {
			return nil, "", err
		}
	}
	return jsonx.Obj(
		"link", companion.ViewerLinkJSON(l, names),
		"partner_name", nullable(name),
		"cycle", views[companion.SectionCycle],
		"pregnancy", views[companion.SectionPregnancy],
		"meds", views[companion.SectionMeds],
		"appointments", views[companion.SectionAppointments],
		"phase", phase,
		"note", nullable(tc.note(phase, shownName)),
		"tips", tips,
		"child", child, // shared children card (spouse links, bloom B-N5-02)
		"settings", companion.SettingsJSON(l.Preferences),
		// signalsShown also needs the cycle card to have been read (and audited) above.
		"signals", signalsJSON(l.Preferences.Signals, day, signalsShown(l) && views[companion.SectionCycle] != nil),
		"forecast", forecast,
	), phase, nil
}

// HomeForecastDays is how far ahead the today page looks for her next likely period / ovulation (about two cycles).
const HomeForecastDays = 60

// homeForecast is the today page's «پریود احتمالاً حدود …» line: her next likely period and ovulation from today on,
// each only behind its own consent on the link, and only once the cycle card was read (and audited) above. nil (JSON
// null) when she shares neither.
func (h *Handlers) homeForecast(ctx context.Context, l companion.Link, cycleRead bool, now time.Time) (any, error) {
	prefs := l.Preferences
	if h.forecast == nil || !cycleRead || (!prefs.PeriodDays && !prefs.FertileDays) {
		return nil, nil
	}
	today := civildate.InTehran(now)
	p, f, err := h.forecast.CycleForecastFor(ctx, l, today, today.AddDays(HomeForecastDays), now)
	if errors.Is(err, companion.ErrProjectionDenied) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ForecastJSON(today, prefs.PeriodDays, prefs.FertileDays, p, f), nil
}

// ForecastJSON is the home forecast object: next_period / next_ovulation as {date, in_days} (null when not shared or
// nothing is predicted in the window, e.g. while she is late), in_period / fertile_now as today's yes/no (null when
// not shared). Dates only — never a cycle day, a length, lateness or a confidence.
func ForecastJSON(today civildate.Date, periodShared, fertileShared bool, p projections.PeriodForecast,
	f projections.FertileForecast) *jsonx.OrderedMap {
	var nextPeriod, inPeriod, nextOvulation, fertileNow any
	if periodShared {
		nextPeriod = dayAhead(today, p.Days)
		inPeriod = len(p.Days) > 0 && p.Days[0] == today.String()
	}
	if fertileShared {
		nextOvulation = dayAhead(today, f.OvulationDays)
		fertileNow = slices.Contains(f.FertileDays, today.String())
	}
	return jsonx.Obj("next_period", nextPeriod, "in_period", inPeriod, "next_ovulation", nextOvulation,
		"fertile_now", fertileNow)
}

// dayAhead is the first day of days (Y-m-d, ascending, today onwards) as {date, in_days}, or nil.
func dayAhead(today civildate.Date, days []string) any {
	for _, raw := range days {
		d, err := civildate.Parse(raw)
		if err != nil || d.Before(today) {
			continue
		}
		return jsonx.Obj("date", d.String(), "in_days", today.DiffDays(d))
	}
	return nil
}

// tipPhase is pregnancy when a shared pregnancy is active, else the shared cycle's phase, else general.
func tipPhase(views map[companion.Section]any) string {
	if p, ok := views[companion.SectionPregnancy].(projections.Pregnancy); ok && p.CurrentWeek != nil {
		return PhasePregnancy
	}
	if c, ok := views[companion.SectionCycle].(projections.CyclePhase); ok && c.MainPhase != nil {
		return PhaseOf(enums.MainPhase(*c.MainPhase))
	}
	return PhaseGeneral
}

// articles are up to 4 published companion articles (audience companion, goose 00148) for the first shared phase or
// for any phase, phase-matched first. Women's articles are never companion reading.
func (h *Handlers) articles(ctx context.Context, q *store.Queries, phase, locale, deflt string) ([]*jsonx.OrderedMap, error) {
	if phase == "" {
		phase = PhaseGeneral
	}
	rows, err := q.ListCompanionArticles(ctx, store.ListCompanionArticlesParams{Phases: phasesArg(phase)})
	if err != nil {
		return nil, fmt.Errorf("companion home: articles: %w", err)
	}
	out := make([]*jsonx.OrderedMap, 0, len(rows))
	for _, a := range rows {
		out = append(out, h.card(articleCard(a), locale, deflt))
	}
	return out, nil
}

func pickString(raw json.RawMessage, locale, deflt string) string {
	var s string
	if json.Unmarshal(i18n.Pick(raw, locale, deflt), &s) != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
