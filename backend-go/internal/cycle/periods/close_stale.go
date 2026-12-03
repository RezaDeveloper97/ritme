package periods

import (
	"context"
	"fmt"
	"time"

	"github.com/ritme/backend-go/internal/cycle/engine"
	"github.com/ritme/backend-go/internal/cycle/engineparams"
	"github.com/ritme/backend-go/internal/cycle/inputs"
	"github.com/ritme/backend-go/internal/cycle/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// CloseStaleOpen closes the forgotten open periods behind a newly written start (BE03-1, user decision 2026-12-03:
// "when a new period is recorded, close the previous open period based on duration"). Every non-estimated period of
// userID with no end that started before newStart — other than the written row keepID — gets
//
//	end = min(next start − 1 day, its start + effective_period_length − 1 day)
//
// where "next start" is the start of the next non-estimated period after it (newStart itself unless another period
// lies in between), and effective_period_length is the v6 engine's (engine.State.PeriodLength: a manual declared
// length, else the median of the last valid closed lengths, else the declared length, else the default), so the
// closed row ends where the engine already assumed it ended. bleeding_length and data_quality_flags follow, as
// End writes them. Without this the engine (prepare.go, E-02) keeps the older open period and drops the newer start.
//
// q must run on the caller's transaction after LockUser, after the new start was written and before
// RecomputeCycleLengths. Shared with the bleeding-log bridge (internal/healthlog).
func CloseStaleOpen(ctx context.Context, q *store.Queries, userID, keepID uint64, newStart civildate.Date, now time.Time) error {
	rows, err := q.ListPeriodsOldestFirst(ctx, userID)
	if err != nil {
		return fmt.Errorf("periods: close stale: %w", err)
	}
	logged := rows[:0:0]
	for _, r := range rows {
		if !r.IsEstimated {
			logged = append(logged, r)
		}
	}
	type stale struct {
		row  store.CycleHistory
		next civildate.Date
	}
	var todo []stale
	for i, r := range logged {
		if r.ID == keepID || r.PeriodEndDate.Valid || !r.PeriodStartDate.Before(newStart) {
			continue
		}
		next := newStart // rows are sorted by start and starts are unique per user: the next row is the next start
		if i+1 < len(logged) && logged[i+1].PeriodStartDate.Before(next) {
			next = logged[i+1].PeriodStartDate
		}
		todo = append(todo, stale{row: r, next: next})
	}
	if len(todo) == 0 {
		return nil
	}

	periodLen, err := effectivePeriodLength(ctx, q, userID, now)
	if err != nil {
		return err
	}
	for _, s := range todo {
		start := s.row.PeriodStartDate
		end := start.AddDays(max(1, periodLen) - 1)
		if capDay := s.next.AddDays(-1); capDay.Before(end) {
			end = capDay
		}
		if end.Before(start) { // a same-day next start cannot exist (unique start per user); kept as a guard
			end = start
		}
		bleeding := start.DiffDays(end) + 1
		next := s.row
		next.PeriodEndDate = civildate.NullDate{Date: end, Valid: true}
		next.BleedingLength = nullInt(&bleeding)
		next.DataQualityFlags = flagsJSON(QualityFlags(intPtr(s.row.CycleLength), &bleeding))
		if _, err := saveDirty(ctx, q, s.row, next, now); err != nil {
			return err
		}
	}
	return nil
}

// effectivePeriodLength is the v6 engine's effective_period_length of userID on the transaction's view of the data.
func effectivePeriodLength(ctx context.Context, q *store.Queries, userID uint64, now time.Time) (int, error) {
	today := civildate.InTehran(now)
	in, err := inputs.Load(ctx, q, userID, today)
	if err != nil {
		return 0, fmt.Errorf("periods: close stale: %w", err)
	}
	n, _ := engine.Prepare(in, engineparams.For(today)).PeriodLength()
	return n, nil
}
