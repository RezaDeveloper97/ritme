package challenges

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/ritme/backend-go/internal/challenges/store"
	"github.com/ritme/backend-go/internal/cycle/engine"
	"github.com/ritme/backend-go/internal/cycle/metrics"
	"github.com/ritme/backend-go/internal/cycle/resolver"
	cycleservice "github.com/ritme/backend-go/internal/cycle/service"
	"github.com/ritme/backend-go/internal/cycle/state"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/healthlog"
	"github.com/ritme/backend-go/internal/messages"
	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/messages/feed"
	"github.com/ritme/backend-go/internal/messages/rules"
	msgstore "github.com/ritme/backend-go/internal/messages/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/configcache"
	pstore "github.com/ritme/backend-go/internal/pregnancy/store"
)

// Tables are what the pool snapshot reads; the admin suggestion writers publish it (configcache.Changed).
var Tables = []string{"challenges"}

// pool is the active suggestions in admin order (admin config, T-M9-13: one load per process until an admin write or
// the 60 s TTL). Shared rows: never modify them.
var pool = configcache.New[[]Suggestion]("challenges:suggestions", Tables, nil)

// Service picks the day's suggestion.
type Service struct {
	db     store.DBTX
	q      *store.Queries
	states state.UserStates // nil = CYCLE_ENGINE=v1
}

// NewService wires the service on db.
func NewService(db store.DBTX) *Service { return &Service{db: db, q: store.New(db)} }

// WithEngine reads the main phase off the v6 engine state (so the suggestion and the home card agree). nil keeps v1.
func (s *Service) WithEngine(st state.UserStates) *Service {
	s.states = st
	return s
}

// Active is the pool: the active suggestions in admin sort_order, id.
func (s *Service) Active(ctx context.Context) ([]Suggestion, error) {
	out, err := pool.GetWith(ctx, func(ctx context.Context) ([]Suggestion, error) {
		rows, err := s.q.ListActiveSuggestions(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]Suggestion, len(rows))
		for i, r := range rows {
			out[i] = suggestionOf(r)
		}
		return out, nil
	})
	if err != nil {
		return nil, fmt.Errorf("challenges: pool: %w", err)
	}
	return out, nil
}

// Today is the user's suggestion for today (ok = false: none matches). The facts are read only when a suggestion of
// the pool has conditions on them, so a pool of general suggestions costs no user read.
func (s *Service) Today(ctx context.Context, userID uint64, today civildate.Date) (Suggestion, bool, error) {
	return s.TodayWith(ctx, userID, today, nil)
}

// TodayWith is Today over facts the caller already holds: a name present in known is not read again. /home passes
// the life mode and the cycle phase (and under v6 the engine mode and PMS window) its own snapshot already has, so
// the picker adds only today's log entries (query budget, T-M12-30).
func (s *Service) TodayWith(ctx context.Context, userID uint64, today civildate.Date, known rules.Facts) (Suggestion, bool, error) {
	p, err := s.Active(ctx)
	if err != nil || len(p) == 0 {
		return Suggestion{}, false, err
	}
	f, err := s.factsWith(ctx, userID, today, Need(p), known)
	if err != nil {
		return Suggestion{}, false, err
	}
	sg, ok := Pick(p, UserOf(f), userID, today)
	return sg, ok, nil
}

// Facts computes the named facts for the user: life_mode from the health log, main_phase from the cycle engine (v6
// state, or the v1 resolver) and every other name from the message fact registry. mode falls back to the life mode
// when the registry has no engine mode (UserOf).
func (s *Service) Facts(ctx context.Context, userID uint64, today civildate.Date, need []string) (rules.Facts, error) {
	return s.factsWith(ctx, userID, today, need, nil)
}

