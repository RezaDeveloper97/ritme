package care

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/platform/clock"
)

func TestValidDeviceToken(t *testing.T) {
	assert.True(t, ValidDeviceToken(strings.Repeat("0a", 32)))
	for _, bad := range []string{"", strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("A", 64), strings.Repeat("g", 64), strings.Repeat("a", 63) + " "} {
		assert.False(t, ValidDeviceToken(bad), bad)
	}
}

// A poll writes one line with its outcome and nothing of the request: the secret never reaches the log.
func TestNativePoll_LogsTheOutcomeNotTheSecret(t *testing.T) {
	var out bytes.Buffer
	h := NewHandlers(nil, clock.Real{})
	h.SetLogger(slog.New(slog.NewJSONHandler(&out, nil)))
	app := fiber.New()
	app.Post("/poll", h.NativePoll)

	secret := strings.Repeat("A", NativeTokenLen) // not a device secret: answered before the database is asked
	req := httptest.NewRequest(http.MethodPost, "/poll", nil)
	req.Header.Set(NativeTokenHeader, secret)
	resp, err := app.Test(req)
	require.NoError(t, err)
	_ = resp.Body.Close()

	var line map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &line), out.String())
	assert.Equal(t, "care: native poll", line["msg"])
	assert.Equal(t, "unknown_device", line["outcome"])
	assert.NotContains(t, line, "device")
	assert.NotContains(t, out.String(), secret)
}
