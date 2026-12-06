package periods

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ritme/backend-go/internal/cycle/engine"
	"github.com/ritme/backend-go/internal/cycle/store"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/platform/civildate"
	profilestore "github.com/ritme/backend-go/internal/profile/store"
)

// DeclareOnboarding writes the last period the user declared on the onboarding cycle step as her own logged period
// (user decision 2026-12-06, revises DECISIONS.md I-01 / deviations D-123 for the onboarding step): she said when it
// started and how long it lasts, so the calendar shows it as logged, not as a prediction.
//
//   - start valid: a confirmed user_logged row start..start+periodLen−1, as the period button's POST /cycle/period
//     writes it (storeRange). An end after today leaves the row open: the period is still running and the end prompt
//     closes it. periodLen ≤ 0 is the engine's default length. A range that overlaps another logged period writes
//     nothing (the logged data wins).
//   - start null («دقیق یادم نیست»): no period.
//   - previous valid: the row onboarding wrote for an earlier answer (start = previous, source user_logged) is
//     deleted first when the answer changed. The caller passes it only while onboarding is not complete, so it never
//     removes a period logged after onboarding.
//
// The declared-anchor column (user_profiles.onboarding_last_period_start) is cleared: the period row is the anchor,
// and deleting it later from the calendar must not bring back an assumed range. The profile LMP is re-anchored on the
// latest period (Reanchor). tx is the caller's transaction, which already holds the per-user lock (D-131) and bumps
// the engine revision.
func DeclareOnboarding(ctx context.Context, tx *sql.Tx, userID uint64, start, previous civildate.NullDate,
	periodLen int, now time.Time,
) error {
	if err := LockUser(ctx, tx, userID); err != nil { // a no-op re-take of the caller's lock
		return err
	}
	q, pq := store.New(tx), profilestore.New(tx)

	if previous.Valid && (!start.Valid || previous.Date != start.Date) {
		old, err := optional(q.GetPeriodByStart(ctx, store.GetPeriodByStartParams{UserID: userID, PeriodStartDate: previous.Date}))
		if err != nil {
			return err
		}
		if old != nil && old.Source == string(enums.DataSourceUserLogged) {
			if err := q.DeletePeriod(ctx, old.ID); err != nil {
				return fmt.Errorf("periods: delete onboarding period: %w", err)
			}
		}
	}

	if err := pq.SetOnboardingLastPeriodStart(ctx, profilestore.SetOnboardingLastPeriodStartParams{
		UserID: userID, OnboardingLastPeriodStart: civildate.NullDate{}, Now: dbTime(now),
	}); err != nil {
		return fmt.Errorf("periods: clear declared last period: %w", err)
	}

	if start.Valid {
		if periodLen <= 0 {
			periodLen = engine.DefaultParams().DefaultPeriodLength
		}
		var end *civildate.Date
		if e := start.Date.AddDays(periodLen - 1); !e.After(civildate.InTehran(now)) {
			end = &e
		}
		var st started
		_, err := storeRange(ctx, q, pq, userID, start.Date, end, now, &st)
		var refusal *Refusal
		if err == nil || (errors.As(err, &refusal) && refusal.Kind == refuseRangeOverlap) {
			return reanchorAll(ctx, q, pq, userID, now)
		}
		return err
	}
	return reanchorAll(ctx, q, pq, userID, now)
}

// reanchorAll is the tail of a delete: cycle lengths recomputed and the profile LMP on the latest period.
func reanchorAll(ctx context.Context, q *store.Queries, pq *profilestore.Queries, userID uint64, now time.Time) error {
	if err := RecomputeCycleLengths(ctx, q, userID, now); err != nil {
		return err
	}
	return Reanchor(ctx, q, pq, userID, now)
}
