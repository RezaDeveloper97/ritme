package companionhome

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/family/projections"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

func forecastMap(t *testing.T, periodShared, fertileShared bool, p projections.PeriodForecast, f projections.FertileForecast) map[string]any {
	t.Helper()
	raw, err := json.Marshal(ForecastJSON(civildate.MustParse("2026-12-04"), periodShared, fertileShared, p, f))
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func TestForecastJSON_NextDaysBehindEachConsent(t *testing.T) {
	p := projections.PeriodForecast{Days: []string{"2026-12-20", "2026-12-21"}}
	f := projections.FertileForecast{FertileDays: []string{"2026-12-04", "2026-12-05", "2026-12-06"},
		OvulationDays: []string{"2026-12-06"}}

	got := forecastMap(t, true, true, p, f)
	assert.Equal(t, map[string]any{"date": "2026-12-20", "in_days": float64(16)}, got["next_period"])
	assert.Equal(t, false, got["in_period"])
	assert.Equal(t, map[string]any{"date": "2026-12-06", "in_days": float64(2)}, got["next_ovulation"])
	assert.Equal(t, true, got["fertile_now"])

	periodOnly := forecastMap(t, true, false, p, f)
	assert.Nil(t, periodOnly["next_ovulation"], "fertile days need their own consent")
	assert.Nil(t, periodOnly["fertile_now"])

	fertileOnly := forecastMap(t, false, true, p, f)
	assert.Nil(t, fertileOnly["next_period"], "period days need their own consent")
	assert.Nil(t, fertileOnly["in_period"])
}

func TestForecastJSON_InPeriodAndLate(t *testing.T) {
	got := forecastMap(t, true, true, projections.PeriodForecast{Days: []string{"2026-12-04", "2026-12-05"}},
		projections.FertileForecast{})
	assert.Equal(t, true, got["in_period"])
	assert.Equal(t, map[string]any{"date": "2026-12-04", "in_days": float64(0)}, got["next_period"])

	late := forecastMap(t, true, true, projections.PeriodForecast{Days: []string{}}, projections.FertileForecast{})
	assert.Nil(t, late["next_period"], "nothing predicted while she is late")
	assert.Nil(t, late["next_ovulation"])
	assert.Equal(t, false, late["in_period"])
}
