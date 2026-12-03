package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ritme/backend-go/internal/healthrecord"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// RecordProfile builds the shared profile: age and life_mode from the health record's person, the record sections of
// the same name (share audience: no free-text notes, no name), and the assistant-built parts from src.
func RecordProfile(svc *healthrecord.Service, src Sources) ProfileBuilder {
	return func(ctx context.Context, userID uint64, keys []string, today civildate.Date, locale string) (map[string]any, error) {
		out := map[string]any{}
		built := map[string]func() (any, error){
			ProfilePregnancy:  func() (any, error) { return call(src.Pregnancy, ctx, userID, today) },
			ProfileRecentLogs: func() (any, error) { return callL(src.RecentLogs, ctx, userID, today, locale) },
			ProfileLabs:       func() (any, error) { return callL(src.Labs, ctx, userID, today, locale) },
		}
		sections := []string{} // non-nil: Build builds only these
		for _, k := range keys {
			if f, ok := built[k]; ok {
				v, err := f()
				if err != nil {
					return nil, err
				}
				out[k] = v
				continue
			}
			if k != ProfileAge && k != ProfileLifeMode {
				sections = append(sections, k)
			}
		}
		rec, err := svc.Build(ctx, userID, healthrecord.AudienceShare, healthrecord.Options{Today: today, Locale: locale,
			DefaultLocale: locale, Sections: sections})
		if err != nil {
			return nil, fmt.Errorf("assistant: health record: %w", err)
		}
		var person map[string]any
		if raw, err := json.Marshal(rec.Person); err == nil {
			_ = json.Unmarshal(raw, &person)
		}
		for _, k := range []string{ProfileAge, ProfileLifeMode} {
			if slices.Contains(keys, k) {
				out[k] = person[k]
			}
		}
		for _, sec := range rec.Sections {
			if !slices.Contains(sections, sec.Key) {
				continue
			}
			if sec.Empty {
				out[sec.Key] = nil
				continue
			}
			var v any
			if raw, err := json.Marshal(sec.Data); err == nil {
				_ = json.Unmarshal(raw, &v)
			}
			if sec.Key == ProfilePregnancies {
				v = withoutLosses(v)
			}
			out[sec.Key] = v
		}
		return out, nil
	}
}

// withoutLosses drops every pregnancy that did not end in a birth (tracked losses and manual «ended» rows) from the
// pregnancies section and recounts it: a loss is never sent to the model, not even as a count. nil when nothing is
// left.
func withoutLosses(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	items, _ := m["items"].([]any)
	kept, births := []any{}, 0
	for _, it := range items {
		e, ok := it.(map[string]any)
		if !ok {
			continue
		}
		switch e["outcome"] {
		case healthrecord.OutcomeVaginal, healthrecord.OutcomeCesarean, healthrecord.OutcomeBirth:
			births++
		case healthrecord.OutcomeOngoing:
		default:
			continue
		}
		kept = append(kept, map[string]any{"outcome": e["outcome"], "date": e["date"], "baby_count": e["baby_count"]})
	}
	if len(kept) == 0 {
		return nil
	}
	return map[string]any{"pregnancies_count": len(kept), "births_count": births, "items": kept}
}

func call(f func(context.Context, uint64, civildate.Date) (any, error), ctx context.Context, userID uint64,
	today civildate.Date,
) (any, error) {
	if f == nil {
		return nil, nil
	}
	return f(ctx, userID, today)
}

func callL(f func(context.Context, uint64, civildate.Date, string) (any, error), ctx context.Context, userID uint64,
	today civildate.Date, locale string,
) (any, error) {
	if f == nil {
		return nil, nil
	}
	return f(ctx, userID, today, locale)
}
