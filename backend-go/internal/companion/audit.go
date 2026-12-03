package companion

import (
	"context"
	"fmt"

	"github.com/ritme/backend-go/internal/companion/store"
)

// AuditPage is one page of the owner's audit trail, newest first: entries older than beforeID (0 = from the newest),
// only of action when it is set, at most limit (1–MaxAuditEntries, default 50).
func (s *Service) AuditPage(ctx context.Context, ownerID, beforeID uint64, action Action, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > MaxAuditEntries {
		limit = 50
	}
	rows, err := store.New(s.conn).ListOwnerAuditPage(ctx, store.ListOwnerAuditPageParams{
		OwnerID: ownerID, BeforeID: beforeID, Action: string(action), Limit: int32(limit), //nolint:gosec // ≤ MaxAuditEntries
	})
	if err != nil {
		return nil, fmt.Errorf("companion: audit: %w", err)
	}
	out := make([]AuditEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, AuditEntry{
			ID: r.ID, ActorID: uint64(r.ActorID.Int64), CompanionID: uint64(r.CompanionID.Int64), //nolint:gosec // positive ids
			Section: Section(r.Section.String), Action: Action(r.Action), At: r.CreatedAt.Time,
		})
	}
	return out, nil
}

// AuditActions are the audit actions GET /companions/audit filters on.
var AuditActions = []Action{ActionRead, ActionWrite, ActionInvited, ActionAccepted, ActionRevoked, ActionGrantsChanged}

func auditActionStrings() []string {
	out := make([]string, len(AuditActions))
	for i, a := range AuditActions {
		out[i] = string(a)
	}
	return out
}
