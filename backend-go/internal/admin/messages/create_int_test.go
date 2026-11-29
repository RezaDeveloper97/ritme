package messages_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/admin/content/admintest"
)

func weekTip(locale string) map[string]any {
	return map[string]any{
		"group": "pregnancy_week_tip", "item_key": "8", "locale": locale,
		"payload": map[string]any{
			"title": "Tip", "body": "Body", "read_minutes": 2, "article_url": "/pregnancy/weeks/8", "extra": "dropped",
		},
	}
}

// legendRow is the pregnancy Alerts screen's legend (the one item of group pregnancy_alert since goose 00136): a typed
// payload with a nested object.
func legendRow(locale string) map[string]any {
	level := func(l string) map[string]any { return map[string]any{"label": l, "description": l + " text"} }
	return map[string]any{
		"group": "pregnancy_alert", "item_key": "legend", "locale": locale,
		"payload": map[string]any{
			"window_note": "Last {days} days", "title": "Levels",
			"levels": map[string]any{"info": level("Info"), "suggestion": level("Tip"), "follow_up": level("Follow"),
				"urgent": level("Urgent")},
			"disclaimer": "Not a diagnosis",
		},
	}
}

func TestStoreRegistered(t *testing.T) {
	e := newEnv(t)
	c := e.As(admintest.EditorID)

	r := c.JSON(fiber.MethodPost, "/messages", weekTip("fa"))
	require.Equal(t, 201, r.Status, r.Body)
	m := r.Obj("message")
	assert.Equal(t, "pregnancy_week_tip", m["group"])
	assert.Equal(t, "8", m["item_key"])
	assert.Equal(t, "fa", m["locale"])
	assert.Equal(t, "pregnancy_week_tip / 8", m["label"])
	assert.Equal(t, true, m["is_active"])
	assert.Equal(t, false, m["is_approved"], "a new row waits for an admin's approval (D-215)")
	assert.Equal(t, map[string]any{"title": "Tip", "body": "Body", "read_minutes": float64(2),
		"article_url": "/pregnancy/weeks/8"}, m["payload"], "schema order, unknown keys dropped")
	// Stored raw, like the seed rows: no \/ or \uXXXX escaping (QA 2026-09-29-c L8).
	assert.Equal(t, `{"title":"Tip","body":"Body","read_minutes":2,"article_url":"/pregnancy/weeks/8"}`,
		e.String("SELECT payload FROM message_contents WHERE `group` = 'pregnancy_week_tip' AND item_key = '8' AND locale = 'fa'"))

	// The same row again → unique.
	r = c.JSON(fiber.MethodPost, "/messages", weekTip("fa"))
	require.Equal(t, 422, r.Status)
	assert.Contains(t, r.Errors(), "item_key")

	// Unregistered group / key, inactive locale.
	r = c.JSON(fiber.MethodPost, "/messages", map[string]any{"group": "free_text", "item_key": "x", "locale": "fa",
		"payload": map[string]any{"a": "b"}})
	require.Equal(t, 422, r.Status)
	assert.Contains(t, r.Errors(), "group")
	body := weekTip("fa")
	body["item_key"] = "43"
	r = c.JSON(fiber.MethodPost, "/messages", body)
	require.Equal(t, 422, r.Status)
	assert.Contains(t, r.Errors(), "item_key")
	r = c.JSON(fiber.MethodPost, "/messages", weekTip("de"))
	require.Equal(t, 422, r.Status)
	assert.Contains(t, r.Errors(), "locale")

	// Payload shape.
	bad := weekTip("en")
	bad["payload"] = map[string]any{"body": "B", "read_minutes": 0, "article_url": "javascript:alert(1)"}
	r = c.JSON(fiber.MethodPost, "/messages", bad)
	require.Equal(t, 422, r.Status)
	assert.Contains(t, r.Errors(), "payload.title")
	assert.Contains(t, r.Errors(), "payload.read_minutes")
	assert.Contains(t, r.Errors(), "payload.article_url")

	// Flags and label.
	body = weekTip("en")
	body["is_approved"] = true
	body["label"] = "Week 8"
	r = c.JSON(fiber.MethodPost, "/messages", body)
	require.Equal(t, 201, r.Status, r.Body)
	assert.Equal(t, true, r.Obj("message")["is_approved"], "an explicit approval at creation is kept")
	assert.Equal(t, "Week 8", r.Obj("message")["label"])

	// Guards.
	assert.Equal(t, 401, e.Anonymous().JSON(fiber.MethodPost, "/messages", weekTip("fa")).Status)
	noToken := e.As(admintest.EditorID)
	noToken.CSRF = ""
	assert.Equal(t, 419, noToken.JSON(fiber.MethodPost, "/messages", weekTip("fa")).Status)
}

