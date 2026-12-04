package companionhome

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/companion"
	"github.com/ritme/backend-go/internal/companion/store"
	"github.com/ritme/backend-go/internal/content"
	"github.com/ritme/backend-go/internal/content/sanitizer"
	"github.com/ritme/backend-go/internal/family"
	"github.com/ritme/backend-go/internal/i18n"
	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/validation"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// The companion blog («یادگیری», GET /companion/articles): the articles the admin writes for companions
// (articles.audience = companion, goose 00148), each optionally tagged with the partner phases it fits
// (articles.companion_phases, NULL = any phase). The phase is the one the home shows for a link (tipPhase), read only
// through an effective cycle / pregnancy grant and audited like the home's read.

// ArticlePhases are the partner phases a companion article can be tagged with (the tip phases without general:
// an untagged article is the one for any phase; = content.CompanionArticlePhases, which the admin validates with).
var ArticlePhases = []string{PhaseMenstrual, PhaseFollicular, PhaseFertile, PhaseLuteal, PhasePregnancy}

// Blog paging.
const (
	BlogDefaultPerPage = 12
	BlogMaxPerPage     = 30
)

// phaseSections are the sections a link's tip phase derives from (tipPhase).
var phaseSections = []companion.Section{companion.SectionPregnancy, companion.SectionCycle}

