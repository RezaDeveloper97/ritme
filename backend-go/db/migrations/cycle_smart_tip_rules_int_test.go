package migrations_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/messages/cycletips"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/platform/db/testdb"
)

// D-216: the seeded rows are exactly cycletips.Defs (goose 00133), PregnancyDefs (goose 00135) and TTCDefs (00138) with the
// legacy copy (the default language as the base, every other language in content.translations), approved and served.
func TestCycleSmartTipRulesMigration_SeedMatchesDefs(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	var base string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT code FROM languages WHERE is_default = 1").Scan(&base))

	all := append(append(append([]cycletips.Def{}, cycletips.Defs...), cycletips.PregnancyDefs...), cycletips.TTCDefs...)
	assert.Equal(t, len(all), countRows(t, db, "SELECT COUNT(*) FROM message_rules WHERE rule_key LIKE 'tip.%' OR rule_key LIKE 'advice.%'"))
	for _, d := range all {
		var title, level, kind, placement, status, content, conditions string
		var topics sql.NullString
		var prio, active, version, approved, locked int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT title, level, kind, priority, placement, status, is_active,
			version, approved_version, locked, content, conditions, topics FROM message_rules WHERE rule_key = ?`, d.Key).
			Scan(&title, &level, &kind, &prio, &placement, &status, &active, &version, &approved, &locked, &content, &conditions, &topics), d.Key)
		assert.Equal(t, []any{d.Name, cycletips.Level, d.KindOf(), d.Prio, d.SlotOf(), rules.StatusApproved, 1, 1, 1, 0},
			[]any{title, level, kind, prio, placement, status, active, version, approved, locked}, d.Key)
		want, err := d.ContentJSON(base)
		require.NoError(t, err)
		assert.JSONEq(t, want, content, d.Key)
		assert.JSONEq(t, d.ConditionsJSON(), conditions, d.Key)
		if js := d.TopicsJSON(); js == "" {
			assert.False(t, topics.Valid, d.Key)
		} else {
			assert.JSONEq(t, js, topics.String, d.Key)
		}
	}
	// BE02-2 (goose 00145): no seeded tip reads the legacy, user-writable is_premium; the paid ones read the plan.
	assert.Equal(t, 0, countRows(t, db, "SELECT COUNT(*) FROM message_rules WHERE rule_key LIKE 'tip.%' AND conditions LIKE '%is_premium%'"))
	assert.Equal(t, 3, countRows(t, db, `SELECT COUNT(*) FROM message_rules WHERE rule_key IN ('tip.corr.luteal_energy_drop',
		'tip.corr.hormone_skin', 'tip.preg.corr.pregnancy_mood') AND conditions LIKE '%{"fact":"plan","op":"in","value":["plus","trial"]}%'`))
	// The groups the rules replace have no rows left (goose 00134, 00135).
	assert.Equal(t, 0, countRows(t, db, "SELECT COUNT(*) FROM message_contents WHERE `group` IN ('cycle_override', 'menopause_message', 'pregnancy_override', 'correlation_common', 'pregnancy_base')"))
}
