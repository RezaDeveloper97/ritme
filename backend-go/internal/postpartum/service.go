// Package postpartum is the postpartum mode API (bloom B-N5-01; artboards nbl_v15_Main, nbl_v15_Recovery,
// nbl_v15_MoodCheck): activation (from an active pregnancy or directly), the status since the birth, the recovery
// log and the EPDS mood checks with their safety path.
//
// Built on what exists, nothing duplicated:
//   - the mode is bloom's user_life_profiles.life_mode = postpartum (B-N2-01); activating from pregnancy closes the
//     pregnancy profile like /pregnancy/deactivate and records the birth here (source pregnancy = delivered; a loss is
//     CB-LOSS-01's own path and never lands here);
//   - the recovery log is log taxonomy v2 slots (healthlog.Service, B-N3-01) — see recovery.go;
//   - the week tips, alerts and safety texts are admin message_contents with an embedded fallback (guide).
//
// Health data: every read and write is scoped to the authenticated user; EPDS answers are never logged, never sent to
// analytics and never exposed to companions (no companion section reads postpartum data — a future grant must be
// explicit).
package postpartum

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	rootdb "github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/companion"
	"github.com/ritme/backend-go/internal/cycle/revision"
	cyclestore "github.com/ritme/backend-go/internal/cycle/store"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/healthlog"
	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/postpartum/guide"
	"github.com/ritme/backend-go/internal/postpartum/store"
	pregstore "github.com/ritme/backend-go/internal/pregnancy/store"
)

// Sources of a postpartum profile.
const (
	SourcePregnancy = "pregnancy" // activated from an active pregnancy: that pregnancy ended in a birth
	SourceDirect    = "direct"
)

// Delivery types.
var DeliveryTypes = []string{"vaginal", "cesarean"}

// Activation limits.
const (
	MaxBabyCount = 4
	// MaxBirthAgeDays is how far back a birth date may be (the mode covers the first year).
	MaxBirthAgeDays = 365
	// HistoryLimit caps GET /postpartum/epds.
	HistoryLimit = 52
)

// Service is the postpartum API's logic.
type Service struct {
	db   *sql.DB    // nil in tests that pass a transaction
	conn store.DBTX // what NewService got (the transaction when db is nil)
	q    *store.Queries
	logs *healthlog.Service
}

// NewService returns a Service on db (a *sql.DB, or a transaction).
func NewService(db store.DBTX) *Service {
	s := &Service{conn: db, q: store.New(db), logs: healthlog.NewService(db)}
	if pool, ok := db.(*sql.DB); ok {
		s.db = pool
	}
	return s
}

func tehranNow(now time.Time) sql.NullTime {
	return sql.NullTime{Time: now.In(civildate.Tehran).Truncate(time.Second), Valid: true}
}

// State is the user's mode and postpartum profile.
type State struct {
	Mode    enums.LifeMode
	Profile *store.PostpartumProfile // nil before the first activation
}

// Active reports whether the effective mode is postpartum.
func (s State) Active() bool { return s.Mode == enums.LifeModePostpartum }

// State loads the effective mode (enums.ResolveAccountMode: male → companion, active pregnancy wins, then the stored
// mode) and the profile.
func (s *Service) State(ctx context.Context, userID uint64) (State, error) {
	life, err := s.q.GetPostpartumLifeProfile(ctx, userID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return State{}, fmt.Errorf("postpartum: life profile: %w", err)
	}
	_, err = s.q.GetActivePregnancyProfile(ctx, userID)
	pregnant := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return State{}, fmt.Errorf("postpartum: pregnancy: %w", err)
	}
	goal, err := s.q.GetPostpartumUserGoal(ctx, userID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return State{}, fmt.Errorf("postpartum: user goal: %w", err)
	}
	st := State{Mode: enums.ResolveAccountMode(life.Gender.String, life.LifeMode.String, pregnant, goal)}
	p, err := s.q.GetPostpartumProfile(ctx, userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return State{}, fmt.Errorf("postpartum: profile: %w", err)
	default:
		st.Profile = &p
	}
	return st, nil
}

// ActivateInput is a validated POST /postpartum/activate.
type ActivateInput struct {
	BirthDate    civildate.Date
	DeliveryType string // "" = not told
	BabyCount    int
}

