package ppmessages

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/messages/rules"
)

// Every seeded rule passes the editor's checks (so a text edit of it does too), has copy in every seed language, and
// the safety ones are locked with a 115 call.
func TestDefs(t *testing.T) {
	require.Len(t, Defs, 8)
	for _, d := range Defs {
		for _, code := range CopyLanguages() {
			c, ok := embedded()[code][d.Key]
			require.True(t, ok, "%s: no %s copy", d.Key, code)
			assert.NotEmpty(t, c.Title, d.Key)
			assert.NotEmpty(t, c.Body, d.Key)
		}
		js, err := d.ContentJSON("fa")
		require.NoError(t, err)
		var in rules.Input
		require.NoError(t, json.Unmarshal([]byte(`{"title":"x","rule_key":"`+d.Key+`","level":"`+d.Level+`","kind":"`+d.Kind+
			`","priority":`+strconv.Itoa(d.Prio)+`,"placement":"alerts_inbox","conditions":`+d.ConditionsJSON()+
			`,"content":`+js+`}`), &in))
		if d.CapDaily {
			n := 1
			in.CapCount, in.CapPeriod = &n, "day"
		}
		in.Normalize()
		errs, _ := in.Check()
		assert.Empty(t, errs, d.Key)
		if d.Kind == rules.KindSafety {
			assert.True(t, d.Locked, d.Key)
			r := d.Rule(CodeRuleID(d.Key))
			assert.Equal(t, EmergencyPhone, r.Content.ContactPhone, d.Key)
		}
	}
}

// The display order and the page levels: a day with every flag and a due check-in.
func TestPureRender(t *testing.T) {
	in := &facts.PostpartumAlertInput{Flags: facts.PostpartumFlags, CheckinDue: "full"}
	got := PureRender(in, "fa")
	require.Len(t, got, 7)
	assert.Equal(t, LevelUrgent, got[0].PageLevel)
	assert.Equal(t, "fever", got[0].Item)
	assert.Equal(t, "تماس با ۱۱۵", got[0].Action)
	assert.Equal(t, LevelWarning, got[5].PageLevel)
	assert.Equal(t, "checkin_full", got[6].Item)
	assert.Equal(t, "شروع", got[6].Action)
	assert.Empty(t, PureRender(&facts.PostpartumAlertInput{}, "en"), "a quiet day raises nothing")
}
