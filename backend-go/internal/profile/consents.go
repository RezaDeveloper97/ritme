package profile

import (
	"context"
	"time"

	"github.com/ritme/backend-go/internal/consent"
)

// WithConsentLedger routes the B-N1-12 toggle writes of PUT /profile/consents through the consent ledger (T-M10-23,
// D-174): a grant or withdrawal there becomes a consent_events row (source settings) written with the user_consents
// projection, exactly like PUT /consents/{code}; all toggles of one request share one transaction (BE08-6). Reads and
// the support reports stay on q. UpdateConsents has already checked that an AI grant names the version in force, so
// svc accepts what it is given.
func WithConsentLedger(q PrivacyReads, svc *consent.Service) PrivacyStore {
	return ledgerStore{PrivacyReads: q, svc: svc}
}

type ledgerStore struct {
	PrivacyReads
	svc *consent.Service
}

func (l ledgerStore) ApplyConsents(ctx context.Context, userID uint64, changes []consent.Change, now time.Time) error {
	return l.svc.ApplyFrom(ctx, userID, changes, consent.SourceSettings, now)
}