// Activate switches the user to postpartum mode: an active pregnancy is closed as delivered (pregnancy_mode off, as
// /pregnancy/deactivate does), the birth is stored (a later activation overwrites it), the life mode becomes
// postpartum and user_goal / pregnancy_intention follow (non-TTC, no pregnant intention), and every pregnancy grant of
// her companion links goes back to none (companion.ResetModeScopedGrants, T-M9-02: postpartum is not pregnancy, and the
// next pregnancy must not open to a stale grant). One transaction, which bumps the engine revision (T-M9-30).
func (s *Service) Activate(ctx context.Context, userID uint64, in ActivateInput, now time.Time) error {
	return s.engineTx(ctx, userID, func(q *store.Queries, tx store.DBTX) error {
		ts := tehranNow(now)
		p := store.UpsertPostpartumProfileParams{
			UserID: userID, BirthDate: in.BirthDate, BabyCount: uint8(in.BabyCount), Source: SourceDirect, Now: ts, //nolint:gosec // G115: validated 1–MaxBabyCount
		}
		if in.DeliveryType != "" {
			p.DeliveryType = sql.NullString{String: in.DeliveryType, Valid: true}
		}
		pid, err := q.LockActivePregnancyProfile(ctx, userID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return fmt.Errorf("postpartum: lock pregnancy: %w", err)
		default:
			if err := q.ClosePregnancyAsDelivered(ctx, store.ClosePregnancyAsDeliveredParams{Now: ts, ID: pid, UserID: userID}); err != nil {
				return fmt.Errorf("postpartum: close pregnancy: %w", err)
			}
			p.Source = SourcePregnancy
			p.PregnancyProfileID = sql.NullInt64{Int64: int64(pid), Valid: true} //nolint:gosec // G115: auto-increment id
			p.PregnancyClosedAt = ts
		}
		// The pregnancy's preg.* alerts end with it (finding BE05-5): no badge, modal or alert of this pregnancy shows
		// in postpartum or in the next pregnancy — the same archive a loss (pregnancy.EndForLoss) and a new episode do.
		if _, err := pregstore.New(tx).ArchivePregnancyInboxAlerts(ctx, pregstore.ArchivePregnancyInboxAlertsParams{
			UserID: userID, Now: ts,
		}); err != nil {
			return fmt.Errorf("postpartum: archive pregnancy alerts: %w", err)
		}
		if err := q.UpsertPostpartumProfile(ctx, p); err != nil {
			return fmt.Errorf("postpartum: save profile: %w", err)
		}
		if err := q.SetLifeModePostpartum(ctx, store.SetLifeModePostpartumParams{UserID: userID, Now: ts}); err != nil {
			return fmt.Errorf("postpartum: life mode: %w", err)
		}
		if err := q.SyncPostpartumLegacyGoal(ctx, store.SyncPostpartumLegacyGoalParams{Now: ts, UserID: userID}); err != nil {
			return fmt.Errorf("postpartum: legacy goal: %w", err)
		}
		if _, err := companion.ResetModeScopedGrants(ctx, tx, userID, companion.ResetPostpartumStarted, now); err != nil {
			return fmt.Errorf("postpartum: reset pregnancy grants: %w", err)
		}
		return nil
	})
}

// SetBreastfeeding stores the breastfeeding answer (I-04; nil = not answered). ok false when the user has no
// postpartum profile. The flag is an engine input (I-04): the update and the revision bump are one transaction
// (T-M9-30), rolled back — no bump — when there is no profile to update.
func (s *Service) SetBreastfeeding(ctx context.Context, userID uint64, v *bool, now time.Time) (bool, error) {
	var b sql.NullBool
	if v != nil {
		b = sql.NullBool{Bool: *v, Valid: true}
	}
	var n int64
	err := s.engineTx(ctx, userID, func(q *store.Queries, _ store.DBTX) error {
		var err error
		if n, err = q.SetPostpartumBreastfeeding(ctx, store.SetPostpartumBreastfeedingParams{Breastfeeding: b, Now: tehranNow(now), UserID: userID}); err != nil {
			return fmt.Errorf("postpartum: breastfeeding: %w", err)
		}
		if n == 0 {
			return errNoProfile
		}
		return nil
	})
	if errors.Is(err, errNoProfile) {
		return false, nil
	}
	return err == nil, err
}

