package migrations_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/messages/ppmessages"
	"github.com/ritme/backend-go/internal/messages/rules"
	platformdb "github.com/ritme/backend-go/internal/platform/db"
	"github.com/ritme/backend-go/internal/platform/db/testdb"
)

const postpartumAlertRulesVersion int64 = 137 // 00137_postpartum_alert_rules.sql

// D-216 follow-up: the seeded rows are exactly ppmessages.Defs with their seed copy (the default language as the base,
// every other language in content.translations), approved and served in alerts_inbox, the safety and clinical rules
// locked, the check-ins capped once a day.
func TestPostpartumAlertRulesMigration_SeedMatchesDefs(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	var base string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT code FROM languages WHERE is_default = 1").Scan(&base))

	assert.Equal(t, len(ppmessages.Defs), countRows(t, db, "SELECT COUNT(*) FROM message_rules WHERE rule_key LIKE 'pp.%'"))
	for _, d := range ppmessages.Defs {
		var title, level, kind, placement, status, content, conditions string
		var prio, active, version, approved, locked, capCount int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT title, level, kind, priority, placement, status, is_active,
			version, approved_version, locked, content, conditions, COALESCE(cap_count, 0) FROM message_rules WHERE rule_key = ?`, d.Key).
			Scan(&title, &level, &kind, &prio, &placement, &status, &active, &version, &approved, &locked, &content, &conditions, &capCount), d.Key)
		assert.Equal(t, []any{d.Name, d.Level, d.Kind, d.Prio, rules.SlotAlertsInbox, rules.StatusApproved, 1, 1, 1, d.Locked, d.CapDaily},
			[]any{title, level, kind, prio, placement, status, active, version, approved, locked == 1, capCount == 1}, d.Key)
		want, err := d.ContentJSON(base)
		require.NoError(t, err)
		assert.JSONEq(t, want, content, d.Key)
		assert.JSONEq(t, d.ConditionsJSON(), conditions, d.Key)
	}
	assert.Zero(t, countRows(t, db, "SELECT COUNT(*) FROM message_contents WHERE `group` = 'postpartum_alert' AND item_key IN "+
		"('fever', 'pad_per_hour', 'severe_pain', 'breathless', 'heavy_bleeding', 'large_clots', 'checkin_short', 'checkin_full')"))
}

// An admin's postpartum_alert texts move onto the rules (default language → base, another → its translation; an
// empty field keeps the seed), the alert rows go, the page copy (call_when) stays; Down removes the rules.
func TestPostpartumAlertRulesMigration_CarriesAdminTexts(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	p, err := platformdb.NewMigrator(db)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM message_contents WHERE `group` = 'postpartum_alert' AND item_key = 'call_when'")
		_, _ = p.Up(context.Background())
	})
	_, err = p.DownTo(ctx, postpartumAlertRulesVersion-1)
	require.NoError(t, err)
	assert.Zero(t, countRows(t, db, "SELECT COUNT(*) FROM message_rules WHERE rule_key LIKE 'pp.%'"))

	var def, other string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT code FROM languages WHERE is_default = 1").Scan(&def))
	require.NoError(t, db.QueryRowContext(ctx, "SELECT code FROM languages WHERE is_default = 0 ORDER BY id LIMIT 1").Scan(&other))
	for _, r := range []struct{ key, locale, payload string }{
		{"fever", def, `{"title":"تب ادمین","body":"","action":"تماس فوری"}`},
		{"fever", other, `{"title":"","body":"Admin body","action":"x"}`},
		{"checkin_short", def, `{"title":"","body":"","action":"بزن بریم"}`},
		{"call_when", def, `{"title":"کی","body":"متن"}`},
	} {
		_, err := db.ExecContext(ctx, "DELETE FROM message_contents WHERE `group` = 'postpartum_alert' AND item_key = ? AND locale = ?", r.key, r.locale)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, "INSERT INTO message_contents (`group`, item_key, locale, payload, is_active, is_approved, sort_order) VALUES ('postpartum_alert', ?, ?, ?, 1, 1, 0)",
			r.key, r.locale, r.payload)
		require.NoError(t, err)
	}

	_, err = p.UpTo(ctx, postpartumAlertRulesVersion)
	require.NoError(t, err)
	content := func(key string) map[string]any {
		var raw string
		require.NoError(t, db.QueryRowContext(ctx, "SELECT content FROM message_rules WHERE rule_key = ?", key).Scan(&raw))
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &m))
		return m
	}
	seed, _ := ppmessages.CopyOf("pp.fever", def)
	fever := content("pp.fever")
	assert.Equal(t, "تب ادمین", fever["a"].(map[string]any)["title"])
	assert.Equal(t, seed.Body, fever["a"].(map[string]any)["body"], "an empty field keeps the seed")
	assert.Equal(t, "تماس فوری", fever["contact"])
	assert.Equal(t, ppmessages.EmergencyPhone, fever["contact_phone"])
	tr := fever["translations"].(map[string]any)[other].(map[string]any)["a"].(map[string]any)
	assert.Equal(t, "Admin body", tr["body"])
	assert.NotEmpty(t, tr["title"])
	assert.Equal(t, "بزن بریم", content("pp.checkin_short")["a"].(map[string]any)["cta_label"])

	assert.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM message_contents WHERE `group` = 'postpartum_alert'"), "only call_when stays")

	_, err = p.DownTo(ctx, postpartumAlertRulesVersion-1)
	require.NoError(t, err)
	assert.Zero(t, countRows(t, db, "SELECT COUNT(*) FROM message_rules WHERE rule_key LIKE 'pp.%'"))
}
