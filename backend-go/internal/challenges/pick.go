package challenges

import (
	"database/sql"
	"encoding/json"
	"hash/crc32"
	"strconv"

	"github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/challenges/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// Suggestion is one active suggestion of the pool.
type Suggestion struct {
	ID          uint64
	Title       json.RawMessage // translatable
	Description db.NullRawJSON  // translatable
	Category    sql.NullString
	Conditions  Conditions
}

func suggestionOf(r store.ListActiveSuggestionsRow) Suggestion {
	return Suggestion{ID: r.ID, Title: r.Title, Description: r.Description, Category: r.Category,
		Conditions: ParseConditions(r.Conditions)}
}

// Seed is crc32("{user_id}:{Y-m-d}"), the day seed of the pick (the same seed as Laravel's DailyChallengeService):
// stable for the day, rotating across days.
func Seed(userID uint64, day civildate.Date) uint32 {
	return crc32.ChecksumIEEE([]byte(strconv.FormatUint(userID, 10) + ":" + day.String()))
}

// Pick is the day's suggestion: the pool (active, in admin sort_order, id) narrowed to the suggestions whose
// conditions hold for the user, then to the most specific tier that has a match (the number of non-empty condition
// lists: a symptom- or phase-fitted suggestion beats a general one), then Seed % n inside the tier. ok = false when
// nothing matches.
func Pick(pool []Suggestion, u User, userID uint64, day civildate.Date) (Suggestion, bool) {
	best := -1
	var tier []Suggestion
	for _, s := range pool {
		if !s.Conditions.Matches(u) {
			continue
		}
		switch n := s.Conditions.Specificity(); {
		case n > best:
			best, tier = n, []Suggestion{s}
		case n == best:
			tier = append(tier, s)
		}
	}
	if len(tier) == 0 {
		return Suggestion{}, false
	}
	return tier[int(Seed(userID, day)%uint32(len(tier)))], true //nolint:gosec // G115: len > 0, small
}
