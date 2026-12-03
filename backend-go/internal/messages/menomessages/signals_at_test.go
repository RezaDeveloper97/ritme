package menomessages

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ritme/backend-go/internal/platform/civildate"
)

// BE02-9: the signals are read on the user's local day, not Tehran's: 23:30 in Berlin on 1 Dec is already 2 Dec in
// Tehran, and the checkups must not flip a day early.
func TestSignalsAt_LocalDay(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no tzdata")
	}
	late := time.Date(2026, 12, 1, 23, 30, 0, 0, berlin)
	assert.Equal(t, civildate.MustParse("2026-12-01"), civildate.InTehran(signalsAt(late)))

	// the same day in both zones: the instant is kept
	noon := time.Date(2026, 12, 1, 12, 0, 0, 0, berlin)
	assert.True(t, signalsAt(noon).Equal(noon))
	tehran := time.Date(2026, 12, 1, 1, 0, 0, 0, civildate.Tehran)
	assert.True(t, signalsAt(tehran).Equal(tehran))
}
