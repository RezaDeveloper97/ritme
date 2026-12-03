package messages

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
)

type segsAt struct{ at time.Time }

func (s *segsAt) UserSegments(_ context.Context, _ uint64, now time.Time) ([]string, error) {
	s.at = now
	return []string{"s1"}, nil
}

// BE02-18: without a request time (WithNow) the source reads the request clock, never the wall clock: segment
// membership and the pregnancy-alert moment follow a fixed or simulated time.
func TestStoreSource_ClockFallback(t *testing.T) {
	at := time.Date(2025, 3, 4, 10, 30, 0, 0, civildate.Tehran) // far from the wall clock
	day := civildate.InTehran(at)
	segs := &segsAt{}
	src := NewStoreSource(nil, nil, 7, day).WithSegments(segs).WithClock(clock.At(at))
	_, err := src.Segments(context.Background())
	require.NoError(t, err)
	assert.True(t, segs.at.Equal(at), segs.at.String())
	assert.True(t, src.alertNow().Equal(at), "the clock's now falls on the source's today")

	other := NewStoreSource(nil, nil, 7, day.AddDays(-1)).WithClock(clock.At(at))
	assert.True(t, other.alertNow().Equal(day.AddDays(-1).TehranMidnight()), "another day: its start")

	// WithNow still wins over the clock.
	now := at.Add(-time.Hour)
	src = NewStoreSource(nil, nil, 7, day).WithSegments(segs).WithClock(clock.At(at)).WithNow(now)
	_, err = src.Segments(context.Background())
	require.NoError(t, err)
	assert.True(t, segs.at.Equal(now))
}
