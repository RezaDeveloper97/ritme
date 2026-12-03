package profile_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lockedWrite is a concurrent writer of user id: it takes the per-user lock EngineTx / UserTx take (the users row,
// FOR UPDATE), runs write, and keeps the transaction open. commit waits until another session of this database has
// been stuck on one statement for a while (the request under test, blocked on a lock), then commits.
func lockedWrite(t *testing.T, db *sql.DB, id uint64, write func(tx *sql.Tx)) (commit func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	var conn int64
	require.NoError(t, tx.QueryRow(`SELECT CONNECTION_ID()`).Scan(&conn))
	_, err = tx.Exec("SELECT id FROM `users` WHERE id = ? FOR UPDATE", id)
	require.NoError(t, err)
	write(tx)
	return func() {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			var n int
			require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM information_schema.PROCESSLIST
				WHERE DB = DATABASE() AND ID NOT IN (?, CONNECTION_ID()) AND INFO IS NOT NULL AND TIME_MS > 300`, conn).Scan(&n))
			if n > 0 {
				break
			}
			require.True(t, time.Now().Before(deadline), "the request never waited for the lock")
			time.Sleep(20 * time.Millisecond)
		}
		require.NoError(t, tx.Commit())
	}
}

// BE08-1: a life-stage / onboarding write reads the life row under the per-user lock, so a column another writer
// committed while the request waited (here ivf_iui, as ivf.SetIVFSwitch writes it) is not written back stale.
func TestLifeProfile_WriteKeepsAConcurrentlyCommittedColumn(t *testing.T) {
	for _, c := range []struct{ name, path, body string }{
		{"life-stage", "/api/v1/profile/life-stage", `{"track_contraception":true}`},
		{"onboarding step", "/api/v1/onboarding/steps/conditions", `{"chronic_illnesses":[]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := setup(t)
			id, tok := e.freshUser(t, "09120000801")
			obData(t, e.do(t, "PUT", "/api/v1/onboarding/steps/goal", tok, `{"goal":"cycle"}`))

			commit := lockedWrite(t, e.db, id, func(tx *sql.Tx) {
				_, err := tx.Exec(`UPDATE user_life_profiles SET ivf_iui = 1 WHERE user_id = ?`, id)
				require.NoError(t, err)
			})
			done := make(chan response, 1)
			go func() { done <- e.do(t, "PUT", c.path, tok, c.body) }()
			commit()
			obData(t, <-done)

			var ivf bool
			require.NoError(t, e.db.QueryRow(`SELECT ivf_iui FROM user_life_profiles WHERE user_id = ?`, id).Scan(&ivf))
			assert.True(t, ivf, "the IVF switch committed while the request waited is kept")
		})
	}
}

// BE08-7: a reminder toggle on PUT /profile/cycle-settings reads the stored settings under the per-user lock, so a
// toggle committed while it waited is not undone.
func TestCycleSettings_ReminderToggleKeepsAConcurrentToggle(t *testing.T) {
	e := setup(t)
	id, tok := e.user(t, "09120000802")
	r := e.do(t, "PUT", "/api/v1/profile/cycle-settings", tok, `{"reminders":{"pill":{"enabled":false},"before_period":{"enabled":false}}}`)
	require.Equal(t, 200, r.status, r.raw)

	commit := lockedWrite(t, e.db, id, func(tx *sql.Tx) { // the first toggle: before_period on
		var raw []byte
		require.NoError(t, tx.QueryRow(`SELECT categories FROM notification_preferences WHERE user_id = ? FOR UPDATE`, id).Scan(&raw))
		cats := map[string]bool{}
		require.NoError(t, json.Unmarshal(raw, &cats))
		cats["before_period"] = true
		b, err := json.Marshal(cats)
		require.NoError(t, err)
		_, err = tx.Exec(`UPDATE notification_preferences SET categories = ? WHERE user_id = ?`, string(b), id)
		require.NoError(t, err)
	})
	done := make(chan response, 1)
	go func() { // the second toggle: pill on
		done <- e.do(t, "PUT", "/api/v1/profile/cycle-settings", tok, `{"reminders":{"pill":{"enabled":true}}}`)
	}()
	commit()
	r = <-done
	require.Equal(t, 200, r.status, r.raw)

	var raw []byte
	require.NoError(t, e.db.QueryRow(`SELECT categories FROM notification_preferences WHERE user_id = ?`, id).Scan(&raw))
	cats := map[string]bool{}
	require.NoError(t, json.Unmarshal(raw, &cats))
	assert.True(t, cats["pill"], "the second toggle is saved")
	assert.True(t, cats["before_period"], "the first toggle is not undone")
}

// BE08-5: POST /profile changes the name inside the profile transaction; a failed profile write leaves the name.
func TestStore_FailedProfileWriteKeepsTheName(t *testing.T) {
	e := setup(t)
	id, tok := e.user(t, "09120000803")
	r := e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"name":"Changed","user_goal":null}`)
	require.Equal(t, 500, r.status, r.raw)
	var name string
	require.NoError(t, e.db.QueryRow(`SELECT name FROM users WHERE id = ?`, id).Scan(&name))
	assert.Equal(t, "Test", name)

	// Positive control: the same name with a valid profile write is saved.
	r = e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"name":"Changed","weight":60}`)
	require.Equal(t, 200, r.status, r.raw)
	require.NoError(t, e.db.QueryRow(`SELECT name FROM users WHERE id = ?`, id).Scan(&name))
	assert.Equal(t, "Changed", name)
}

// BE08-6: the toggles of one PUT /profile/consents are one transaction: when a later write fails, the earlier
// grant is not left behind.
func TestConsents_PrivacyTogglesAreAllOrNothing(t *testing.T) {
	e, _ := privacyEnv(t)
	id, tok := e.user(t, "09120000804")
	r := e.do(t, http.MethodPut, "/api/v1/profile/consents", tok, `{"consents":{"anonymous_stats":true}}`)
	require.Equal(t, 200, r.status, r.raw)

	// The withdrawal's ledger event fails (the grant of ai_lab_analysis is written before it, screen order).
	_, err := e.db.Exec(`CREATE TRIGGER be08_fail_withdraw BEFORE INSERT ON consent_events FOR EACH ROW
		BEGIN IF NEW.consent = 'anonymous_stats' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'be08'; END IF; END`)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = e.db.Exec(`DROP TRIGGER IF EXISTS be08_fail_withdraw`) })

	r = e.do(t, http.MethodPut, "/api/v1/profile/consents", tok,
		`{"consents":{"ai_lab_analysis":true,"anonymous_stats":false},"versions":{"ai_lab_analysis":1}}`)
	require.Equal(t, 500, r.status, r.raw)
	var n int
	require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM user_consents WHERE user_id = ? AND consent = 'ai_lab_analysis' AND granted = 1`, id).Scan(&n))
	assert.Zero(t, n, "the grant is rolled back with the failed withdrawal")
	require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM consent_events WHERE user_id = ? AND consent = 'ai_lab_analysis'`, id).Scan(&n))
	assert.Zero(t, n)
	require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM user_consents WHERE user_id = ? AND consent = 'anonymous_stats' AND granted = 1`, id).Scan(&n))
	assert.Equal(t, 1, n, "the earlier answer stands")
}
