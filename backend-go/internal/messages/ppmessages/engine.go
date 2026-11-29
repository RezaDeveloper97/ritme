package ppmessages

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ritme/backend-go/internal/messages/compiled"
	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/messages/feed"
	"github.com/ritme/backend-go/internal/messages/inbox"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/messages/store"
)

// Alert is one raised postpartum alert with its texts in the request locale.
type Alert struct {
	Def
	Title, Body string
	// Action is the button's words: the contact («call 115») of the red flags and warnings, the CTA of a check-in.
	Action string
	// Held is true when the code-held rule spoke (no served row: a database the seed did not reach, or a locked rule
	// switched off).
	Held bool
}

// Engine evaluates the postpartum alert rules of one user. Reads the rules and writes only her inbox rows.
type Engine struct {
	mq    store.Querier
	rules ruleCache
}

// NewEngine wires the engine on db.
func NewEngine(db store.DBTX) *Engine { return &Engine{mq: store.New(db)} }

// Evaluate runs the pp.* rules over in for userID at now: the matching rules' alerts land in her inbox (a new match
// opens a row, an ended one resolves), and the alerts of the rules that hold come back in display order with their
// texts in locale. in must be the whole input of today (flags and check-in), or the inbox would resolve what it
// leaves out. The screen shows what the day raises whatever the inbox state (acknowledging an alert in the alert
// centre does not hide today's red flag), so the answer does not depend on the inbox write.
func (e *Engine) Evaluate(ctx context.Context, userID uint64, now time.Time, in *facts.PostpartumAlertInput, locale string,
) ([]Alert, error) {
	set, err := e.rules.get(ctx, e.mq)
	if err != nil {
		return nil, err
	}
	f := rules.Facts(facts.PostpartumAlertValues(in))
	if err := set.sync(ctx, e.mq, userID, f, now); err != nil {
		return nil, err
	}
	return set.render(ctx, e.mq, f, locale), nil
}

// Render is the alerts in raises in locale, without touching any inbox (another day's log, a preview).
func (e *Engine) Render(ctx context.Context, in *facts.PostpartumAlertInput, locale string) ([]Alert, error) {
	set, err := e.rules.get(ctx, e.mq)
	if err != nil {
		return nil, err
	}
	return set.render(ctx, e.mq, rules.Facts(facts.PostpartumAlertValues(in)), locale), nil
}

// Texts are the words of rule key in locale as the screens show them (Held: the seed copy of the code-held rule).
func (e *Engine) Texts(ctx context.Context, key, locale string) (Alert, error) {
	set, err := e.rules.get(ctx, e.mq)
	if err != nil {
		return Alert{}, err
	}
	d, _ := DefOf(key)
	if set.byKey[key] == nil {
		return Alert{Def: d}, nil
	}
	return set.alert(feed.RendererOf(ctx, e.mq, set.base), d, locale), nil
}

// PureRender is Render over the code-held rules and the seed copy (no database: the safety path scenarios).
func PureRender(in *facts.PostpartumAlertInput, locale string) []Alert {
	f := rules.Facts(facts.PostpartumAlertValues(in))
	out := []Alert{}
	for _, d := range Defs {
		r := d.Rule(CodeRuleID(d.Key))
		if rules.MatchRule(&r, f) {
			out = append(out, heldAlert(d, locale))
		}
	}
	return out
}

func heldAlert(d Def, locale string) Alert {
	c, _ := CopyOf(d.Key, locale)
	a := Alert{Def: d, Title: c.Title, Body: c.Body, Action: c.CTA, Held: true}
	if c.Contact != "" {
		a.Action = c.Contact
	}
	return a
}

func (s *ruleSet) render(ctx context.Context, q store.Querier, f rules.Facts, locale string) []Alert {
	r := feed.RendererOf(ctx, q, s.base)
	out := []Alert{}
	for _, d := range Defs {
		rule := s.byKey[d.Key]
		if rule == nil || !rules.MatchRule(rule, f) {
			continue
		}
		out = append(out, s.alert(r, d, locale))
	}
	return out
}

func (s *ruleSet) alert(r feed.Renderer, d Def, locale string) Alert {
	if s.held[d.Key] {
		return heldAlert(d, locale)
	}
	rule := s.byKey[d.Key]
	v := r.Text(rule, "a", locale)
	a := Alert{Def: d, Title: v.Title, Body: v.Body, Action: v.CTALabel}
	if c := r.Evidence(rule, locale).Contact; c != "" {
		a.Action = c
	}
	return a
}

// ruleSet is the served pp.* rules of one message snapshot. A key whose row does not exist and a locked key whose row
// is off run the code-held rule; a non-locked key whose row exists but is not served is off (byKey nil).
type ruleSet struct {
	base  *compiled.Compiled
	byKey map[string]*rules.Rule
	inbox *compiled.Compiled
	held  map[string]bool // keys running the code-held rule (texts: the seed copy in the request language)
}

type ruleCache struct {
	mu   sync.Mutex
	memo atomic.Pointer[ruleSet]
}

func (c *ruleCache) get(ctx context.Context, q store.Querier) (*ruleSet, error) {
	base, err := compiled.Load(ctx, q)
	if err != nil {
		return nil, err
	}
	if m := c.memo.Load(); m != nil && m.base == base {
		return m, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if m := c.memo.Load(); m != nil && m.base == base {
		return m, nil
	}
	rows, err := rules.ActiveRows(ctx, q, "")
	if err != nil {
		return nil, fmt.Errorf("postpartum messages: rules: %w", err)
	}
	set := &ruleSet{base: base, byKey: map[string]*rules.Rule{}, held: map[string]bool{}}
	for i := range rows {
		if !strings.HasPrefix(rows[i].RuleKey.String, KeyPrefix) {
			continue
		}
		if r := rules.FromRow(&rows[i]); r.Served() {
			set.byKey[r.RuleKey] = &r
		}
	}
	var box []rules.Rule
	for _, d := range Defs {
		r := set.byKey[d.Key]
		if r == nil {
			id, err := q.GetMessageRuleIDByKey(ctx, sql.NullString{String: d.Key, Valid: true})
			switch {
			case errors.Is(err, sql.ErrNoRows):
				id = CodeRuleID(d.Key)
			case err != nil:
				return nil, fmt.Errorf("postpartum messages: rule id: %w", err)
			case !d.Locked:
				continue // switched off by the admin
			}
			cr := d.Rule(id)
			r = &cr
			set.byKey[d.Key] = r
			set.held[d.Key] = true
		}
		if r.ID < CodeRuleIDBase { // an inbox row needs a stored rule
			box = append(box, *r)
		}
	}
	set.inbox = compiled.CompileRules(box)
	c.memo.Store(set)
	return set, nil
}

// sync runs the inbox diff of the pp.* alerts for userID over f at now (user-local).
func (s *ruleSet) sync(ctx context.Context, q store.Querier, userID uint64, f rules.Facts, now time.Time) error {
	box := inbox.New(q, nil, nil).WithLoader(func(context.Context) (*compiled.Compiled, error) { return s.inbox, nil })
	if _, err := box.Evaluate(ctx, userID, f, now); err != nil {
		return fmt.Errorf("postpartum messages: inbox: %w", err)
	}
	return nil
}

// NewEngineQ is NewEngine over a querier (the safety harness's live reads).
func NewEngineQ(q store.Querier) *Engine { return &Engine{mq: q} }
