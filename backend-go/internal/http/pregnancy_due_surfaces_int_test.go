package http

import (
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/clinicalconfig"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// BE05-6 follow-up: with pregnancy.edd.cycle_correction on and a 35-day cycle, the surfaces outside the pregnancy
// screens that show a due date — the pregnancy analysis report and the v2 day-log report — show the corrected one,
// the same as /pregnancy/status (they used the uncorrected v2.Resolve).
func TestPregnancyDueDate_CycleCorrectionOnEverySurface(t *testing.T) {
	e := newCompanionEnv(t)
	clinicalconfig.SetVersions([]clinicalconfig.Version{{Key: clinicalconfig.KeyPregnancyEDDCycleCorrect, Version: 2,
		Value: clinicalconfig.Value{"enabled": 1}, EffectiveFrom: civildate.MustParse("2025-12-01")}})
	t.Cleanup(clinicalconfig.Reset)
	sara := e.pregnantUser("Sara", "09120007351", 35)
	const lmp, want = "2026-07-01", "2027-04-14" // 2026-07-01 + 280 = 2027-04-07, + (35 − 28)

	r := e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", sara, map[string]any{"age_source": "lmp", "lmp_date": lmp})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	st := e.do(fiber.MethodGet, "/api/v1/pregnancy/status", sara, nil)
	require.Equal(t, fiber.StatusOK, st.Status, st.Raw)
	due, _ := st.data()["estimated_due_date"].(map[string]any)
	require.Equal(t, want, due["date"], "/pregnancy/status")

	r = e.do(fiber.MethodGet, "/api/v1/analysis/pregnancy", sara, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	preg, _ := r.data()["pregnancy"].(map[string]any)
	assert.Equal(t, want, preg["due_date"], "analysis")

	today := civildate.InTehran(time.Now())
	r = e.do(fiber.MethodGet, "/api/v1/pregnancy/v2/report?from="+today.AddDays(-6).String()+"&to="+today.String(), sara, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, want, r.data()["due_date"], "day-log report")
	prof, _ := r.data()["profile"].(map[string]any)
	assert.Equal(t, want, prof["due_date"], "day-log report profile")
}
