package feed

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

func TestChallengeBlocked(t *testing.T) {
	now := time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC)
	assert.False(t, ChallengeBlocked(nil, rules.Facts{}, now))
	assert.True(t, ChallengeBlocked(&rules.UserHistory{LastSafetyShown: now.Add(-23 * time.Hour)}, nil, now))
	assert.False(t, ChallengeBlocked(&rules.UserHistory{LastSafetyShown: now.Add(-24 * time.Hour)}, nil, now))
	assert.True(t, ChallengeBlocked(nil, rules.Facts{"requires_user_input": true}, now))
}

type fakeSource struct {
	facts rules.Facts
	day   civildate.Date
}

func (f *fakeSource) NeedFacts(context.Context) ([]string, error) {
	return []string{"symptoms_today"}, nil
}
func (f *fakeSource) FeedPick(_ context.Context, userID uint64, today civildate.Date, fs rules.Facts) (ChallengeCard, bool, error) {
	f.facts, f.day = fs, today
	return ChallengeCard{ID: userID + 4, Title: json.RawMessage(`{"fa":"کشش","en":"Stretch"}`), Category: "exercise"}, true, nil
}

// D-219: the slot carries the one picker's suggestion, decided on the feed's facts.
func TestFeed_SuggestionWiring(t *testing.T) {
	src := &fakeSource{}
	InstallChallenges(src)
	t.Cleanup(func() { InstallChallenges(nil) })
	req := Request{UserID: 1, Slots: []string{SlotDailyChallenge}, Locale: "en", Now: time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC),
		DailySuggestion: true}
	f := rules.Facts{"symptoms_today": []string{"cramps"}}

	assert.Equal(t, []string{"symptoms_today"}, challengeNeed(context.Background(), req))
	res, err := (&Service{}).pickChallenge(context.Background(), req, f, &rules.UserHistory{})
	require.NoError(t, err)
	assert.Equal(t, f, src.facts, "decided on the feed's facts")
	assert.Equal(t, civildate.MustParse("2026-10-06"), src.day)
	b, err := (&Result{Challenge: res}).JSON("en").MarshalJSON()
	require.NoError(t, err)
	assert.Contains(t, string(b), `"daily_challenge":{"id":5,"title":"Stretch","description":null,"category":"exercise"}`)

	// blocked after a safety message: the key is present and null
	res, err = (&Service{}).pickChallenge(context.Background(), req, f, &rules.UserHistory{LastSafetyShown: req.Now.Add(-time.Hour)})
	require.NoError(t, err)
	b, _ = (&Result{Challenge: res}).JSON("en").MarshalJSON()
	assert.Contains(t, string(b), `"daily_challenge":null`)

	// off: slot not requested, or the request did not opt in (v1) → no key at all
	for _, r := range []Request{{Slots: []string{"smart_tip"}, DailySuggestion: true}, {Slots: req.Slots}} {
		res, err = (&Service{}).pickChallenge(context.Background(), r, f, nil)
		require.NoError(t, err)
		assert.Nil(t, res)
		assert.Nil(t, challengeNeed(context.Background(), r))
		b, _ = (&Result{Challenge: res}).JSON("en").MarshalJSON()
		assert.NotContains(t, string(b), "daily_challenge")
	}
}
