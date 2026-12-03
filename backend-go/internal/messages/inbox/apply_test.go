package inbox

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/messages/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

type insertResult struct{ id, n int64 }

func (r insertResult) LastInsertId() (int64, error) { return r.id, nil }
func (r insertResult) RowsAffected() (int64, error) { return r.n, nil }

// applyQ is the slice of the store apply and Ack touch; anything else panics (nil embedded interface).
type applyQ struct {
	store.Querier
	inserts []insertResult
	row     store.GetUserInboxItemRow
	ackRows int64
}

func (q *applyQ) InsertInboxItem(context.Context, store.InsertInboxItemParams) (sql.Result, error) {
	r := q.inserts[0]
	q.inserts = q.inserts[1:]
	return r, nil
}

func (q *applyQ) GetUserInboxItem(context.Context, store.GetUserInboxItemParams) (store.GetUserInboxItemRow, error) {
	return q.row, nil
}

func (q *applyQ) AckInboxItem(context.Context, store.AckInboxItemParams) (int64, error) {
	return q.ackRows, nil
}

var applyNow = time.Date(2026, 10, 31, 10, 0, 0, 0, civildate.Tehran)

// A row the evaluation inserts carries its new id in the open list (feed alert_id, BE02-5); a row a concurrent request
// opened first (INSERT IGNORE: no row affected) keeps no id.
func TestApply_InsertedRowGetsID(t *testing.T) {
	a, b := bpRule(1, rules.LevelFollowSoon, rules.KindSafety), bpRule(2, rules.LevelWorthFollowUp, rules.KindClinical)
	f := rules.Facts{"bp_sys": 150.0}
	p := Diff([]rules.Choice{{Rule: a}, {Rule: b}}, nil, map[uint64]*rules.Rule{1: a, 2: b}, f, diffNow)
	require.Len(t, p.Inserts, 2)
	q := &applyQ{inserts: []insertResult{{id: 42, n: 1}, {id: 0, n: 0}}}
	require.NoError(t, New(q, nil, nil).apply(context.Background(), 7, &p, applyNow))
	ids := map[uint64]uint64{}
	for _, o := range p.Open {
		ids[o.Rule.ID] = o.ID
	}
	assert.Equal(t, map[uint64]uint64{1: 42, 2: 0}, ids)
}

// An ack whose write hit no row because the row closed after the read answers alert_closed, not 200 (BE02-6).
func TestAck_ClosedBetweenReadAndWrite(t *testing.T) {
	q := &applyQ{row: store.GetUserInboxItemRow{ID: 5, UserID: 7, Level: rules.LevelWorthFollowUp, State: StateActive}}
	s := New(q, nil, nil)

	q.ackRows = 1 // the normal path
	_, err := s.Ack(context.Background(), 7, 5, applyNow)
	require.NoError(t, err)

	q.ackRows = 0 // the row was resolved between get and update; the re-read sees it closed
	calls := 0
	s.q = &resolvingQ{applyQ: q, calls: &calls}
	r, err := s.Ack(context.Background(), 7, 5, applyNow)
	require.ErrorIs(t, err, ErrClosed)
	assert.Equal(t, StateResolved, r.State)
}

// resolvingQ answers the first read with the open row and every later read with it resolved.
type resolvingQ struct {
	*applyQ
	calls *int
}

func (q *resolvingQ) GetUserInboxItem(ctx context.Context, p store.GetUserInboxItemParams) (store.GetUserInboxItemRow, error) {
	*q.calls++
	r, _ := q.applyQ.GetUserInboxItem(ctx, p)
	if *q.calls > 1 {
		r.State = StateResolved
	}
	return r, nil
}
