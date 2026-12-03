package http

import (
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/platform/civildate"
)

// BE04-5 (user decision 2026-12-03): a claim whose service date falls in the previous policy period goes on that past
// policy (its cap, deductible and usage), not on the current one; a date no policy covers is a 422 on service_date.
func TestInsurance_ClaimLandsOnThePolicyOfItsServiceDate(t *testing.T) {
	e := newCompanionEnv(t)
	sara := e.user("Sara", "09120009131")
	at, err := time.Parse(time.RFC3339, companionNow) // the env's clock
	require.NoError(t, err)
	today := civildate.InTehran(at)
	day := func(n int) string { return today.AddDays(n).String() }

	// Her old policy ended 30 days ago; the renewal runs from the next day.
	r := e.do(fiber.MethodPut, insP+"/policy", sara, map[string]any{"insurer_name": "Alpha", "plan_name": "Silver",
		"valid_from": day(-300), "valid_to": day(-30),
		"members":   []any{map[string]any{"kind": "self", "name": "Sara"}},
		"coverages": []any{map[string]any{"category": "paraclinic", "cap_amount": 20000000}}})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	p1 := idOf(r.data()["policy"].(map[string]any)["id"])
	r = e.do(fiber.MethodPost, insP+"/policies/"+itoaU(p1)+"/renew", sara, map[string]any{})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	p2 := idOf(r.data()["policy"].(map[string]any)["id"])
	require.Equal(t, day(-29), r.data()["policy"].(map[string]any)["valid_from"])

	// A visit 60 days ago, filed today, belongs to the old period.
	r = e.do(fiber.MethodPost, insP+"/claims", sara, map[string]any{"cost_type": "paraclinic", "service_date": day(-60), "amount": 1000000})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	assert.Equal(t, float64(p1), r.data()["policy_id"], "the past policy whose period contains the service date")
	old := insP + "/claims/" + itoaU(idOf(r.data()["id"]))
	require.Equal(t, fiber.StatusCreated, e.do(fiber.MethodPost, old+"/events", sara,
		map[string]any{"status": "paid", "occurred_on": day(0), "amount": 700000}).Status, "a past policy's claim still takes steps")

	// A visit in the new period stays on the current policy.
	r = e.do(fiber.MethodPost, insP+"/claims", sara, map[string]any{"cost_type": "paraclinic", "service_date": day(-5), "amount": 500000})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	assert.Equal(t, float64(p2), r.data()["policy_id"])
	cur := insP + "/claims/" + itoaU(idOf(r.data()["id"]))

	// Usage: the paid old-period claim counts on the old policy's cap, not on the new one.
	used := func(pid uint64) any {
		r := e.do(fiber.MethodGet, insP+"/policies/"+itoaU(pid), sara, nil)
		require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
		return r.data()["policy"].(map[string]any)["coverages"].([]any)[0].(map[string]any)["used"]
	}
	assert.Equal(t, float64(700000), used(p1))
	assert.Equal(t, float64(0), used(p2))

	// No policy covers a day before the old period: 422 on service_date, nothing saved.
	r = e.do(fiber.MethodPost, insP+"/claims", sara, map[string]any{"cost_type": "paraclinic", "service_date": day(-400), "amount": 1000})
	require.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
	assert.Contains(t, r.Body["errors"], "service_date")
	r = e.do(fiber.MethodGet, insP+"/policies", sara, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	total := 0.0
	for _, p := range r.data()["policies"].([]any) {
		total += p.(map[string]any)["claims_count"].(float64)
	}
	assert.Equal(t, float64(2), total)

	// Editing the current policy's claim cannot move it into the old period either.
	r = e.do(fiber.MethodPut, cur, sara, map[string]any{"cost_type": "paraclinic", "service_date": day(-60), "amount": 500000})
	require.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
	assert.Contains(t, r.Body["errors"], "service_date")
	r = e.do(fiber.MethodPut, cur, sara, map[string]any{"cost_type": "paraclinic", "service_date": day(-6), "amount": 500000})
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
}