// readViews reads each of sections the link grants (view/edit), auditing the read before the view is built — the
// home's rule. A projection denied since the grants were loaded is skipped: no view, no data.
func (h *Handlers) readViews(ctx context.Context, svc *companion.Service, l companion.Link, viewerID uint64,
	sections []companion.Section, locale string, now time.Time) (map[companion.Section]any, error) {
	views := map[companion.Section]any{}
	for _, s := range sections {
		if !l.Grants.Of(s).CanRead() {
			continue
		}
		if err := svc.Audit(ctx, l.OwnerID, viewerID, l.ID, s, companion.ActionRead); err != nil {
			return nil, err
		}
		v, err := h.reader.ReadFor(ctx, l, s, locale, now)
		if errors.Is(err, companion.ErrProjectionDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		views[s] = v
	}
	return views, nil
}

// linkPhase is the link's tip phase exactly as the home computes it: pregnancy when a shared pregnancy is active,
// else the shared cycle's phase, else general (no grant, no data).
func (h *Handlers) linkPhase(ctx context.Context, svc *companion.Service, l companion.Link, viewerID uint64,
	locale string, now time.Time) (string, error) {
	if h.reader == nil {
		return PhaseGeneral, nil
	}
	views, err := h.readViews(ctx, svc, l, viewerID, phaseSections, locale, now)
	if err != nil {
		return "", err
	}
	return tipPhase(views), nil
}

// phasesArg is the one-element JSON list the article queries match companion_phases against. general is never a
// tag, so it matches nothing.
func phasesArg(phase string) string {
	raw, _ := json.Marshal([]string{phase})
	return string(raw)
}

// articleCard is one row of the companion article queries.
type articleCard struct {
	ID              uint64
	Slug            string
	Title           json.RawMessage
	Excerpt         db.NullRawJSON
	Category        sql.NullString
	ReadTimeMinutes sql.NullInt16
	ImageUrl        sql.NullString //nolint:revive // the sqlc row field name, so the rows convert
	ImagePath       sql.NullString
	PublishedAt     sql.NullTime
}

// card is the article card of the companion home and blog: id, slug, title, excerpt (plain text), read_time_minutes,
// image_url (an uploaded cover wins over the stored URL), category and published_at (Y-m-d, Tehran).
func (h *Handlers) card(a articleCard, locale, deflt string) *jsonx.OrderedMap {
	var excerpt, image, category, minutes, published any
	if a.Excerpt.Valid {
		if s := pickString(a.Excerpt.V, locale, deflt); s != "" {
			if txt, ok := sanitizer.PlainText(s); ok {
				excerpt = txt
			}
		}
	}
	switch {
	case a.ImagePath.Valid && a.ImagePath.String != "":
		image = content.PublicURL(h.appURL, a.ImagePath.String)
	case a.ImageUrl.Valid && a.ImageUrl.String != "":
		image = a.ImageUrl.String
	}
	if a.Category.Valid && a.Category.String != "" {
		category = a.Category.String
	}
	if a.ReadTimeMinutes.Valid {
		minutes = int(a.ReadTimeMinutes.Int16)
	}
	if a.PublishedAt.Valid {
		published = civildate.InTehran(a.PublishedAt.Time).String()
	}
	return jsonx.Obj(
		"id", a.ID,
		"slug", a.Slug,
		"title", nullable(pickString(a.Title, locale, deflt)),
		"excerpt", excerpt,
		"read_time_minutes", minutes,
		"image_url", image,
		"category", category,
		"published_at", published,
	)
}

// blogQuery is the validated query of GET /companion/articles.
type blogQuery struct {
	Page    int
	PerPage int
	LinkID  uint64 // 0 = the first partner link
}

// parseBlogQuery validates ?page, ?per_page (≤ BlogMaxPerPage) and ?link_id; a bad value is a 422.
func parseBlogQuery(query phpval.Map, locale string, now time.Time) (blogQuery, error) {
	v := validation.Make(lang.Default(), locale, query, validation.Rules{
		validation.F("page", "nullable", "integer", "min:1"),
		validation.F("per_page", "nullable", "integer", "min:1", fmt.Sprintf("max:%d", BlogMaxPerPage)),
		validation.F("link_id", "nullable", "integer", "min:1"),
	}, validation.Now(now))
	if v.Fails() {
		return blogQuery{}, httpx.Fail(fiber.StatusUnprocessableEntity,
			companion.T("messages.validation_failed", locale), "errors", v.ErrorBag())
	}
	in := v.Validated()
	out := blogQuery{Page: 1, PerPage: BlogDefaultPerPage}
	if p, _ := in.Get("page"); p != nil {
		out.Page = min(int(phpval.ToFloat(p)), httpx.MaxPage)
	}
	if pp, _ := in.Get("per_page"); pp != nil {
		out.PerPage = int(phpval.ToFloat(pp))
	}
	if id, _ := in.Get("link_id"); id != nil {
		if f := phpval.ToFloat(id); f >= 1 && f <= math.MaxInt64 {
			out.LinkID = uint64(f)
		}
	}
	return out, nil
}

// Articles is GET /companion/articles?page=&per_page=&link_id= — the companion blog. The phase is the chosen link's
// (default: the first partner link) tip phase, read and audited like the home's; for_phase holds up to 6 articles
// written for that phase (for general — no link, no readable grant — the articles written for any phase); items is
// every published companion article, phase-matched first, then sort_order, newest first. A woman's account gets 403
// not_companion_account; an unknown link_id 404.
func (h *Handlers) Articles(c fiber.Ctx) error {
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
	now := clk.Now()
	bq, err := parseBlogQuery(validation.Query(c), locale, now)
	if err != nil {
		return err
	}
	ctx = family.RequestContext(c, h.conn, clk.Now)
	deflt := i18n.LanguagesOf(c).DefaultCode()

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
	chosen, found := pickLink(links, bq.LinkID)
	if bq.LinkID != 0 && !found {
		return httpx.Fail(fiber.StatusNotFound, companion.T("messages.not_found", locale))
	}
	names, err := svc.Names(ctx, ownerIDs...)
	if err != nil {
		return err
	}

	phase := PhaseGeneral
	var linkID, partnerName any
	if found {
		if phase, err = h.linkPhase(ctx, svc, chosen, u.ID, locale, now); err != nil {
			return err
		}
		linkID = chosen.ID
		partnerName = nullable(names[chosen.OwnerID])
	}
	partners := make([]*jsonx.OrderedMap, 0, len(links))
	for _, l := range links {
		partners = append(partners, jsonx.Obj("link_id", l.ID, "partner_name", nullable(names[l.OwnerID])))
	}

	q := store.New(h.conn)
	phases := phasesArg(phase)
	untagged := int64(0)
	if phase == PhaseGeneral {
		untagged = 1
	}
	fp, err := q.ListCompanionPhaseArticles(ctx, store.ListCompanionPhaseArticlesParams{Untagged: untagged, Phases: phases})
	if err != nil {
		return fmt.Errorf("companion articles: for phase: %w", err)
	}
	forPhase := make([]*jsonx.OrderedMap, 0, len(fp))
	for _, a := range fp {
		forPhase = append(forPhase, h.card(articleCard(a), locale, deflt))
	}

	total, err := q.CountCompanionBlogArticles(ctx)
	if err != nil {
		return fmt.Errorf("companion articles: count: %w", err)
	}
	items := make([]*jsonx.OrderedMap, 0, bq.PerPage)
	offset := (int64(bq.Page) - 1) * int64(bq.PerPage)
	if total > 0 && offset < total && offset <= math.MaxInt32 {
		rows, err := q.ListCompanionBlogArticles(ctx, store.ListCompanionBlogArticlesParams{
			Phases: phases, Limit: int32(bq.PerPage), Offset: int32(offset), //nolint:gosec // G115: bounded above
		})
		if err != nil {
			return fmt.Errorf("companion articles: list: %w", err)
		}
		for _, a := range rows {
			items = append(items, h.card(articleCard(a), locale, deflt))
		}
	}
	p := httpx.Page{Total: int(total), PerPage: bq.PerPage, CurrentPage: bq.Page}
	return httpx.OK(c, jsonx.Obj(
		"phase", phase,
		"link_id", linkID,
		"partner_name", partnerName,
		"partners", partners,
		"for_phase", forPhase,
		"items", items,
		"meta", p.Meta(),
	))
}

// pickLink is the link with id (0 = the first link); found is false without links or for an id that is not one of
// them.
func pickLink(links []companion.Link, id uint64) (companion.Link, bool) {
	for _, l := range links {
		if id == 0 || l.ID == id {
			return l, true
		}
	}
	return companion.Link{}, false
}
