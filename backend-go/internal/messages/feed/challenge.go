package feed

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"time"

	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// The daily_challenge slot carries «پیشنهاد امروز» (today's suggestion, D-219): the one picker of internal/challenges
// (challenges.Pick over the active suggestions and the user's mode, phase, PMS window and today's symptoms), the same
// pick as the home section, so web, Android and the feed agree. Multi-day challenges, their runs and the challenge_id
// promotion are gone (D-219).
//
// The slot is product-kind: the suggestion is withheld for rules.PostSafetyBlock after a safety message was shown and
// while the engine needs the user's input (SPEC §5.4.1) — the slot stays empty then.

// SlotDailyChallenge is the slot name.
const SlotDailyChallenge = "daily_challenge"

// ChallengeBlocked reports whether the slot is blocked: a safety message shown less than PostSafetyBlock ago, or the
// engine needs the user's input.
func ChallengeBlocked(h *rules.UserHistory, f rules.Facts, now time.Time) bool {
	if v, _ := f["requires_user_input"].(bool); v {
		return true
	}
	return h != nil && !h.LastSafetyShown.IsZero() && now.Sub(h.LastSafetyShown) < rules.PostSafetyBlock
}

// ChallengeCard is the slot's suggestion as the feed renders it (pool data only, no query).
type ChallengeCard struct {
	ID          uint64
	Title       json.RawMessage // translatable
	Description json.RawMessage // translatable or nil
	Category    string
}

// ChallengeSource is the suggestion picker the slot reads (challenges.Service). Every call is answered from the
// process pool snapshot and the facts it is given: no query on a warm feed.
type ChallengeSource interface {
	// NeedFacts are the facts the active suggestions' conditions read.
	NeedFacts(ctx context.Context) ([]string, error)
	// FeedPick is the user's suggestion for today decided on f (ok = false: none matches).
	FeedPick(ctx context.Context, userID uint64, today civildate.Date, f rules.Facts) (ChallengeCard, bool, error)
}

var installedChallenges atomic.Pointer[challengeBox]

type challengeBox struct{ src ChallengeSource }

// InstallChallenges is the challenges catalogue every feed service reads (the route mount wires it once, as
// InstallInbox); nil uninstalls.
func InstallChallenges(src ChallengeSource) {
	if src == nil {
		installedChallenges.Store(nil)
		return
	}
	installedChallenges.Store(&challengeBox{src: src})
}

func challengeSource() ChallengeSource {
	if b := installedChallenges.Load(); b != nil {
		return b.src
	}
	return nil
}

// ChallengeResult is the slot's suggestion of a built feed (nil Card = none).
type ChallengeResult struct {
	Card *ChallengeCard
}

// challengeOn reports whether the request gets the suggestion: the slot requested, a picker installed and the request
// opted in (req.DailySuggestion).
func challengeOn(req Request) (ChallengeSource, bool) {
	src := challengeSource()
	return src, src != nil && req.DailySuggestion && slices.Contains(req.Slots, SlotDailyChallenge)
}

// challengeNeed are the facts the suggestion conditions read (empty when the pick is off).
func challengeNeed(ctx context.Context, req Request) []string {
	src, on := challengeOn(req)
	if !on {
		return nil
	}
	need, err := src.NeedFacts(ctx)
	if err != nil {
		return nil
	}
	return need
}

// pickChallenge picks the request's suggestion (nil result: not computed for this request).
func (s *Service) pickChallenge(ctx context.Context, req Request, f rules.Facts, h *rules.UserHistory) (*ChallengeResult, error) {
	src, on := challengeOn(req)
	if !on {
		return nil, nil
	}
	res := &ChallengeResult{}
	if ChallengeBlocked(h, f, req.Now) {
		return res, nil
	}
	card, ok, err := src.FeedPick(ctx, req.UserID, civildate.FromTime(req.Now), f)
	if err != nil || !ok {
		return res, err
	}
	res.Card = &card
	return res, nil
}
