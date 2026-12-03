package broadcasts_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/admin/broadcasts"
	"github.com/ritme/backend-go/internal/admin/content/admintest"
	"github.com/ritme/backend-go/internal/admin/users"
	"github.com/ritme/backend-go/internal/platform/queue"
)

const (
	marketingID uint64 = 5
	supportID   uint64 = 6
)

// inline runs the fan-out in the request (the queue's sync mode), two users per transaction.
type inline struct {
	f    *broadcasts.Fanout
	fail bool
}

func (d *inline) DispatchWith(ctx context.Context, _ string, payload any, _ ...queue.Option) error {
	if d.fail {
		return fmt.Errorf("queue down")
	}
	id := payload.(interface{ BroadcastID() uint64 }).BroadcastID()
	return d.f.Run(ctx, id, time.Now())
}

func newEnv(t *testing.T) (*admintest.Env, *inline) {
	t.Helper()
	e := admintest.New(t)
	d := &inline{f: broadcasts.NewFanout(e.DB, admintest.Quiet).WithChunk(4)}
	broadcasts.New(e.DB, d, admintest.Quiet).Routes(broadcasts.Route(e.Route()), e.Kit)
	const pw = "$2y$12$lo8Z3h/WEQp7b8AwCvwiTObVkv7/Xa68c/VnNTSszAOrR4kLj1HBi" //nolint:gosec // G101: test fixture hash
	e.Exec(`INSERT INTO admins (id, name, email, password, role, is_active, created_at, updated_at) VALUES
		(5, 'Mk', 'mk@ritme.test', ?, 'marketing', 1, NOW(), NOW()),
		(6, 'Sup', 'sup@ritme.test', ?, 'support', 1, NOW(), NOW())`, pw, pw)
	// 15 users (ids 100…114): 12 Plus, 3 free; user 114 is blocked.
	for i := range 15 {
		e.Exec(`INSERT INTO users (id, mobile, created_at, updated_at) VALUES (?, ?, '2026-01-05 10:00:00', NOW())`,
			100+i, fmt.Sprintf("0912%07d", 100+i))
		if i < 12 {
			e.Exec(`INSERT INTO plus_subscriptions (user_id, status, source, starts_at, ends_at, created_at, updated_at)
				VALUES (?, 'active', 'purchase', '2026-01-01 00:00:00', '2027-01-01 00:00:00', NOW(), NOW())`, 100+i)
		}
	}
	e.Exec(`UPDATE users SET blocked_at = NOW() WHERE id = 114`)
	e.Exec(`INSERT INTO push_subscriptions (user_id, endpoint, endpoint_hash, p256dh, auth, locale, created_at, updated_at)
		VALUES (100, 'https://push.test/a', REPEAT('a', 64), 'k', 'a', 'fa', NOW(), NOW()),
		       (101, 'https://push.test/b', REPEAT('b', 64), 'k', 'a', 'fa', NOW(), NOW())`)
	require.NoError(t, users.NewActivity(e.DB, admintest.Quiet).Rebuild(t.Context(), time.Now()))
	return e, d
}

func notices(e *admintest.Env, id uint64) int {
	return e.Int(`SELECT COUNT(*) FROM user_notifications WHERE type = 'announcement' AND JSON_VALUE(data, '$.broadcast_id') = ?`, id)
}

