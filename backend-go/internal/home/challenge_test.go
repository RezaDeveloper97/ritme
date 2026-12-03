package home

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/challenges"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

type fakeSuggestions struct {
	s  challenges.Suggestion
	ok bool
}

func (f fakeSuggestions) TodayWith(context.Context, uint64, civildate.Date, rules.Facts) (challenges.Suggestion, bool, error) {
	return f.s, f.ok, nil
}

// D-219: the section data keeps the keys the clients parse; the range is null and the tick is client-side.
func TestSuggestionPayload(t *testing.T) {
	ctx, day, date := context.Background(), 3, civildate.MustParse("2026-10-06")
	p, err := SuggestionPayload(ctx, nil, 1, date, "en", "fa", &day, nil)
	require.NoError(t, err)
	assert.Nil(t, p, "no picker: no section")
	p, err = SuggestionPayload(ctx, fakeSuggestions{}, 1, date, "en", "fa", &day, nil)
	require.NoError(t, err)
	assert.Nil(t, p, "nothing matches: no section")

	s := challenges.Suggestion{ID: 9, Title: json.RawMessage(`{"fa":"کیف وسایلت رو آماده کن","en":"Pack your bag"}`),
		Category: sql.NullString{String: "tracking", Valid: true}}
	p, err = SuggestionPayload(ctx, fakeSuggestions{s: s, ok: true}, 1, date, "en", "fa", &day, nil)
	require.NoError(t, err)
	b, err := p.MarshalJSON()
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":9,"title":"Pack your bag","description":null,"category":"tracking","cycle_day":3,
		"cycle_day_from":null,"cycle_day_to":null,"is_completed":false}`, string(b))
}
