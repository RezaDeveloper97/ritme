package http_test

import (
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/assistant"
	"github.com/ritme/backend-go/internal/http/testenv"
)

// BE06-5 (user decision 2026-12-03): no doctor-side route reads assistant handoffs yet, so the mounted
// POST /assistant/conversations/{id}/handoff refuses with 403 handoff_unavailable before touching anything — no
// client can create a "sent to the doctor" row.
func TestAssistantHandoff_ClosedUntilDoctorSide(t *testing.T) {
	require.False(t, assistant.HandoffAvailable, "switch the handoff on only together with a doctor-side reader")
	e := testenv.New(t)
	acc := e.User()
	r := e.Do(fiber.MethodPost, "/api/v1/assistant/conversations/1/handoff", map[string]any{"booking_id": 1}, acc.Token)
	assert.Equal(t, fiber.StatusForbidden, r.Status, r.Raw)
	assert.Equal(t, assistant.CodeHandoffUnavailable, r.Body["error_code"], r.Raw)
	assert.Zero(t, e.Count(`SELECT COUNT(*) FROM assistant_handoffs`))
	assert.Equal(t, fiber.StatusUnauthorized, e.Do(fiber.MethodPost, "/api/v1/assistant/conversations/1/handoff",
		map[string]any{"booking_id": 1}, "").Status, "still behind auth")
}