// factsWith is Facts that copies known and reads only the needed names known lacks.
func (s *Service) factsWith(ctx context.Context, userID uint64, today civildate.Date, need []string, known rules.Facts) (rules.Facts, error) {
	f := rules.Facts{}
	var missing []string
	for _, n := range need {
		if v, ok := known[n]; ok {
			f[n] = v
		} else {
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return f, nil
	}
	if slices.Contains(missing, FactLifeMode) { // first: it tells the registry whether a pregnancy log can exist
		mode, err := healthlog.NewService(s.db).LifeMode(ctx, userID)
		if err != nil {
			return nil, err
		}
		f[FactLifeMode] = mode
	}
	var registry []string
	for _, n := range missing {
		if n != FactLifeMode && n != FactMainPhase && facts.GroupOf(n) != "" {
			registry = append(registry, n)
		}
	}
	if len(registry) > 0 {
		src := messages.NewStoreSource(msgstore.New(s.db), pstore.New(s.db), userID, today).WithEngine(s.states)
		sources := src.FactSources()
		if lm, ok := f[FactLifeMode].(string); ok && lm != string(enums.LifeModePregnancy) {
			// No active pregnancy (ResolveLifeMode says pregnancy exactly when one is active): symptoms_today has no
			// pregnancy symptom log to merge, so skip the fact-profile read that would only find that out.
			sources.Logs = dayLogsOnly{src}
		}
		fs := facts.New(sources, today, "")
		if err := fs.Need(ctx, registry...); err != nil {
			return nil, fmt.Errorf("challenges: facts: %w", err)
		}
		maps.Copy(f, fs.Values())
	}
	if slices.Contains(missing, FactMainPhase) {
		phase, err := s.phase(ctx, userID, today)
		if err != nil {
			return nil, err
		}
		if phase != "" {
			f[FactMainPhase] = phase
		}
	}
	return f, nil
}

// dayLogsOnly is a facts.LogSource without the PregnancySymptomSource extension (a user with no active pregnancy).
type dayLogsOnly struct{ facts.LogSource }

// phase is today's main phase ("unknown" when the user has no usable cycle). With the v6 state provider
// (CYCLE_ENGINE ≠ v1, D-136) it is the engine's, so the suggestion and the home card agree; v1 keeps the legacy
// resolver.
func (s *Service) phase(ctx context.Context, userID uint64, today civildate.Date) (string, error) {
	if s.states != nil {
		es, err := s.states.ForUser(ctx, userID, today)
		if err != nil {
			return "", fmt.Errorf("challenges: engine state: %w", err)
		}
		d := engine.DayOf(today)
		return es.Resolve(d, d).MainPhase.String(), nil
	}
	sn, err := cycleservice.New(s.db, nil).Load(ctx, userID, today, today, today) // the one shared v1 loader
	if err != nil {
		return "", fmt.Errorf("challenges: cycle: %w", err)
	}
	return PhaseV1(sn, today), nil
}

// PhaseV1 is the main phase of day under CYCLE_ENGINE=v1, off a loaded snapshot (only its profile and history are
// read, so any log window will do): /home passes its own snapshot's phase instead of a second load.
func PhaseV1(sn *cycleservice.Snapshot, day civildate.Date) string {
	profile := sn.EngineProfile()
	m := metrics.Calculate(sn.Histories, profile)
	return string(resolver.Resolve(sn.Histories, profile, day, day, m).MainPhase)
}

// NeedFacts are the facts the pool's conditions read (the feed adds them to its prefetch).
func (s *Service) NeedFacts(ctx context.Context) ([]string, error) {
	p, err := s.Active(ctx)
	if err != nil {
		return nil, err
	}
	return Need(p), nil
}

// FeedPick is the daily_challenge slot's suggestion, decided by Pick on the facts the feed already built (no query
// on a warm pool snapshot).
func (s *Service) FeedPick(ctx context.Context, userID uint64, today civildate.Date, f rules.Facts) (feed.ChallengeCard, bool, error) {
	p, err := s.Active(ctx)
	if err != nil || len(p) == 0 {
		return feed.ChallengeCard{}, false, err
	}
	sg, ok := Pick(p, UserOf(f), userID, today)
	if !ok {
		return feed.ChallengeCard{}, false, nil
	}
	card := feed.ChallengeCard{ID: sg.ID, Title: sg.Title, Category: sg.Category.String}
	if sg.Description.Valid {
		card.Description = sg.Description.V
	}
	return card, true, nil
}

var _ feed.ChallengeSource = (*Service)(nil)
