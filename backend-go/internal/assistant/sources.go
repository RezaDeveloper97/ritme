package assistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ritme/backend-go/internal/analysis"
	"github.com/ritme/backend-go/internal/healthlog"
	"github.com/ritme/backend-go/internal/i18n"
	"github.com/ritme/backend-go/internal/labs"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/postpartum"
	"github.com/ritme/backend-go/internal/postpartum/guide"
	"github.com/ritme/backend-go/internal/pregnancy"
	"github.com/ritme/backend-go/internal/pregnancy/calc"
	pregstore "github.com/ritme/backend-go/internal/pregnancy/store"
	"github.com/ritme/backend-go/internal/pregnancy/v2/daylog"
)

// The assistant-built profile parts (ProfilePregnancy, ProfileRecentLogs, ProfileLabs). Each reader returns a small,
// inert JSON-ready value, or nil when there is nothing to tell. What they never send: names, ids, free text (log
// notes, custom items, the pregnancy visit note, lab titles / lab names / feedback), and anything about a pregnancy
// loss — a loss leaves the pregnancy profile behind with pregnancy_mode off, so a pregnancy counts only while it is
// active; the miscarriage-history flag is never read; hCG results are left out of the labs. Dates are relative
// ("days_ago") so the payload does not carry a calendar date.

// Limits of the built parts.
const (
	RecentLogDays    = 14
	RecentLabs       = 2   // lab reports
	RecentLabMonths  = 6   // window of the lab reports
	MaxLabResults    = 25  // results per report (out-of-range first)
	recentLabDays    = 182 // RecentLabMonths in days
	maxLogSymptoms   = 8
	maxPregSymptoms  = 8
	maxConditionKeys = 8
)

// Sources read the assistant-built parts; a nil reader leaves its part empty.
type Sources struct {
	Pregnancy  func(ctx context.Context, userID uint64, today civildate.Date) (any, error)
	RecentLogs func(ctx context.Context, userID uint64, today civildate.Date, locale string) (any, error)
	Labs       func(ctx context.Context, userID uint64, today civildate.Date, locale string) (any, error)
}

// codeRe accepts machine codes only (a pre-existing-condition value typed by hand never reaches the model).
var codeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// pregnancyStatus is the current pregnancy or postpartum status: {status: pregnant|postpartum|none_recorded, …}.
func pregnancyStatus(db *sql.DB) func(ctx context.Context, userID uint64, today civildate.Date) (any, error) {
	pq := pregstore.New(db)
	pp := postpartum.NewService(db)
	return func(ctx context.Context, userID uint64, today civildate.Date) (any, error) {
		p, err := pregnancy.LoadProfile(ctx, pq, userID)
		if err != nil {
			return nil, fmt.Errorf("assistant: pregnancy profile: %w", err)
		}
		if p != nil && p.PregnancyMode {
			out := map[string]any{"status": "pregnant"}
			d, ok, err := pregnancy.ResolveDating(ctx, pq, p, today) // days_to_due_date as /pregnancy/status (BE05-6)
			if err != nil {
				return nil, err
			}
			if ok {
				out["week"] = d.CurrentWeek()
				out["gestational_age"] = fmt.Sprintf("%dw%dd", d.Weeks, d.Days)
				out["trimester"] = d.Trimester()
				out["days_to_due_date"] = d.DaysLeft()
			} else {
				out["week"] = nil // pregnant, but no dating data: the model should ask
			}
			// Risk facts she recorded, built here instead of calc.IsHighRisk (which mixes in miscarriage history).
			if p.HasHighRiskHistory.Valid && p.HasHighRiskHistory.Bool {
				out["high_risk_history"] = true
			}
			if strings.EqualFold(p.RhFactor.String, "negative") {
				out["rh_negative"] = true
			}
			var conds []string
			for _, c := range calc.Conditions(p) {
				if s, ok := c.(string); ok && codeRe.MatchString(s) && len(conds) < maxConditionKeys {
					conds = append(conds, s)
				}
			}
			if len(conds) > 0 {
				out["pregnancy_conditions"] = conds
			}
			return out, nil
		}
		st, err := pp.State(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("assistant: postpartum state: %w", err)
		}
		if st.Active() && st.Profile != nil {
			g := guide.StatusOn(st.Profile.BirthDate, today)
			out := map[string]any{"status": "postpartum", "days_since_birth": g.DaysSinceBirth, "week_after_birth": g.Week,
				"phase": g.Phase, "baby_count": int(st.Profile.BabyCount), "delivery": nil, "breastfeeding": nil}
			if st.Profile.DeliveryType.Valid && codeRe.MatchString(st.Profile.DeliveryType.String) {
				out["delivery"] = st.Profile.DeliveryType.String
			}
			if st.Profile.Breastfeeding.Valid {
				out["breastfeeding"] = st.Profile.Breastfeeding.Bool
			}
			return out, nil
		}
		// Not pregnant and not postpartum in the app; she may simply not have recorded it.
		return map[string]any{"status": "none_recorded"}, nil
	}
}

