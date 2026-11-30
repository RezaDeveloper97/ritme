package broadcasts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/admin/content/form"
	"github.com/ritme/backend-go/internal/admin/segments"
	"github.com/ritme/backend-go/internal/admin/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/queue"
)

// JobBroadcast fans one broadcast out into inbox rows.
const JobBroadcast = "admin.broadcast"

// chunkUsers is how many user ids one transaction covers: small enough that the insert never holds its locks for
// long, large enough that «همه کاربران» is a few hundred statements, not one per user.
const chunkUsers = 1000

// BroadcastID is the broadcast the payload names.
func (p jobPayload) BroadcastID() uint64 { return p.ID }

type jobPayload struct {
	ID uint64 `json:"id"`
}

// Fanout runs the job.
type Fanout struct {
	db     *sql.DB
	logger *slog.Logger
	chunk  int32
}

// WithChunk sets how many user ids one transaction covers (tests).
func (f *Fanout) WithChunk(n int32) *Fanout { f.chunk = n; return f }

// NewFanout wires the job over db.
func NewFanout(db *sql.DB, logger *slog.Logger) *Fanout {
	if logger == nil {
		logger = slog.Default()
	}
	return &Fanout{db: db, logger: logger, chunk: chunkUsers}
}

// RegisterJobs puts the fan-out on q; now is the Tehran clock. A try that fails is retried from the stored cursor.
func (f *Fanout) RegisterJobs(q *queue.Queue, now func() time.Time) {
	q.Register(queue.Job{
		Type: JobBroadcast, Priority: queue.Low, MaxTries: 6,
		Backoff: []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute},
		Timeout: 30 * time.Minute,
		OnFailed: func(ctx context.Context, payload []byte, err error) {
			var p jobPayload
			if json.Unmarshal(payload, &p) != nil || p.ID == 0 {
				return
			}
			f.logger.ErrorContext(ctx, "broadcast: gave up", slog.Uint64("broadcast", p.ID), slog.String("error", err.Error()))
			if ferr := store.New(f.db).FinishAdminBroadcast(ctx, store.FinishAdminBroadcastParams{
				Status: StatusFailed, Now: dbTime(now()), ID: p.ID}); ferr != nil {
				f.logger.ErrorContext(ctx, "broadcast: mark failed", slog.Uint64("broadcast", p.ID), slog.String("error", ferr.Error()))
			}
		},
	}, func(ctx context.Context, payload []byte) error {
		var p jobPayload
		_ = json.Unmarshal(payload, &p)
		if p.ID == 0 {
			return nil // a payload nobody can run: retrying cannot fix it
		}
		return f.Run(ctx, p.ID, now())
	})
}

func dbTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t.In(civildate.Tehran).Truncate(time.Second), Valid: true}
}

// Run writes the inbox rows of broadcast id, one chunk of users per transaction, until every user is covered. Each
// chunk's rows and the cursor commit together and the row is locked meanwhile, so a retry, a restart or a second
// worker continues where the last commit stopped and no user gets the notice twice. A broadcast that is already
// sent or failed (or gone) is left alone.
func (f *Fanout) Run(ctx context.Context, id uint64, now time.Time) error {
	for {
		done, err := f.step(ctx, id, now)
		if err != nil {
			return fmt.Errorf("broadcasts: fan out %d: %w", id, err)
		}
		if done {
			return nil
		}
	}
}

func (f *Fanout) step(ctx context.Context, id uint64, now time.Time) (done bool, err error) {
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	q := store.New(tx)
	b, err := q.LockAdminBroadcast(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if b.Status == StatusSent || b.Status == StatusFailed {
		return true, nil
	}
	var m meta
	if err := json.Unmarshal(b.AudienceMeta, &m); err != nil {
		return false, fmt.Errorf("audience meta: %w", err)
	}
	stamp := dbTime(now)
	data := db.NullRawJSON{V: form.JSON(map[string]any{"broadcast_id": b.ID}), Valid: true}
	finish := func() (bool, error) {
		if err := q.FinishAdminBroadcast(ctx, store.FinishAdminBroadcastParams{Status: StatusSent, Now: stamp, ID: b.ID}); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}

	if b.Audience == AudienceMobiles {
		var n int64
		if len(m.UserIDs) > 0 {
			if n, err = q.InsertBroadcastNoticesForUsers(ctx, store.InsertBroadcastNoticesForUsersParams{
				Title: b.Title, Body: b.Body, ActionUrl: b.ActionUrl, Data: data, Now: stamp, UserIds: m.UserIDs,
			}); err != nil {
				return false, err
			}
		}
		if err := q.AdvanceAdminBroadcast(ctx, store.AdvanceAdminBroadcastParams{
			CursorUserID: b.CursorUserID, Added: uint32(n), Now: stamp, ID: b.ID, //nolint:gosec // G115: ≤ MaxMobiles
		}); err != nil {
			return false, err
		}
		return finish()
	}

	bound, err := q.NextBroadcastBound(ctx, store.NextBroadcastBoundParams{AfterID: b.CursorUserID, Limit: f.chunk})
	if err != nil {
		return false, err
	}
	if bound <= 0 {
		return finish()
	}
	var filters segments.Filters
	for k, v := range m.Filters {
		if !filters.Set(k, v) {
			return false, fmt.Errorf("unknown filter %q", k)
		}
	}
	// The filters' relative dates («۷ روز اخیر») are read at the moment the broadcast was created, so every chunk
	// and every retry selects the same audience.
	at := now
	if b.CreatedAt.Valid {
		at = b.CreatedAt.Time
	}
	p := filters.CountParams(at)
	n, err := q.InsertBroadcastNotices(ctx, store.InsertBroadcastNoticesParams{
		Title: b.Title, Body: b.Body, ActionUrl: b.ActionUrl, Data: data, Now: stamp,
		AfterID: b.CursorUserID, UptoID: uint64(bound),
		CreatedFrom: p.CreatedFrom, CreatedTo: p.CreatedTo, Plan: p.Plan, Churn: p.Churn, Mode: p.Mode,
		DataQuality: p.DataQuality, MainWarning: p.MainWarning, ActiveSince: p.ActiveSince, InactiveBefore: p.InactiveBefore,
	})
	if err != nil {
		return false, err
	}
	if err := q.AdvanceAdminBroadcast(ctx, store.AdvanceAdminBroadcastParams{
		CursorUserID: uint64(bound), Added: uint32(n), Now: stamp, ID: b.ID, //nolint:gosec // G115: ≤ chunkUsers
	}); err != nil {
		return false, err
	}
	return false, tx.Commit()
}
