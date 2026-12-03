package emergency

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ritme/backend-go/internal/platform/civildate"
	pregstore "github.com/ritme/backend-go/internal/pregnancy/store"
)

// BE05-13: the emergency card shows the same week as Today (clamped to 42), not Laravel's 40 cap.
func TestPregnancyWeek(t *testing.T) {
	lmp := func(date string) *pregstore.PregnancyProfile {
		return &pregstore.PregnancyProfile{PregnancyMode: true, AgeSource: sql.NullString{String: "lmp", Valid: true},
			LmpDate: civildate.NullDate{Date: civildate.MustParse(date), Valid: true}}
	}
	// 2026-01-01 + 41w2d = 2026-10-17 → week 42.
	assert.Equal(t, 42, pregnancyWeek(lmp("2026-01-01"), civildate.MustParse("2026-10-17"), "fa"))
	// Far overdue still clamps at 42.
	assert.Equal(t, 42, pregnancyWeek(lmp("2025-10-01"), civildate.MustParse("2026-10-17"), "fa"))
	// Ordinary week unchanged: 12w0d → week 13.
	assert.Equal(t, 13, pregnancyWeek(lmp("2026-07-01"), civildate.MustParse("2026-09-23"), "fa"))
	// Undated profile → week 1, as before.
	assert.Equal(t, 1, pregnancyWeek(&pregstore.PregnancyProfile{PregnancyMode: true}, civildate.MustParse("2026-09-23"), "fa"))
}