// errNoProfile rolls SetBreastfeeding's transaction back when the user has no postpartum profile.
var errNoProfile = errors.New("postpartum: no profile")

func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries, tx store.DBTX) error) error {
	return s.inTxBump(ctx, 0, nil, fn)
}

// analysisTx is inTx for an analysis-only write of userID (EPDS, the recovery red-flag row — T-M10-28): when s owns
// the transaction it bumps analysis_rev before the commit; on a caller's transaction (db nil) the caller bumps.
func (s *Service) analysisTx(ctx context.Context, userID uint64, fn func(q *store.Queries) error) error {
	return s.inTxBump(ctx, userID, revision.BumpAnalysis, func(q *store.Queries, _ store.DBTX) error { return fn(q) })
}

// engineTx is inTx for an engine-input write of userID: when s owns the transaction it bumps the engine revision
// before the commit (T-M9-30); on a caller's transaction (db nil) the caller bumps.
func (s *Service) engineTx(ctx context.Context, userID uint64, fn func(q *store.Queries, tx store.DBTX) error) error {
	return s.inTxBump(ctx, userID, revision.Bump, fn)
}

func (s *Service) inTxBump(ctx context.Context, bumpUser uint64, bump func(context.Context, cyclestore.DBTX, uint64) error,
	fn func(q *store.Queries, tx store.DBTX) error,
) error {
	if s.db == nil {
		return fn(s.q, s.conn)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postpartum: begin: %w", err)
	}
	if err := fn(store.New(tx), tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if bumpUser != 0 && bump != nil {
		if err := bump(ctx, tx, bumpUser); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("postpartum: commit: %w", err)
	}
	return nil
}

// Recovery is the user's recovery log of a day: the taxonomy slots plus the red-flag / visit row.
func (s *Service) Recovery(ctx context.Context, userID uint64, date civildate.Date) (Recovery, error) {
	entries, err := s.logs.Day(ctx, userID, date)
	if err != nil {
		return Recovery{}, err
	}
	return s.withLog(ctx, userID, date, RecoveryOf(entries))
}

func (s *Service) withLog(ctx context.Context, userID uint64, date civildate.Date, r Recovery) (Recovery, error) {
	row, err := s.q.GetRecoveryLog(ctx, store.GetRecoveryLogParams{UserID: userID, LogDate: date})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return r, nil
	case err != nil:
		return Recovery{}, fmt.Errorf("postpartum: recovery log: %w", err)
	}
	return r.WithLog(row), nil
}

// SaveRecovery writes the changed fields of a day: the red-flag / visit row (merged with the stored one) and the
// taxonomy v2 slots (with their legacy write-back). stored is the day as read before the input was validated.
func (s *Service) SaveRecovery(ctx context.Context, userID uint64, date civildate.Date, in RecoveryInput, stored Recovery, locale string, now time.Time) (Recovery, error) {
	if in.HasLog() {
		p := in.LogRow(stored)
		p.UserID, p.LogDate, p.Now = userID, date, tehranNow(now)
		if err := s.analysisTx(ctx, userID, func(q *store.Queries) error { return q.UpsertRecoveryLog(ctx, p) }); err != nil {
			return Recovery{}, fmt.Errorf("postpartum: save recovery log: %w", err)
		}
	}
	changes := in.Changes()
	if len(changes) == 0 {
		return s.Recovery(ctx, userID, date)
	}
	day, err := s.logs.SaveDay(ctx, userID, date, changes, locale, now)
	if err != nil {
		return Recovery{}, err
	}
	return s.withLog(ctx, userID, date, RecoveryOf(day))
}

// VisitDays are the days since birth she logged a postpartum visit, oldest first.
func (s *Service) VisitDays(ctx context.Context, userID uint64, birth civildate.Date) ([]civildate.Date, error) {
	days, err := s.q.ListPostpartumVisitDays(ctx, store.ListPostpartumVisitDaysParams{UserID: userID, Since: birth})
	if err != nil {
		return nil, fmt.Errorf("postpartum: visit days: %w", err)
	}
	return days, nil
}

// NoticeText is the title and body of a notice in one language.
type NoticeText struct{ Title, Body string }

// NoticePath is where a postpartum notice opens in the web app.
const NoticePath = "/postpartum"