// recentLogs summarises the last RecentLogDays days: symptom days with labels (no custom items, no moods), bleeding,
// sleep and mood counts, and — while pregnant — the pregnancy day log's symptoms. nil when nothing was logged.
func recentLogs(db *sql.DB, bundles *i18n.TranslationStore) func(ctx context.Context, userID uint64, today civildate.Date, locale string) (any, error) {
	logs := healthlog.NewService(db)
	pq := pregstore.New(db)
	preg := daylog.NewService(pq, nil)
	return func(ctx context.Context, userID uint64, today civildate.Date, locale string) (any, error) {
		rng := analysis.NewRange(analysis.Range2W, today)
		rows, err := logs.Range(ctx, userID, rng.From, today)
		if err != nil {
			return nil, fmt.Errorf("assistant: recent logs: %w", err)
		}
		dayRows := make([]analysis.DayEntries, len(rows))
		for i, r := range rows {
			dayRows[i] = analysis.DayEntries{Date: r.Date, Entries: r.Entries}
		}
		in := &analysis.Input{Today: today, Range: rng, Days: analysis.BuildDays(dayRows)}
		syms := analysis.BuildSymptoms(in)
		var cp *analysis.Copy
		if bundles != nil {
			cp = analysis.NewCopy(bundles.NamespaceMessages(locale, analysis.Namespace, locale),
				bundles.NamespaceMessages(locale, healthlog.TaxonomyNamespace, locale))
		}
		out := map[string]any{"days": RecentLogDays}
		logged := 0
		if len(in.Days) > 0 {
			var bleeding, heavy, spotting, shortSleep, lowMood int
			for _, d := range in.Days {
				if d.Flow != "" {
					bleeding++
				}
				if d.Flow == "heavy" || d.Flow == "very_heavy" {
					heavy++
				}
				if d.Spotting {
					spotting++
				}
				if d.ShortSleep() {
					shortSleep++
				}
				if good, ok := d.GoodMood(); ok && !good {
					lowMood++
				}
			}
			logged = len(in.Days)
			top := []map[string]any{}
			for _, t := range syms.Top {
				if analysis.IsMoodKey(t.Key) || strings.Contains(t.Key, "custom_") || len(top) >= maxLogSymptoms {
					continue
				}
				label := t.Key
				if cp != nil {
					label = cp.SymptomLabel(t.Key)
				}
				top = append(top, map[string]any{"symptom": label, "days": t.Days})
			}
			out["symptoms"] = top
			out["bleeding_days"], out["heavy_flow_days"], out["spotting_days"] = bleeding, heavy, spotting
			out["short_sleep_days"], out["low_mood_days"] = shortSleep, lowMood
		}
		if p, err := pregnancy.LoadProfile(ctx, pq, userID); err == nil && p != nil && p.PregnancyMode {
			if ps, days := pregnancySymptoms(ctx, preg, userID, rng.From, today, locale); days > 0 {
				out["pregnancy_symptoms"] = ps
				logged = max(logged, days)
			}
		}
		if logged == 0 {
			return nil, nil
		}
		out["days_logged"] = logged
		return out, nil
	}
}

