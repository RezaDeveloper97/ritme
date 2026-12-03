package http

import (
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// BE12-5: medicines an IVF cycle or a menopause treatment item created are on the owner's card only, never on the
// public link; medicines she typed herself stay on both.
func TestEmergencyCard_TreatmentMedsOwnerOnly(t *testing.T) {
	e := newCompanionEnv(t)
	sara := e.user("Sara", "09120009311")
	saraID := e.ids["Sara"]
	const p = "/api/v1/health-record/emergency-card"
	for _, title := range []string{"Levothyroxine", "Gonal-f", "Estradiol gel"} {
		require.Equal(t, fiber.StatusCreated, e.do(fiber.MethodPost, "/api/v1/care/medications", sara,
			medBody(map[string]any{"title": title, "duration": "ongoing"})).Status)
	}
	reminderID := func(title string) uint64 {
		var id uint64
		require.NoError(t, e.db.QueryRow(`SELECT id FROM reminders WHERE user_id = ? AND title = ?`, saraID, title).Scan(&id))
		return id
	}
	res, err := e.db.Exec(`INSERT INTO ivf_cycles (user_id, active_user_id, started_on, created_at, updated_at)
		VALUES (?, ?, '2026-09-01', NOW(), NOW())`, saraID, saraID)
	require.NoError(t, err)
	cycleID, err := res.LastInsertId()
	require.NoError(t, err)
	_, err = e.db.Exec(`INSERT INTO ivf_meds (user_id, cycle_id, reminder_id, role, route, created_at, updated_at)
		VALUES (?, ?, ?, 'stimulation', 'injection', NOW(), NOW())`, saraID, cycleID, reminderID("Gonal-f"))
	require.NoError(t, err)
	_, err = e.db.Exec(`INSERT INTO treatment_items (user_id, kind, name, reminder_id, created_at, updated_at)
		VALUES (?, 'hrt', 'Estradiol gel', ?, NOW(), NOW())`, saraID, reminderID("Estradiol gel"))
	require.NoError(t, err)

	titles := func(v any) []string {
		out := []string{}
		for _, m := range v.([]any) {
			out = append(out, m.(map[string]any)["title"].(string))
		}
		return out
	}
	r := e.do(fiber.MethodGet, p, sara, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.ElementsMatch(t, []string{"Levothyroxine", "Gonal-f", "Estradiol gel"},
		titles(r.data()["card"].(map[string]any)["medications"]), "the owner sees every permanent medicine")

	r = e.do(fiber.MethodPost, p+"/public-link", sara, nil)
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	r = e.do(fiber.MethodGet, "/api/v1/emergency-cards/"+r.data()["token"].(string), "", nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, []string{"Levothyroxine"}, titles(r.data()["medications"]))
	assert.NotContains(t, r.Raw, "Gonal-f")
	assert.NotContains(t, r.Raw, "Estradiol")
}