func TestStoreTypedNested(t *testing.T) {
	e := newEnv(t)
	c := e.As(admintest.EditorID)
	_, err := e.DB.ExecContext(context.Background(), "DELETE FROM message_contents WHERE `group` = 'pregnancy_alert'")
	require.NoError(t, err)

	bad := legendRow("fa")
	bad["payload"].(map[string]any)["levels"].(map[string]any)["info"] = map[string]any{"label": strings.Repeat("x", 61)}
	r := c.JSON(fiber.MethodPost, "/messages", bad)
	require.Equal(t, 422, r.Status)
	assert.Contains(t, r.Errors(), "payload.levels.info.label")

	r = c.JSON(fiber.MethodPost, "/messages", legendRow("fa"))
	require.Equal(t, 201, r.Status, r.Body)
	id := r.Obj("message")["id"].(float64)

	// Typed PUT: a partial payload keeps the nested levels and is validated against the schema.
	r = c.JSON(fiber.MethodPut, "/messages/"+ftoa(id), map[string]any{"payload": map[string]any{"title": "New"}})
	require.Equal(t, 200, r.Status, r.Body)
	pl := r.Obj("message")["payload"].(map[string]any)
	assert.Equal(t, "New", pl["title"])
	assert.Equal(t, map[string]any{"label": "Urgent", "description": "Urgent text"}, pl["levels"].(map[string]any)["urgent"])

	r = c.JSON(fiber.MethodPut, "/messages/"+ftoa(id), map[string]any{"payload": map[string]any{"title": strings.Repeat("x", 256)}})
	require.Equal(t, 422, r.Status)
	assert.Contains(t, r.Errors(), "payload.title")
}

func TestMissingAndRegistry(t *testing.T) {
	e := newEnv(t)
	c := e.As(admintest.EditorID)

	r := c.Get("/messages?group=pregnancy_setup&locale=en")
	require.Equal(t, 200, r.Status, r.Body)
	missing := r.Data()["missing"].([]any)
	assert.Len(t, missing, 10) // the 10 registered pregnancy_setup items (calendar_note since T-M7-20, loss_exit since B-N2-03)
	assert.Equal(t, map[string]any{"group": "pregnancy_setup", "item_key": "welcome", "locale": "en"}, missing[0])
	assert.Contains(t, r.Data()["registered_groups"], "pregnancy_alert")

	r = c.Get("/messages?group=pregnancy_week_tip")
	assert.Len(t, r.Data()["missing"], 42*2, "every week × active language")
	require.Equal(t, 201, c.JSON(fiber.MethodPost, "/messages", weekTip("fa")).Status)
	r = c.Get("/messages?group=pregnancy_week_tip")
	assert.Len(t, r.Data()["missing"], 42*2-1)

	r = c.Get("/messages/registry")
	require.Equal(t, 200, r.Status)
	groups := r.Data()["groups"].([]any)
	first := groups[0].(map[string]any)
	assert.Equal(t, "pregnancy_week_tip", first["group"])
	assert.Equal(t, true, first["typed"])

	r = c.Get("/messages/registry/pregnancy_week_tip/8")
	require.Equal(t, 200, r.Status, r.Body)
	assert.Len(t, r.Data()["existing"], 1)
	assert.Equal(t, "Tip", r.Data()["template"].(map[string]any)["title"], "template = the existing row")
	fields := r.Data()["fields"].([]any)
	assert.Equal(t, "title", fields[0].(map[string]any)["key"])

	r = c.Get("/messages/registry/pregnancy_alert/legend")
	require.Equal(t, 200, r.Status)
	assert.Equal(t, []any{"days"}, r.Data()["placeholders"])
	assert.Equal(t, 404, c.Get("/messages/registry/pregnancy_alert/bp_high").Status, "the rules are preg.* message rules")

	r = c.Get("/messages/registry/bmi_message/normal")
	require.Equal(t, 200, r.Status)
	assert.Equal(t, false, r.Data()["typed"])
	assert.NotEmpty(t, r.Data()["template"].(map[string]any)["message"], "template = code fallback copy")

	assert.Equal(t, 404, c.Get("/messages/registry/pregnancy_alert/nope").Status)
}

// D-216: the groups whose messages moved into the engine are not registered — nothing is created in them.
func TestStoreRetiredGroupIsRejected(t *testing.T) {
	e := newEnv(t)
	c := e.As(admintest.EditorID)
	for group, key := range map[string]string{"condition_nudge": "heavy_pain", "menopause_message": "checkup_due", "cycle_override": "pain"} {
		r := c.JSON(fiber.MethodPost, "/messages", map[string]any{"group": group, "item_key": key, "locale": "fa",
			"payload": map[string]any{"title": "T", "body": "B"}})
		require.Equal(t, 422, r.Status, group)
		assert.Contains(t, r.Errors(), "group", group)
		assert.Equal(t, 404, c.Get("/messages/registry/"+group+"/"+key).Status, group)
	}
}

func ftoa(f float64) string { return strconv.FormatInt(int64(f), 10) }
