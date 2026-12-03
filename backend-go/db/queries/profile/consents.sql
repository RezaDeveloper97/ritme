-- Consents (B-N1-12, goose 00012): one row per (user, consent) once answered, Go only.
-- Read by GET/PUT /profile/consents; writes go through consent.Service (db/queries/consent, with a consent_events
-- ledger row). Always scoped by user_id.

-- name: ListUserConsents :many
SELECT consent, granted, version, granted_at, revoked_at FROM `user_consents` WHERE user_id = ? ORDER BY id;
