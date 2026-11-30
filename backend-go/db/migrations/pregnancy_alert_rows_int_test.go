package migrations_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platformdb "github.com/ritme/backend-go/internal/platform/db"
	"github.com/ritme/backend-go/internal/platform/db/testdb"
)

const pregnancyAlertRowsVersion int64 = 136 // 00136_pregnancy_alert_rows.sql

// D-216 follow-up: Up moves the contractions_511 row's contact_phone onto preg.contractions_511 (the default
// language's row wins) and leaves only the legend rows of group pregnancy_alert.
func TestPregnancyAlertRowsMigration(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	p, err := platformdb.NewMigrator(db)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = p.Up(context.Background()) })
	_, err = p.DownTo(ctx, pregnancyAlertRowsVersion-1)
	require.NoError(t, err)

	var def, other string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT code FROM languages WHERE is_default = 1").Scan(&def))
	require.NoError(t, db.QueryRowContext(ctx, "SELECT code FROM languages WHERE is_default = 0 ORDER BY id LIMIT 1").Scan(&other))
	_, err = db.ExecContext(ctx, `UPDATE message_rules SET content = JSON_REMOVE(content, '$.contact_phone')
		WHERE rule_key = 'preg.contractions_511' AND JSON_CONTAINS_PATH(content, 'one', '$.contact_phone')`)
	require.NoError(t, err)
	for _, r := range []struct{ key, locale, payload string }{
		{"contractions_511", other, `{"enabled":true,"params":{"contact_phone":"999"},"title":"x"}`},
		{"contractions_511", def, `{"enabled":true,"params":{"contact_phone":" 021-6111 "},"title":"x"}`},
		{"bp_high", def, `{"enabled":true,"params":{},"title":"x"}`},
		{"legend", def, `{"title":"legend"}`},
	} {
		_, err := db.ExecContext(ctx, "DELETE FROM message_contents WHERE `group` = 'pregnancy_alert' AND item_key = ? AND locale = ?", r.key, r.locale)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, "INSERT INTO message_contents (`group`, item_key, locale, payload, is_active, is_approved, sort_order) VALUES ('pregnancy_alert', ?, ?, ?, 1, 1, 0)",
			r.key, r.locale, r.payload)
		require.NoError(t, err)
	}

	_, err = p.UpTo(ctx, pregnancyAlertRowsVersion)
	require.NoError(t, err)

	var phone string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT JSON_UNQUOTE(JSON_EXTRACT(content, '$.contact_phone')) FROM message_rules
		WHERE rule_key = 'preg.contractions_511'`).Scan(&phone))
	assert.Equal(t, "021-6111", phone)
	assert.Equal(t, 0, countRows(t, db, "SELECT COUNT(*) FROM message_contents WHERE `group` = 'pregnancy_alert' AND item_key <> 'legend'"))
	assert.Positive(t, countRows(t, db, "SELECT COUNT(*) FROM message_contents WHERE `group` = 'pregnancy_alert' AND item_key = 'legend'"))
}
