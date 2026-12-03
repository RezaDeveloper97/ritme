package projections

import (
	"context"
	"time"

	"github.com/ritme/backend-go/internal/companion/store"
	"github.com/ritme/backend-go/internal/family"
)

// auditSection is the companion_audit_logs section a domain read is recorded under: the legacy section name where
// one exists (the owner's /companions/audit trail and the companion reads share the row and its window), the v6 code
// otherwise.
func auditSection(d family.Domain) string {
	if d == family.DomainCyclePhase {
		return "cycle"
	}
	return d.String()
}

// Auditor records member reads in the owner's audit trail before any data is built (fail closed: no row → no data),
// coalesced to one row per (owner, member, domain) per family.ReadAuditWindow (F-16, D-203) by family.RecordRead,
// the same coalescer companion.Service.Audit uses.
type Auditor struct {
	db    store.DBTX
	redis *family.ReadAudit
}

// NewAuditor returns the auditor on db (redis may be nil).
func NewAuditor(db store.DBTX, redis *family.ReadAudit) *Auditor {
	return &Auditor{db: db, redis: redis}
}

// Read records the read of d by s.ActorID through s.LinkID. The owner herself is never audited.
func (a *Auditor) Read(ctx context.Context, s family.Snapshot, d family.Domain, now time.Time) error {
	if s.OwnerID == s.ActorID {
		return nil
	}
	return family.RecordRead(ctx, a.db, a.redis, s.OwnerID, s.ActorID, s.LinkID, d.String(), auditSection(d), now)
}
