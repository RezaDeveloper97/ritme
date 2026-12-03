package pregnancy

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/pregnancy/store"
)

// startsEpisode reports whether saving pregnancy mode on over p (the profile before the save) starts a new pregnancy
// episode: there was no profile, or it was not in pregnancy mode (cycle, after a loss or a birth). Editing the dating
// of the current pregnancy (onboarding again while pregnant, PUT /pregnancy/profile) is not a new episode.
func startsEpisode(p *store.PregnancyProfile) bool { return p == nil || !p.PregnancyMode }

// archivePreviousEpisode moves the user's week-keyed pregnancy rows (pregnancy_weekly_logs, pregnancy_week_user_state
// — unique per user and week, no pregnancy key) into their *_archive tables and empties the live tables, so a new
// pregnancy never reads or overwrites an earlier one's week (finding BE05-1, user decision: archive). Each archive row
// carries the previous episode's LMP / due date as the profile holds them, so it must run before the new episode's
// profile is saved. q must be the transaction of that save (engineWrite: its revision.Bump also moves analysis_rev).
func archivePreviousEpisode(ctx context.Context, q store.Querier, userID uint64, now time.Time) error {
	at := sql.NullTime{Time: dbNow(now), Valid: true}
	if _, err := q.ArchivePregnancyWeeklyLogs(ctx, store.ArchivePregnancyWeeklyLogsParams{UserID: userID, ArchivedAt: at}); err != nil {
		return fmt.Errorf("pregnancy: archive weekly logs: %w", err)
	}
	if _, err := q.DeletePregnancyWeeklyLogsForArchive(ctx, userID); err != nil {
		return fmt.Errorf("pregnancy: clear weekly logs: %w", err)
	}
	if _, err := q.ArchivePregnancyWeekUserState(ctx, store.ArchivePregnancyWeekUserStateParams{UserID: userID, ArchivedAt: at}); err != nil {
		return fmt.Errorf("pregnancy: archive week state: %w", err)
	}
	if _, err := q.DeletePregnancyWeekUserStateForArchive(ctx, userID); err != nil {
		return fmt.Errorf("pregnancy: clear week state: %w", err)
	}
	// The previous pregnancy's preg.* alerts end with it, whatever ended it (a birth or a deactivation as well as a
	// loss): the next pregnancy's alert centre and badge start empty (finding BE05-5).
	return archivePregnancyAlerts(ctx, q, userID, now)
}

// newEpisodeProfile is the profile a new pregnancy episode is saved over (finding BE05-2): p (nil = none) with every
// per-pregnancy column back at its default — the dating (age source, confidence, LMP, scan, manual entry, the estimated
// dates), the fetal-movement record, the lock and the onboarding flag — so nothing of an earlier pregnancy dates,
// compares against or blocks the new one. The person's history (miscarriage / high-risk history, pre-existing
// conditions, blood type and Rh) stays. The copy is only the base of saveProfile; p is not changed.
func newEpisodeProfile(p *store.PregnancyProfile) *store.PregnancyProfile {
	if p == nil {
		return nil
	}
	n := *p
	n.IsLocked = false
	n.AgeSource, n.ConfidenceLevel = sql.NullString{}, sql.NullString{}
	n.UncertaintyDays = defaultUncertaintyDays
	n.LmpDate, n.UltrasoundDate, n.ManualEntryDate = civildate.NullDate{}, civildate.NullDate{}, civildate.NullDate{}
	n.UltrasoundWeeks, n.UltrasoundDays = sql.NullInt32{}, sql.NullInt32{}
	n.ManualWeeks, n.ManualDays = sql.NullInt32{}, sql.NullInt32{}
	n.EstimatedDueDate, n.EstimatedConceptionDate = civildate.NullDate{}, civildate.NullDate{}
	n.FetalMovementFelt, n.FirstFetalMovementDate = false, civildate.NullDate{}
	n.OnboardingCompleted, n.OnboardingCompletedAt = false, sql.NullTime{}
	return &n
}
