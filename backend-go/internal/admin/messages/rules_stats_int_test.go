package messages_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/platform/civildate"
)

// BE01-8 and BE01-18: the 7-day stats of the list and of the detail page read the same source, count yesterday from
// the raw rows until the 00:20 rollup has it (never twice), and keep every variant key (not only a and b).
func TestRules_StatsYesterdayBeforeRollupAndEveryVariant(t *testing.T) {
	e := rulesEnv(t)
	e.Exec("DELETE FROM message_event_daily")
	mk := e.As(marketingID)
	r := mk.JSON(fiber.MethodPost, "/messages/rules", productRule())
	require.Equal(t, 201, r.Status, r.Body)
	id := int64(r.Obj("rule")["id"].(float64))

	now := time.Now().In(civildate.Tehran)
	today := civildate.InTehran(now)
	yesterdayNoon := today.AddDays(-1).TehranMidnight().Add(12 * time.Hour)
	uid, err := e.Exec("INSERT INTO users (mobile, name, created_at, updated_at) VALUES ('09120000081', 'U', NOW(), NOW())").LastInsertId()
	require.NoError(t, err)
	event := func(variant, ev string, at time.Time) {
		e.Exec(`INSERT INTO message_events (rule_id, user_id, version, variant, slot, event, created_at) VALUES (?, ?, 1, ?, 'push', ?, ?)`,
			id, uid, variant, ev, at)
	}
	event("a", "impression", yesterdayNoon)
	event("a", "click", yesterdayNoon)
	event("c", "impression", now.Add(-time.Minute))
	// Older days come from the rollup only (their raw rows are never read).
	e.Exec(`INSERT INTO message_event_daily (day, rule_id, version, variant, slot, event, count) VALUES (?, ?, 1, 'b', 'push', 'impression', 4)`,
		today.AddDays(-3).String(), id)
	event("b", "impression", today.AddDays(-3).TehranMidnight().Add(time.Hour))

	stats7d := func() (list, detail map[string]any) {
		l := mk.Get("/messages/rules")
		require.Equal(t, 200, l.Status, string(l.Raw))
		require.Len(t, l.Items(), 1)
		list = l.Items()[0].(map[string]any)["stats_7d"].(map[string]any)
		d := mk.Get("/messages/rules/" + strconv.FormatInt(id, 10))
		require.Equal(t, 200, d.Status, string(d.Raw))
		return list, d.Data()["variant_stats_7d"].(map[string]any)
	}

	// Before the rollup of yesterday: yesterday is read raw.
	list, detail := stats7d()
	assert.EqualValues(t, 6, list["impressions"], "4 rolled up (b) + yesterday's raw a + today's raw c")
	assert.EqualValues(t, 1, list["clicks"])
	assert.EqualValues(t, 1, detail["a"].(map[string]any)["impressions"])
	assert.EqualValues(t, 4, detail["b"].(map[string]any)["impressions"])
	require.Contains(t, detail, "c", "a third variant is not dropped")
	assert.EqualValues(t, 1, detail["c"].(map[string]any)["impressions"])

	// After the rollup of yesterday: the same totals, yesterday is not counted twice.
	e.Exec(`INSERT INTO message_event_daily (day, rule_id, version, variant, slot, event, count) VALUES
		(?, ?, 1, 'a', 'push', 'impression', 1), (?, ?, 1, 'a', 'push', 'click', 1)`,
		today.AddDays(-1).String(), id, today.AddDays(-1).String(), id)
	list, detail = stats7d()
	assert.EqualValues(t, 6, list["impressions"])
	assert.EqualValues(t, 1, list["clicks"])
	assert.EqualValues(t, 1, detail["a"].(map[string]any)["impressions"])
	assert.EqualValues(t, 1, detail["a"].(map[string]any)["clicks"])
}