func body(extra map[string]any) map[string]any {
	out := map[string]any{"title": map[string]any{"fa": "خبر تازه", "en": "News"}, "body": map[string]any{"fa": "متن"},
		"action_url": "/home"}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func TestBroadcasts_Mobiles(t *testing.T) {
	e, _ := newEnv(t)
	mk := e.As(marketingID)
	assert.Equal(t, 403, e.As(supportID).Get("/broadcasts").Status, "support has no messages capability")

	target := map[string]any{"audience": "mobiles", "mobiles": []string{"۰۹۱۲۰۰۰۰۱۰۰, +989120000101", "09120000114", "09359999999"}}
	p := mk.JSON(fiber.MethodPost, "/broadcasts/preview", target)
	require.Equal(t, 200, p.Status, string(p.Raw))
	assert.EqualValues(t, 2, p.Data()["recipients"], "the blocked and the unknown number match nobody")
	assert.EqualValues(t, 2, p.Data()["push_reach"])
	assert.EqualValues(t, 4, p.Data()["requested"])
	assert.EqualValues(t, 2, p.Data()["unmatched"])
	assert.Nil(t, p.Data()["unmatched_mobiles"], "marketing may not learn which numbers have an account")
	assert.Len(t, e.As(1).JSON(fiber.MethodPost, "/broadcasts/preview", target).Data()["unmatched_mobiles"], 2)
	assert.Equal(t, 0, e.Int(`SELECT COUNT(*) FROM admin_broadcasts`), "a preview writes nothing")

	r := mk.JSON(fiber.MethodPost, "/broadcasts", body(target))
	require.Equal(t, 201, r.Status, string(r.Raw))
	id := uint64(r.Data()["id"].(float64))
	assert.Equal(t, "sent", r.Data()["status"])
	assert.EqualValues(t, 2, r.Data()["recipients"])
	assert.Equal(t, 2, notices(e, id))
	assert.Equal(t, 2, e.Int(`SELECT COUNT(*) FROM user_notifications WHERE user_id IN (100, 101) AND action_url = '/home' AND pushed_at IS NULL`),
		"the rows wait for the inbox push sender")
	assert.NotContains(t, e.String(`SELECT audience_meta FROM admin_broadcasts WHERE id = ?`, id), "0912", "no number is stored")

	for field, bad := range map[string]map[string]any{
		"mobiles":    {"audience": "mobiles", "mobiles": []string{"12345"}},
		"action_url": {"audience": "all", "action_url": "https://evil.test/x"},
		"title.fa":   {"audience": "all", "title": map[string]any{"en": "only"}},
		"audience":   {"audience": "everyone"},
		"segment_id": {"audience": "segment", "segment_id": 999},
	} {
		res := mk.JSON(fiber.MethodPost, "/broadcasts", body(bad))
		assert.Equal(t, 422, res.Status, field)
		assert.Contains(t, res.Errors(), field)
	}
	res := mk.JSON(fiber.MethodPost, "/broadcasts", body(map[string]any{"audience": "mobiles", "mobiles": []string{"09359999999"}}))
	assert.Equal(t, 422, res.Status, "nobody to send to")

	list := mk.Get("/broadcasts")
	require.Equal(t, 200, list.Status)
	require.Len(t, list.Items(), 1)
	assert.Equal(t, 200, mk.Get(fmt.Sprintf("/broadcasts/%d", id)).Status)
	assert.Equal(t, 404, mk.Get("/broadcasts/999").Status)
}

func TestBroadcasts_AllAndSegment_ChunkedExactlyOnce(t *testing.T) {
	e, d := newEnv(t)
	mk := e.As(marketingID)

	p := mk.JSON(fiber.MethodPost, "/broadcasts/preview", map[string]any{"audience": "all"})
	require.Equal(t, 200, p.Status, string(p.Raw))
	assert.EqualValues(t, 14, p.Data()["recipients"], "every account but the blocked one")
	assert.EqualValues(t, 2, p.Data()["push_reach"])

	r := mk.JSON(fiber.MethodPost, "/broadcasts", body(map[string]any{"audience": "all"}))
	require.Equal(t, 201, r.Status, string(r.Raw))
	id := uint64(r.Data()["id"].(float64))
	assert.Equal(t, "sent", r.Data()["status"])
	assert.EqualValues(t, 14, r.Data()["recipients"])
	assert.Equal(t, 14, notices(e, id))
	assert.Equal(t, 0, e.Int(`SELECT COUNT(*) FROM user_notifications WHERE user_id = 114`), "blocked")

	// A second run (a retried job) and a resumed half-done run add nothing twice.
	require.NoError(t, d.f.Run(t.Context(), id, time.Now()))
	assert.Equal(t, 14, notices(e, id))
	e.Exec(`UPDATE admin_broadcasts SET status = 'sending', cursor_user_id = 107, recipients = 8 WHERE id = ?`, id)
	e.Exec(`DELETE FROM user_notifications WHERE user_id > 107`)
	require.NoError(t, d.f.Run(t.Context(), id, time.Now()))
	assert.Equal(t, 14, notices(e, id), "continues after the cursor only")
	assert.Equal(t, "sent", e.String(`SELECT status FROM admin_broadcasts WHERE id = ?`, id))

	// Segment: the 12 Plus users (114 is free and blocked).
	e.Exec(`INSERT INTO admin_segments (id, name, filters, created_at, updated_at) VALUES
		(7, 'Plus', '{"plan":"plus"}', NOW(), NOW()), (8, 'Free', '{"plan":"free"}', NOW(), NOW())`)
	sp := mk.JSON(fiber.MethodPost, "/broadcasts/preview", map[string]any{"audience": "segment", "segment_id": 7})
	require.Equal(t, 200, sp.Status, string(sp.Raw))
	assert.EqualValues(t, 12, sp.Data()["recipients"])
	small := mk.JSON(fiber.MethodPost, "/broadcasts/preview", map[string]any{"audience": "segment", "segment_id": 8})
	assert.Nil(t, small.Data()["recipients"], "under k = 10 the size is withheld")
	assert.Equal(t, true, small.Data()["suppressed"])

	s := mk.JSON(fiber.MethodPost, "/broadcasts", body(map[string]any{"audience": "segment", "segment_id": 7}))
	require.Equal(t, 201, s.Status, string(s.Raw))
	sid := uint64(s.Data()["id"].(float64))
	assert.Equal(t, 12, notices(e, sid))
	assert.Equal(t, "Plus", s.Obj("segment")["name"])

	// BE01-4: a blocked-users segment is refused (preview and send), never widened to every unblocked user; an
	// `active` status still works (it is what the audience queries already do).
	e.Exec(`INSERT INTO admin_segments (id, name, filters, created_at, updated_at) VALUES
		(9, 'Blocked Plus', '{"status":"blocked","plan":"plus"}', NOW(), NOW()), (10, 'Active Plus', '{"status":"active","plan":"plus"}', NOW(), NOW())`)
	before := e.Int(`SELECT COUNT(*) FROM user_notifications`)
	bp := mk.JSON(fiber.MethodPost, "/broadcasts/preview", map[string]any{"audience": "segment", "segment_id": 9})
	assert.Equal(t, 422, bp.Status)
	assert.Contains(t, bp.Errors(), "segment_id")
	bs := mk.JSON(fiber.MethodPost, "/broadcasts", body(map[string]any{"audience": "segment", "segment_id": 9}))
	assert.Equal(t, 422, bs.Status)
	assert.Equal(t, before, e.Int(`SELECT COUNT(*) FROM user_notifications`), "nothing sent")
	ap := mk.JSON(fiber.MethodPost, "/broadcasts/preview", map[string]any{"audience": "segment", "segment_id": 10})
	require.Equal(t, 200, ap.Status, string(ap.Raw))
	assert.EqualValues(t, 12, ap.Data()["recipients"])

	// The queue is down: the row says failed and nothing is written.
	d.fail = true
	f := mk.JSON(fiber.MethodPost, "/broadcasts", body(map[string]any{"audience": "all"}))
	assert.Equal(t, 500, f.Status)
	assert.Equal(t, 1, e.Int(`SELECT COUNT(*) FROM admin_broadcasts WHERE status = 'failed'`))
}

// Account deletion: ForgetUser takes the user's id out of every `mobiles` recipient list and touches nothing else.
func TestForgetUser_RemovesHerIDFromRecipientLists(t *testing.T) {
	e, _ := newEnv(t)
	ins := func(audience, meta string) uint64 {
		res, err := e.DB.Exec(`INSERT INTO admin_broadcasts (title, audience, audience_meta, status, cursor_user_id, created_at, updated_at)
			VALUES ('{"fa":"t"}', ?, ?, 'sent', 101, NOW(), NOW())`, audience, meta)
		require.NoError(t, err)
		id, err := res.LastInsertId()
		require.NoError(t, err)
		return uint64(id) //nolint:gosec // G115: test ids
	}
	both := ins("mobiles", `{"user_ids":[100,101],"requested":3}`)
	onlyHer := ins("mobiles", `{"user_ids":[101],"requested":1}`)
	lookalike := ins("mobiles", `{"user_ids":[1010,10],"requested":2}`)
	segment := ins("segment", `{"segment_id":1,"segment_name":"s","filters":{"plan":"plus"}}`)
	all := ins("all", `{}`)
	meta := func(id uint64) string {
		var s string
		require.NoError(t, e.DB.QueryRow(`SELECT JSON_COMPACT(audience_meta) FROM admin_broadcasts WHERE id = ?`, id).Scan(&s))
		return s
	}
	before := map[uint64]string{lookalike: meta(lookalike), segment: meta(segment), all: meta(all)}

	tx, err := e.DB.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, broadcasts.ForgetUser(t.Context(), tx, 101))
	require.NoError(t, tx.Commit())

	assert.JSONEq(t, `{"user_ids":[100],"requested":3}`, meta(both))
	assert.JSONEq(t, `{"user_ids":[],"requested":1}`, meta(onlyHer))
	for id, m := range before {
		assert.Equal(t, m, meta(id), "broadcast %d untouched", id)
	}
	assert.Equal(t, 5, e.Int(`SELECT COUNT(*) FROM admin_broadcasts WHERE cursor_user_id = 101`), "the cursor is a position, kept")
	require.NoError(t, broadcasts.ForgetUser(t.Context(), e.DB, 101), "idempotent")
	assert.JSONEq(t, `{"user_ids":[100],"requested":3}`, meta(both))
}
