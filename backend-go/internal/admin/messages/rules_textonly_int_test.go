package messages_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/admin/content/admintest"
	"github.com/ritme/backend-go/internal/admin/messages"
)

// D-217: the rules are the engine's. In text-only mode (production wiring) the panel cannot create or delete a rule,
// and an update writes the texts only — conditions, priority, placement and the button's destination keep their
// stored values whatever the body says; the other languages are kept; the new text waits for approval.
func TestRules_TextOnly(t *testing.T) {
	e := admintest.New(t)
	messages.New(e.DB, admintest.Quiet).TextOnly().Routes(e.Route(), e.Kit)
	a := e.As(admintest.SuperID)

	assert.Equal(t, messages.CodeRulesFixed, a.JSON(fiber.MethodPost, "/messages/rules", clinicalRule()).Code())

	const key = "tip.symptom.pain" // seeded by goose 00133
	id := e.Int(`SELECT id FROM message_rules WHERE rule_key = ?`, key)
	path := "/messages/rules/" + strconv.Itoa(id)
	before := e.String(`SELECT conditions FROM message_rules WHERE id = ?`, id)
	assert.Equal(t, messages.CodeRulesFixed, a.JSON(fiber.MethodDelete, path, nil).Code())
	assert.Equal(t, 1, e.Int(`SELECT COUNT(*) FROM message_rules WHERE id = ?`, id))

	body := map[string]any{
		"title": "hacked", "level": "info", "kind": "clinical", "priority": 799, "placement": "smart_tip",
		"content":    map[string]any{"a": map[string]any{"title": "درد", "body": "متن تازه", "cta_label": "برو", "cta_target": "/evil"}},
		"conditions": []any{map[string]any{"op": "and", "items": []any{map[string]any{"fact": "cycle_day", "op": "gte", "value": 1}}}},
		"exceptions": []any{}, "audience_percent": 10, "rule_key": "tip.other",
	}
	r := a.JSON(fiber.MethodPut, path, body)
	require.Equal(t, 200, r.Status, string(r.Raw))
	rule := r.Obj("rule")
	assert.Equal(t, key, rule["rule_key"])
	assert.EqualValues(t, 660, rule["priority"])
	assert.EqualValues(t, 100, rule["audience_percent"])
	assert.NotEqual(t, "hacked", rule["title"])
	assert.JSONEq(t, before, e.String(`SELECT conditions FROM message_rules WHERE id = ?`, id))
	assert.Equal(t, "pending_approval", rule["status"], "a new text waits for approval")
	assert.EqualValues(t, 1, rule["approved_version"], "the approved text keeps serving")

	var content map[string]any
	require.NoError(t, json.Unmarshal([]byte(e.String(`SELECT content FROM message_rules WHERE id = ?`, id)), &content))
	va := content["a"].(map[string]any)
	assert.Equal(t, "متن تازه", va["body"])
	assert.NotContains(t, va, "cta_target", "the destination is structure")
	assert.Contains(t, content, "translations", "the other languages stay")

	// The translations overlay is editable text too.
	body["content"].(map[string]any)["translations"] = map[string]any{"en": map[string]any{"a": map[string]any{"title": "Pain", "body": "New copy"}}}
	require.Equal(t, 200, a.JSON(fiber.MethodPut, path, body).Status)
	require.NoError(t, json.Unmarshal([]byte(e.String(`SELECT content FROM message_rules WHERE id = ?`, id)), &content))
	assert.Equal(t, "New copy", content["translations"].(map[string]any)["en"].(map[string]any)["a"].(map[string]any)["body"])

	ok := a.JSON(fiber.MethodPost, path+"/approve", nil)
	require.Equal(t, 200, ok.Status, string(ok.Raw))
	assert.Equal(t, "approved", ok.Obj("rule")["status"])
}
