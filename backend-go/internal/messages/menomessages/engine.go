package menomessages

import (
	"context"
	"embed"
	"io/fs"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ritme/backend-go/internal/catalog"
	"github.com/ritme/backend-go/internal/checkups"
	"github.com/ritme/backend-go/internal/checkups/engine"
	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/menopause"
	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/messages/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

//go:embed lang/*/*.json
var langFS embed.FS

var translator = sync.OnceValue(func() *lang.Translator {
	sub, err := fs.Sub(langFS, "lang")
	if err != nil {
		panic(err)
	}
	t, err := lang.New(sub, lang.FallbackLocale)
	if err != nil {
		panic(err)
	}
	return t
})

// fallbackText is the embedded copy of rule/key in locale (the fallback locale's when missing).
func fallbackText(rule, key, locale string) string {
	k := "menopause_messages." + rule + "." + key
	if s := translator().Trans(k, nil, locale); s != k {
		return s
	}
	return ""
}

func uitoa(n uint64) string { return strconv.FormatUint(n, 10) }

// SignalSource is where the facts come from (*menopause.Service).
type SignalSource interface {
	Signals(ctx context.Context, userID uint64, now time.Time) (menopause.Signals, error)
}

// Engine evaluates the menopause messages of one user. Reads only, all scoped to the user.
type Engine struct {
	mq    store.Querier
	src   SignalSource
	rules ruleCache
}

// NewEngine wires the engine: db for the message_contents texts, src for the menopause facts.
func NewEngine(db store.DBTX, src SignalSource) *Engine {
	return &Engine{mq: store.New(db), src: src}
}

// Message is one raised message with its texts in the request locale.
type Message struct {
	Hit
	Texts       map[string]string // TextKeys → text (placeholders filled)
	NeedsReview bool
}

// Result is the user's menopause messages of today.
type Result struct {
	Signals  menopause.Signals
	Messages []Message
}

// Evaluate runs the meno.* rules for userID at now (the alerts through her inbox) and resolves the texts of the hits;
// loc picks the texts (request locale, then the default language).
func (e *Engine) Evaluate(ctx context.Context, userID uint64, now time.Time, loc catalog.Localizer) (Result, error) {
	sig, err := e.src.Signals(ctx, userID, signalsAt(now))
	if err != nil {
		return Result{}, err
	}
	res := Result{Signals: sig, Messages: []Message{}}
	set, err := e.rules.get(ctx, e.mq)
	if err != nil {
		return Result{}, err
	}
	// The facts of the signals (checkup titles in the request language) through the alerts inbox: a new match opens
	// a row, a repeated one merges into it, an ended one resolves (also when she left menopause mode).
	in := Input(sig, func(it *engine.Item) string { return checkupTitle(Hit{Checkup: it}, sig, loc) })
	open, err := set.sync(ctx, e.mq, userID, rules.Facts(facts.MenopauseValues(in)), now)
	if err != nil {
		return Result{}, err
	}
	for _, h := range DetectWith(sig, set.holds(open, userID, now)) {
		m := Message{Hit: h, Texts: map[string]string{}}
		switch {
		case h.Kind == KindTip:
			m.Texts = itemTexts(h.Item, loc)
			m.NeedsReview = h.Item.NeedsReview
		case h.Rule == RuleBleeding:
			m.Texts = itemTexts(h.Item, loc)
			m.NeedsReview = h.Item == nil || h.Item.NeedsReview
			for _, k := range TextKeys {
				if strings.TrimSpace(m.Texts[k]) == "" {
					m.Texts[k], m.NeedsReview = fallbackText(h.Rule, k, loc.Locale), true
				}
			}
		default:
			// D-216: the texts are the rule's own (meno.<rule> — the same copy the alerts inbox shows and an admin
			// edits under the engine's messages), with this hit's values; no second copy in message_contents.
			v, held := set.texts(ctx, e.mq, KeyPrefix+h.Rule, loc.Locale)
			vars := placeholders(h, sig, loc)
			m.Texts["title"], m.Texts["body"], m.Texts["action"] = vars.Replace(v.Title), vars.Replace(v.Body), vars.Replace(v.CTALabel)
			m.NeedsReview = held
		}
		res.Messages = append(res.Messages, m)
	}
	return res, nil
}

// signalsAt is the instant the signals are read at for the user-local now: the signals take the Tehran day of their
// instant, so a local day that differs from Tehran's is read at noon Tehran of that day (as the feed's
// StoreSource.MenopauseInput does).
func signalsAt(now time.Time) time.Time {
	day := civildate.FromTime(now)
	if civildate.InTehran(now) == day {
		return now
	}
	return day.TehranMidnight().Add(12 * time.Hour)
}

// itemTexts are a catalog item's title, body and meta.cta (action) in the request locale.
func itemTexts(it *catalog.Item, loc catalog.Localizer) map[string]string {
	out := map[string]string{"title": "", "body": "", "action": ""}
	if it == nil {
		return out
	}
	out["title"], _ = loc.Text(it.Title).(string)
	out["body"], _ = loc.Text(it.Body).(string)
	if meta, ok := loc.Meta(it.Meta).(*jsonx.OrderedMap); ok {
		if v, ok := meta.Get("cta"); ok {
			out["action"], _ = v.(string)
		}
	}
	return out
}

func cl(loc catalog.Localizer) checkups.Lang {
	return checkups.Lang{Locale: loc.Locale, Default: loc.Default}
}

// checkupTitle is the checkup's title in the request locale ("" when the plan has no row for it).
func checkupTitle(h Hit, sig menopause.Signals, loc catalog.Localizer) string {
	if h.Checkup == nil || sig.Plan == nil {
		return ""
	}
	t, _ := sig.Plan.ItemJSON(*h.Checkup, cl(loc)).Get("title")
	s, _ := t.(string)
	return s
}

// placeholders are the values of the rule copy's {meno_*} variables for this hit, numbers in the locale's digits and
// dates in its calendar.
func placeholders(h Hit, sig menopause.Signals, loc catalog.Localizer) *strings.Replacer {
	num := func(n int) string { return checkups.LocalizeDigits(strconv.Itoa(n), loc.Locale) }
	var kv []string
	switch h.Rule {
	case RuleCheckupOverdue:
		kv = []string{"{meno_overdue_checkup}", checkupTitle(h, sig, loc)}
	case RuleCheckupDue:
		kv = []string{"{meno_due_checkup}", checkupTitle(h, sig, loc)}
	case RuleScoreWorsened:
		prev, delta := 0, 0
		if h.Score.Previous != nil {
			prev = h.Score.Previous.Total
		}
		if d := h.Score.Delta(); d != nil {
			delta = *d
		}
		kv = []string{"{meno_score_total}", num(h.Score.Total), "{meno_score_previous}", num(prev), "{meno_score_rise}", num(delta)}
	case RuleHRTReview:
		kv = []string{"{meno_hrt_name}", h.Treatment.Name, "{meno_hrt_on}", checkups.FullDate(h.Treatment.ReviewOn.Date, loc.Locale)}
	}
	return strings.NewReplacer(kv...)
}

// JSON renders the result: {mode, stage, messages: [{key, kind, priority, title, body, action, link, needs_review,
// data}]}; data is the rule's facts (null for tips).
func (r Result) JSON(loc catalog.Localizer) *jsonx.OrderedMap {
	list := make([]any, 0, len(r.Messages))
	for _, m := range r.Messages {
		var link any
		if m.Link != "" {
			link = m.Link
		}
		list = append(list, jsonx.Obj(
			"key", m.Rule,
			"kind", m.Kind,
			"priority", m.Priority,
			"title", emptyToNil(m.Texts["title"]),
			"body", emptyToNil(m.Texts["body"]),
			"action", emptyToNil(m.Texts["action"]),
			"link", link,
			"needs_review", m.NeedsReview,
			"data", m.data(r.Signals, loc),
		))
	}
	var stage any
	if s := r.Signals.Stage.Stage; s != "" {
		stage = s
	}
	return jsonx.Obj("mode", string(r.Signals.Mode), "stage", stage, "messages", list)
}

func emptyToNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (m Message) data(sig menopause.Signals, loc catalog.Localizer) any {
	if m.Kind == KindTip { // a tip's key is its catalog code, which may repeat a rule key (meno_tips hrt_review)
		return nil
	}
	switch m.Rule {
	case RuleBleeding:
		var last any
		if m.BleedingLastOn != nil {
			last = *m.BleedingLastOn
		}
		return jsonx.Obj("last_on", last)
	case RuleCheckupOverdue, RuleCheckupDue:
		return jsonx.Obj("count", m.CheckupCount, "checkup", sig.Plan.ItemJSON(*m.Checkup, cl(loc)))
	case RuleScoreWorsened:
		var prev, prevMonth any
		if p := m.Score.Previous; p != nil {
			prev, prevMonth = p.Total, p.Month
		}
		return jsonx.Obj(
			"month", m.Score.Month, "total", m.Score.Total,
			"previous_month", prevMonth, "previous", prev, "delta", *m.Score.Delta(),
		)
	case RuleHRTReview:
		return jsonx.Obj(
			"treatment_item_id", m.Treatment.ID, "name", m.Treatment.Name,
			"review_on", m.Treatment.ReviewOn.Date, "days_left", m.DaysLeft,
		)
	}
	return nil
}