// pregnancySymptoms counts the pregnancy day log's symptoms (codes, worst severity) over [from, to]; the visit note
// and water are never read. A failing report (not pregnant any more, no dating) counts as nothing.
func pregnancySymptoms(ctx context.Context, svc *daylog.Service, userID uint64, from, to civildate.Date, locale string) ([]map[string]any, int) {
	rep, err := svc.Report(ctx, userID, from, to, time.Now(), locale)
	if err != nil || rep == nil {
		return nil, 0
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return nil, 0
	}
	var body struct {
		Days []struct {
			Symptoms map[string]string `json:"symptoms"`
		} `json:"days"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return nil, 0
	}
	type agg struct {
		days  int
		worst string
	}
	by := map[string]*agg{}
	for _, d := range body.Days {
		for k, sev := range d.Symptoms {
			if !codeRe.MatchString(k) {
				continue
			}
			a := by[k]
			if a == nil {
				a = &agg{}
				by[k] = a
			}
			a.days++
			if severityRank(sev) > severityRank(a.worst) {
				a.worst = sev
			}
		}
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if by[keys[i]].days != by[keys[j]].days {
			return by[keys[i]].days > by[keys[j]].days
		}
		return keys[i] < keys[j]
	})
	out := []map[string]any{}
	for _, k := range keys {
		if len(out) >= maxPregSymptoms {
			break
		}
		out = append(out, map[string]any{"symptom": k, "days": by[k].days, "worst": by[k].worst})
	}
	return out, len(body.Days)
}

func severityRank(s string) int {
	switch strings.ToLower(s) {
	case "mild", "low", "1":
		return 1
	case "moderate", "medium", "2":
		return 2
	case "severe", "high", "3":
		return 3
	}
	return 0
}

// hcgRe drops pregnancy-hormone results: a lone hCG sheet can be a loss follow-up.
var hcgRe = regexp.MustCompile(`(?i)hcg`)

// recentLabs are the results of the latest RecentLabs ready reports of the last RecentLabMonths months: test name,
// value, unit, reference range and state (out-of-range first, at most MaxLabResults each). Unconfirmed OCR reads and
// hCG are left out. nil when there is none.
func recentLabs(svc *labs.Service) func(ctx context.Context, userID uint64, today civildate.Date, locale string) (any, error) {
	return func(ctx context.Context, userID uint64, today civildate.Date, locale string) (any, error) {
		list, err := svc.List(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("assistant: labs: %w", err)
		}
		var cat *labs.Catalog
		out := []map[string]any{}
		for _, lab := range list {
			if len(out) >= RecentLabs {
				break
			}
			if lab.Status != labs.StatusReady {
				continue
			}
			date := labDay(lab.TakenOn, lab.CreatedAt)
			if date.IsZero() || date.DiffDays(today) > recentLabDays {
				continue
			}
			if cat == nil {
				if cat, err = svc.Catalog(ctx); err != nil {
					return nil, fmt.Errorf("assistant: labs catalog: %w", err)
				}
			}
			rows, err := svc.Markers(ctx, userID, lab.ID)
			if err != nil {
				return nil, fmt.Errorf("assistant: lab markers: %w", err)
			}
			evals, err := svc.EvaluateLab(ctx, lab, rows, cat)
			if err != nil {
				return nil, fmt.Errorf("assistant: lab evaluate: %w", err)
			}
			results := labResults(evals, locale)
			if len(results) == 0 {
				continue
			}
			out = append(out, map[string]any{"days_ago": max(date.DiffDays(today), 0), "category": lab.Category,
				"results": results})
		}
		if len(out) == 0 {
			return nil, nil
		}
		return out, nil
	}
}

// labResults are the confirmed results of one report, out-of-range first.
func labResults(evals []labs.Evaluated, locale string) []map[string]any {
	type row struct {
		attention bool
		v         map[string]any
	}
	var rows []row
	for _, e := range evals {
		if e.Unconfirmed {
			continue
		}
		name := e.Row.Name
		if e.Marker != nil {
			if n := i18n.PickString(e.Marker.Title, locale, ""); n != "" {
				name = n
			}
		}
		if hcgRe.MatchString(name) || hcgRe.MatchString(e.Row.Code.String) {
			continue
		}
		name = cleanValue(name, 60)
		if name == "" {
			continue
		}
		var value any
		switch {
		case e.Value != nil:
			value = *e.Value
		case e.Row.ValueText.Valid:
			value = cleanValue(e.Row.ValueText.String, 30)
		default:
			continue
		}
		v := map[string]any{"test": name, "value": value, "state": e.State}
		if e.Row.Unit.Valid && e.Row.Unit.String != "" {
			v["unit"] = cleanValue(e.Row.Unit.String, 20)
		}
		if r := rangeText(e.Range); r != "" {
			v["range"] = r
		}
		rows = append(rows, row{attention: labs.Attention(e.State), v: v})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].attention && !rows[j].attention })
	out := make([]map[string]any, 0, min(len(rows), MaxLabResults))
	for i := range rows {
		if len(out) >= MaxLabResults {
			break
		}
		out = append(out, rows[i].v)
	}
	return out
}

func rangeText(r labs.Range) string {
	f := func(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }
	switch {
	case r.Low != nil && r.High != nil:
		return f(*r.Low) + "-" + f(*r.High)
	case r.Low != nil:
		return ">=" + f(*r.Low)
	case r.High != nil:
		return "<=" + f(*r.High)
	}
	return cleanValue(r.Text, 40)
}

func labDay(taken civildate.NullDate, created sql.NullTime) civildate.Date {
	if taken.Valid {
		return taken.Date
	}
	if created.Valid {
		return civildate.InTehran(created.Time)
	}
	return civildate.Date{}
}

// NewSources wires the three readers (labsSvc nil = no lab results; bundles nil = symptom keys instead of labels).
func NewSources(db *sql.DB, labsSvc *labs.Service, bundles *i18n.TranslationStore) Sources {
	s := Sources{Pregnancy: pregnancyStatus(db), RecentLogs: recentLogs(db, bundles)}
	if labsSvc != nil {
		s.Labs = recentLabs(labsSvc)
	}
	return s
}
