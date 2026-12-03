package metrics

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ritme/backend-go/internal/platform/civildate"
)

// BE13-6: the CTR alert names the rule's own window, not a fixed "7-day".
func TestBuildAlert_CTRTextUsesRuleWindow(t *testing.T) {
	day := civildate.MustParse("2026-10-10")
	a := buildAlert(RuleCTR, "r1v1", 14, day, "0.31", "0.3", sql.NullTime{}, sql.NullTime{})
	assert.Equal(t, "Message CTR (r1v1) fell 31.0% below its 14-day mean, limit 30.0%", a.Text)

	a = buildAlert(RuleCTR, "r1v1", 7, day, "0.31", "0.3", sql.NullTime{}, sql.NullTime{})
	assert.Contains(t, a.Text, "its 7-day mean")

	// A rule row that is gone (window unknown) still reads as a valid window, never "0-day".
	a = buildAlert(RuleCTR, "r1v1", 0, day, "0.31", "0.3", sql.NullTime{}, sql.NullTime{})
	assert.Contains(t, a.Text, "its 1-day mean")
}
