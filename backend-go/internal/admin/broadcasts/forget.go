package broadcasts

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ritme/backend-go/internal/admin/store"
)

// ForgetUser takes userID out of the recipient list (audience_meta.user_ids) of every `mobiles` broadcast, on db —
// the account-deletion transaction. That list says "the admin sent this notice to this account": personal data that
// must not outlive the account. The rest of the row stays (it is the admin's record): `requested` is a count, and
// cursor_user_id is only the fan-out's position in the id order (docs/quality-2026-11/user-tables.md). A broadcast
// still queued loses nothing by it: its job writes rows only for accounts that still exist. Every other key of the
// meta is kept as it was.
func ForgetUser(ctx context.Context, db store.DBTX, userID uint64) error {
	q := store.New(db)
	rows, err := q.LockBroadcastsNamingUser(ctx, userID)
	if err != nil {
		return fmt.Errorf("broadcasts: forget user: list: %w", err)
	}
	for _, r := range rows {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(r.AudienceMeta, &m); err != nil {
			return fmt.Errorf("broadcasts: forget user: meta of %d: %w", r.ID, err)
		}
		var ids []uint64
		if err := json.Unmarshal(m["user_ids"], &ids); err != nil {
			return fmt.Errorf("broadcasts: forget user: user_ids of %d: %w", r.ID, err)
		}
		ids = slices.DeleteFunc(ids, func(id uint64) bool { return id == userID })
		if m["user_ids"], err = json.Marshal(ids); err != nil {
			return err
		}
		raw, err := json.Marshal(m)
		if err != nil {
			return err
		}
		if err := q.SetAdminBroadcastAudienceMeta(ctx, store.SetAdminBroadcastAudienceMetaParams{AudienceMeta: raw, ID: r.ID}); err != nil {
			return fmt.Errorf("broadcasts: forget user: update %d: %w", r.ID, err)
		}
	}
	return nil
}