// EnsureVisitNotices writes the in-app notice of each kind once per birth (T-M9-06): the user's postpartum profile row
// is locked so two app opens at once still write one notice, and a kind that already has its notice is skipped.
// texts holds the notice copy per language code (one entry per active language). It reports how many it wrote.
func (s *Service) EnsureVisitNotices(ctx context.Context, userID uint64, birth civildate.Date, kinds []string,
	texts map[string]NoticeText, now time.Time) (int, error) {
	if len(kinds) == 0 {
		return 0, nil
	}
	title, body := map[string]string{}, map[string]string{}
	for code, t := range texts {
		title[code], body[code] = t.Title, t.Body
	}
	rawTitle, err := json.Marshal(title)
	if err != nil {
		return 0, fmt.Errorf("postpartum: notice title: %w", err)
	}
	rawBody, err := json.Marshal(body)
	if err != nil {
		return 0, fmt.Errorf("postpartum: notice body: %w", err)
	}
	written := 0
	err = s.inTx(ctx, func(q *store.Queries, _ store.DBTX) error {
		if _, err := q.LockPostpartumProfile(ctx, userID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return fmt.Errorf("postpartum: lock profile: %w", err)
		}
		for _, kind := range kinds {
			n, err := q.CountPostpartumVisitNotices(ctx, store.CountPostpartumVisitNoticesParams{
				UserID: userID, Kind: kind, BirthDate: birth.String(),
			})
			if err != nil {
				return fmt.Errorf("postpartum: visit notices: %w", err)
			}
			if n > 0 {
				continue
			}
			data, err := json.Marshal(map[string]any{"event": guide.AlertVisitDue, "kind": kind, "birth_date": birth.String()})
			if err != nil {
				return fmt.Errorf("postpartum: notice data: %w", err)
			}
			if err := q.InsertPostpartumNotice(ctx, store.InsertPostpartumNoticeParams{
				UserID: userID, Title: json.RawMessage(rawTitle), Body: rootdb.NullRawJSON{V: rawBody, Valid: true},
				ActionUrl: sql.NullString{String: NoticePath, Valid: true}, Data: rootdb.NullRawJSON{V: data, Valid: true},
				Now: tehranNow(now),
			}); err != nil {
				return fmt.Errorf("postpartum: visit notice: %w", err)
			}
			written++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return written, nil
}

func checkOf(id uint64, kind string, takenOn civildate.Date, total uint8, selfHarm sql.NullInt16, urgent bool) Check {
	c := Check{ID: id, Kind: kind, TakenOn: takenOn, Total: int(total), Urgent: urgent}
	if selfHarm.Valid {
		v := int(selfHarm.Int16)
		c.SelfHarm = &v
	}
	return c
}

// SaveCheck stores a scored check for today (a second check of the same kind on the same day replaces it) and
// returns it. The answers are stored, never logged.
func (s *Service) SaveCheck(ctx context.Context, userID uint64, r Result, today civildate.Date, now time.Time) (Check, error) {
	answers, err := json.Marshal(r.Answers)
	if err != nil {
		return Check{}, fmt.Errorf("postpartum: encode check: %w", err)
	}
	p := store.UpsertEpdsCheckParams{
		UserID: userID, Kind: r.Kind, TakenOn: today, Answers: answers, Total: uint8(r.Total), //nolint:gosec // G115: ≤ 30
		Urgent: r.Urgent, Now: tehranNow(now),
	}
	if r.SelfHarm != nil {
		p.SelfHarm = sql.NullInt16{Int16: int16(*r.SelfHarm), Valid: true} //nolint:gosec // G115: 0–3
	}
	if err := s.analysisTx(ctx, userID, func(q *store.Queries) error { return q.UpsertEpdsCheck(ctx, p) }); err != nil {
		return Check{}, fmt.Errorf("postpartum: save check: %w", err)
	}
	row, err := s.q.GetEpdsCheckOn(ctx, store.GetEpdsCheckOnParams{UserID: userID, Kind: r.Kind, TakenOn: today})
	if err != nil {
		return Check{}, fmt.Errorf("postpartum: reload check: %w", err)
	}
	return checkOf(row.ID, row.Kind, row.TakenOn, row.Total, row.SelfHarm, row.Urgent), nil
}

// History is the user's checks, newest first (totals only).
func (s *Service) History(ctx context.Context, userID uint64, limit int) ([]Check, error) {
	rows, err := s.q.ListEpdsChecks(ctx, store.ListEpdsChecksParams{UserID: userID, Limit: int32(limit)}) //nolint:gosec // G115: ≤ HistoryLimit
	if err != nil {
		return nil, fmt.Errorf("postpartum: history: %w", err)
	}
	out := make([]Check, 0, len(rows))
	for _, r := range rows {
		out = append(out, checkOf(r.ID, r.Kind, r.TakenOn, r.Total, r.SelfHarm, r.Urgent))
	}
	return out, nil
}

// LastChecks are the latest check of any kind and the latest full check of the birth on birth (nil when
// none): a check taken before birth belongs to an earlier birth and does not drive this one's schedule
// (audit 2026-12 BE05-9).
func (s *Service) LastChecks(ctx context.Context, userID uint64, birth civildate.Date) (last, lastFull *Check, err error) {
	last, lastFull, err = s.lastChecks(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	return checkSince(last, birth), checkSince(lastFull, birth), nil
}

// ChecksSince drops the checks taken before birth (an earlier birth's history).
func ChecksSince(checks []Check, birth civildate.Date) []Check {
	out := checks[:0:0]
	for _, c := range checks {
		if !c.TakenOn.Before(birth) {
			out = append(out, c)
		}
	}
	return out
}

func checkSince(c *Check, birth civildate.Date) *Check {
	if c == nil || c.TakenOn.Before(birth) {
		return nil
	}
	return c
}

func (s *Service) lastChecks(ctx context.Context, userID uint64) (last, lastFull *Check, err error) {
	r, err := s.q.GetLastEpdsCheck(ctx, userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, nil, fmt.Errorf("postpartum: last check: %w", err)
	default:
		c := checkOf(r.ID, r.Kind, r.TakenOn, r.Total, r.SelfHarm, r.Urgent)
		last = &c
	}
	f, err := s.q.GetLastEpdsCheckOfKind(ctx, store.GetLastEpdsCheckOfKindParams{UserID: userID, Kind: KindFull})
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, nil, fmt.Errorf("postpartum: last full check: %w", err)
	default:
		c := checkOf(f.ID, f.Kind, f.TakenOn, f.Total, f.SelfHarm, f.Urgent)
		lastFull = &c
	}
	return last, lastFull, nil
}

// Signals are the facts the postpartum message engine reads for a day.
type Signals struct {
	BirthDate    *civildate.Date
	DeliveryType string
	Recovery     Recovery
	Schedule     *Schedule // nil without a birth date
}

// SignalsOn loads the message engine's facts for userID on date.
func (s *Service) SignalsOn(ctx context.Context, userID uint64, date civildate.Date) (Signals, error) {
	var sig Signals
	p, err := s.q.GetPostpartumProfile(ctx, userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return sig, fmt.Errorf("postpartum: profile: %w", err)
	default:
		b := p.BirthDate
		sig.BirthDate = &b
		sig.DeliveryType = p.DeliveryType.String
		last, lastFull, err := s.LastChecks(ctx, userID, b)
		if err != nil {
			return sig, err
		}
		sch := ScheduleOn(date, b, last, lastFull)
		sig.Schedule = &sch
	}
	rec, err := s.Recovery(ctx, userID, date)
	if err != nil {
		return sig, err
	}
	sig.Recovery = rec
	return sig, nil
}

// AlertInput is the pp.* facts input of userID on day (facts.PostpartumAlertSource through messages.ModuleReads): the
// day's recovery log flags and the check-in due, or the «nothing» input outside postpartum mode (her open pp.* rows
// then resolve).
func (s *Service) AlertInput(ctx context.Context, userID uint64, day civildate.Date) (*facts.PostpartumAlertInput, error) {
	st, err := s.State(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !st.Active() || st.Profile == nil || st.Profile.BirthDate.After(day) {
		return &facts.PostpartumAlertInput{}, nil
	}
	rec, err := s.Recovery(ctx, userID, day)
	if err != nil {
		return nil, err
	}
	last, lastFull, err := s.LastChecks(ctx, userID, st.Profile.BirthDate)
	if err != nil {
		return nil, err
	}
	return AlertInputOf(rec, day, ScheduleOn(day, st.Profile.BirthDate, last, lastFull)), nil
}
