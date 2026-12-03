package v2

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/clinicalconfig"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// The cycle-length correction moves only the due date (and what derives from it: DaysLeft, BirthRange); the week,
// trimester, start and week ranges stay those of the uncorrected Resolve. That is why the week-only consumers
// (messages facts, vitals, emergency card, calendar, alerts) may keep Resolve, and why every consumer that shows a
// due date must use ResolveFor / pregnancy.ResolveDating.
func TestResolveFor_CorrectionMovesOnlyTheDueDate(t *testing.T) {
	clinicalconfig.SetVersions([]clinicalconfig.Version{{Key: clinicalconfig.KeyPregnancyEDDCycleCorrect, Version: 2,
		Value: clinicalconfig.Value{"enabled": 1}, EffectiveFrom: civildate.MustParse("2025-12-01")}})
	t.Cleanup(clinicalconfig.Reset)
	p, today := lmpProfile("2026-07-01"), civildate.MustParse("2026-09-23")
	plain, ok := Resolve(p, today)
	require.True(t, ok)
	fixed, ok, err := ResolveFor(context.Background(), p, today, func(context.Context, uint64) (int, error) { return 35, nil })
	require.NoError(t, err)
	require.True(t, ok)

	assert.Equal(t, "2027-04-07", plain.Due.String())
	assert.Equal(t, "2027-04-14", fixed.Due.String())
	assert.Equal(t, plain.DaysLeft()+7, fixed.DaysLeft())
	assert.Equal(t, plain.Start(), fixed.Start())
	assert.Equal(t, plain.CurrentWeek(), fixed.CurrentWeek())
	assert.Equal(t, plain.Trimester(), fixed.Trimester())
	pf, pt := plain.WeekRange(20)
	ff, ft := fixed.WeekRange(20)
	assert.Equal(t, []civildate.Date{pf, pt}, []civildate.Date{ff, ft})
}
